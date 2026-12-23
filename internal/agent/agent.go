package agent

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/url"
	"os"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/transport"
)

type Config struct {
	ServerAddr        string
	Token             string
	TransportMode     protocol.TransportMode // auto | quic | tls-yamux
	Insecure          bool
	ServerFingerprint string
	Version           string
	AllowCIDRs        []string
	DenyCIDRs         []string
	Logger            *slog.Logger
}

type Agent struct {
	cfg   Config
	log   *slog.Logger
	guard *TargetGuard

	mu            sync.RWMutex
	rulesByID     map[string]protocol.IngressRule
	activeStreams atomic.Int64
	logCh         chan protocol.AgentLog
}

func New(cfg Config) (*Agent, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.TransportMode == "" {
		cfg.TransportMode = protocol.TransportAuto
	}
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	if strings.TrimSpace(cfg.ServerAddr) == "" || strings.TrimSpace(cfg.Token) == "" {
		return nil, fmt.Errorf("server address and tunnel token are required")
	}
	g, err := NewTargetGuard(cfg.AllowCIDRs, cfg.DenyCIDRs)
	if err != nil {
		return nil, err
	}
	return &Agent{
		cfg:       cfg,
		log:       cfg.Logger,
		guard:     g,
		rulesByID: make(map[string]protocol.IngressRule),
		logCh:     make(chan protocol.AgentLog, 64),
	}, nil
}

func (a *Agent) emitLog(level, msg, target, traceID string) {
	entry := protocol.AgentLog{
		Level:       level,
		Message:     msg,
		Target:      target,
		TraceID:     traceID,
		TimestampMs: time.Now().UnixMilli(),
	}
	select {
	case a.logCh <- entry:
	default:
		// Never block request forwarding if the control stream is congested.
	}
}

// Run maintains a resilient dual-stack tunnel connection until ctx is cancelled.
func (a *Agent) Run(ctx context.Context) error {
	backoff := 1 * time.Second
	const maxBackoff = 30 * time.Second

	for {
		if ctx.Err() != nil {
			return nil
		}
		start := time.Now()
		kicked, err := a.connectAndServe(ctx)
		if ctx.Err() != nil {
			return nil
		}
		if kicked {
			a.log.Error("tunnel session kicked by server", "err", err)
			return err
		}
		if time.Since(start) > 30*time.Second {
			backoff = 1 * time.Second
		}
		jitter := time.Duration(rand.Int64N(int64(backoff / 2)))
		wait := backoff + jitter
		a.log.Warn("tunnel disconnected, reconnecting", "wait", wait.Round(time.Millisecond), "err", err)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

func (a *Agent) dialDualStack(ctx context.Context) (transport.Session, error) {
	serverName := hostOnlyStr(a.cfg.ServerAddr)
	tlsCfg := transport.ClientTLSConfig(serverName, a.cfg.Insecure, a.cfg.ServerFingerprint)

	switch a.cfg.TransportMode {
	case protocol.TransportQUIC:
		return transport.DialQUIC(ctx, a.cfg.ServerAddr, tlsCfg)
	case protocol.TransportTLSYamux:
		return transport.DialTLSYamux(ctx, a.cfg.ServerAddr, tlsCfg)
	default: // auto: try QUIC first, fall back to TLS+yamux
		qCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		sess, qErr := transport.DialQUIC(qCtx, a.cfg.ServerAddr, tlsCfg)
		cancel()
		if qErr == nil {
			return sess, nil
		}
		a.log.Info("QUIC unavailable, falling back to TLS+yamux", "server", a.cfg.ServerAddr, "reason", qErr)
		a.emitLog("warn", fmt.Sprintf("QUIC 不可用，已回退至 TLS+yamux：%v", qErr), a.cfg.ServerAddr, "")
		tCtx, cancel2 := context.WithTimeout(ctx, 10*time.Second)
		defer cancel2()
		sess, tErr := transport.DialTLSYamux(tCtx, a.cfg.ServerAddr, tlsCfg)
		if tErr != nil {
			return nil, fmt.Errorf("quic: %v; tls-yamux: %w", qErr, tErr)
		}
		return sess, nil
	}
}

func (a *Agent) connectAndServe(ctx context.Context) (kicked bool, err error) {
	sess, err := a.dialDualStack(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = sess.Close() }()

	// Open control stream.
	openCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	ctrl, err := sess.OpenStream(openCtx)
	cancel()
	if err != nil {
		return false, fmt.Errorf("open control stream: %w", err)
	}
	defer func() { _ = ctrl.Close() }()

	if err := protocol.WriteFrame(ctrl, protocol.StreamHeader{Kind: protocol.StreamKindControl}); err != nil {
		return false, fmt.Errorf("write control header: %w", err)
	}

	_ = ctrl.SetReadDeadline(time.Now().Add(10 * time.Second))
	var chEnv protocol.Envelope
	if err := protocol.ReadFrame(ctrl, &chEnv); err != nil {
		return false, fmt.Errorf("read auth challenge: %w", err)
	}
	if chEnv.Type != protocol.MsgAuthChallenge || chEnv.AuthChallenge == nil || chEnv.AuthChallenge.Challenge == "" {
		return false, fmt.Errorf("unexpected auth challenge message: %s", chEnv.Type)
	}

	nonce, err := protocol.RandomHex(16)
	if err != nil {
		return false, fmt.Errorf("generate auth nonce: %w", err)
	}
	tsMs := time.Now().UTC().UnixMilli()
	proof := protocol.ComputeAuthProof(a.cfg.Token, chEnv.AuthChallenge.Challenge, nonce, tsMs)

	hostname, _ := os.Hostname()
	if err := protocol.WriteFrame(ctrl, protocol.Envelope{
		Type: protocol.MsgAuthReq,
		AuthReq: &protocol.AuthRequest{
			ProtocolVersion: protocol.ProtocolVersion,
			Token:           a.cfg.Token,
			Challenge:       chEnv.AuthChallenge.Challenge,
			Nonce:           nonce,
			TimestampMs:     tsMs,
			Proof:           proof,
			Version:         a.cfg.Version,
			Hostname:        hostname,
			OS:              runtime.GOOS,
			Arch:            runtime.GOARCH,
			TransportMode:   sess.Mode(),
		},
		SentAt: time.Now().UTC(),
	}); err != nil {
		return false, fmt.Errorf("write auth request: %w", err)
	}

	var authEnv protocol.Envelope
	if err := protocol.ReadFrame(ctrl, &authEnv); err != nil {
		return false, fmt.Errorf("read auth response: %w", err)
	}
	_ = ctrl.SetReadDeadline(time.Time{})

	if authEnv.Type != protocol.MsgAuthResp || authEnv.AuthResp == nil {
		return false, fmt.Errorf("unexpected auth response type: %s", authEnv.Type)
	}
	resp := authEnv.AuthResp
	if !resp.OK {
		return true, fmt.Errorf("authentication rejected: %s", resp.Error)
	}

	a.applyRules(resp.Rules)
	a.log.Info("tunnel connected",
		"tunnel_id", resp.TunnelID,
		"name", resp.TunnelName,
		"server", a.cfg.ServerAddr,
		"mode", sess.Mode(),
		"rules", len(resp.Rules),
	)

	sessCtx, cancelSess := context.WithCancel(ctx)
	defer cancelSess()

	var writeMu sync.Mutex
	sendCtrl := func(env protocol.Envelope) error {
		env.SentAt = time.Now().UTC()
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = ctrl.SetWriteDeadline(time.Now().Add(10 * time.Second))
		return protocol.WriteFrame(ctrl, env)
	}

	// Forward buffered agent diagnostics over the control stream.
	go func() {
		for {
			select {
			case <-sessCtx.Done():
				return
			case entry := <-a.logCh:
				_ = sendCtrl(protocol.Envelope{
					Type:     protocol.MsgAgentLog,
					AgentLog: &entry,
				})
			}
		}
	}()

	// Heartbeat loop.
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-sessCtx.Done():
				return
			case <-ticker.C:
				if err := sendCtrl(protocol.Envelope{
					Type: protocol.MsgPing,
					Ping: &protocol.Ping{
						TimestampMs:   time.Now().UnixMilli(),
						ActiveStreams: a.activeStreams.Load(),
					},
				}); err != nil {
					cancelSess()
					return
				}
			}
		}
	}()

	// Accept incoming data streams.
	streamErrCh := make(chan error, 1)
	go func() {
		for {
			st, err := sess.AcceptStream(sessCtx)
			if err != nil {
				streamErrCh <- err
				return
			}
			go a.handleDataStream(sessCtx, st)
		}
	}()

	// Read control messages.
	lastCfgVersion := resp.ConfigVersion
	ctrlErrCh := make(chan error, 1)
	go func() {
		for {
			var env protocol.Envelope
			if err := protocol.ReadFrame(ctrl, &env); err != nil {
				ctrlErrCh <- err
				return
			}
			switch env.Type {
			case protocol.MsgConfigSync:
				if env.ConfigSync != nil {
					if env.ConfigSync.Version <= lastCfgVersion {
						msg := fmt.Sprintf("ignored stale or replayed config sync (v%d <= v%d)", env.ConfigSync.Version, lastCfgVersion)
						a.log.Warn(msg)
						a.emitLog("warn", msg, "config_sync", "")
						_ = sendCtrl(protocol.Envelope{
							Type: protocol.MsgConfigAck,
							ConfigAck: &protocol.ConfigAck{
								Version: env.ConfigSync.Version,
								OK:      false,
								Error:   msg,
							},
						})
						continue
					}
					lastCfgVersion = env.ConfigSync.Version
					a.applyRules(env.ConfigSync.Rules)
					a.log.Info("config synced", "version", env.ConfigSync.Version, "rules", len(env.ConfigSync.Rules))
					_ = sendCtrl(protocol.Envelope{
						Type: protocol.MsgConfigAck,
						ConfigAck: &protocol.ConfigAck{
							Version: env.ConfigSync.Version,
							OK:      true,
						},
					})
				}
			case protocol.MsgPing:
				if env.Ping != nil {
					_ = sendCtrl(protocol.Envelope{
						Type: protocol.MsgPong,
						Pong: &protocol.Pong{TimestampMs: env.Ping.TimestampMs},
					})
				}
			case protocol.MsgKick:
				reason := "kicked"
				if env.Kick != nil && env.Kick.Reason != "" {
					reason = env.Kick.Reason
				}
				ctrlErrCh <- &kickError{reason: reason}
				return
			}
		}
	}()

	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case err := <-ctrlErrCh:
		var ke *kickError
		if err != nil && errorsAsKick(err, &ke) {
			if strings.Contains(ke.reason, "token rotated") || strings.Contains(ke.reason, "deleted") {
				return true, err
			}
		}
		return false, err
	case err := <-streamErrCh:
		return false, err
	}
}

type kickError struct{ reason string }

func (e *kickError) Error() string { return e.reason }

func errorsAsKick(err error, target **kickError) bool {
	if ke, ok := err.(*kickError); ok {
		*target = ke
		return true
	}
	return false
}

func (a *Agent) applyRules(rules []protocol.IngressRule) {
	m := make(map[string]protocol.IngressRule, len(rules))
	for _, r := range rules {
		m[r.ID] = r
	}
	a.mu.Lock()
	a.rulesByID = m
	a.mu.Unlock()
}

func (a *Agent) handleDataStream(ctx context.Context, st transport.Stream) {
	a.activeStreams.Add(1)
	defer a.activeStreams.Add(-1)
	defer func() { _ = st.Close() }()

	_ = st.SetReadDeadline(time.Now().Add(10 * time.Second))
	var hdr protocol.StreamHeader
	if err := protocol.ReadFrame(st, &hdr); err != nil {
		return
	}
	_ = st.SetReadDeadline(time.Time{})

	// Verify target against locally cached authorized rules when RuleID is set.
	target := hdr.Target
	if hdr.RuleID != "" {
		a.mu.RLock()
		rule, ok := a.rulesByID[hdr.RuleID]
		a.mu.RUnlock()
		if !ok || !rule.Enabled {
			msg := "rule not enabled on agent"
			a.emitLog("warn", msg, target, hdr.TraceID)
			_ = protocol.WriteFrame(st, protocol.StreamAck{OK: false, Error: msg})
			return
		}
		target = rule.ServiceURL
		hdr.OriginTLSVerify = rule.OriginTLSVerify
	}

	conn, err := a.dialLocal(ctx, target, hdr.OriginTLSVerify)
	if err != nil {
		a.log.Warn("local origin dial failed", "kind", hdr.Kind, "target", target, "err", err)
		a.emitLog("error", "本地目标连接失败："+err.Error(), target, hdr.TraceID)
		_ = protocol.WriteFrame(st, protocol.StreamAck{OK: false, Error: err.Error()})
		return
	}
	if err := protocol.WriteFrame(st, protocol.StreamAck{OK: true}); err != nil {
		_ = conn.Close()
		return
	}
	transport.Pipe(st, conn)
}

func (a *Agent) dialLocal(ctx context.Context, serviceURL string, verifyTLS bool) (net.Conn, error) {
	u, err := url.Parse(serviceURL)
	if err != nil {
		return nil, fmt.Errorf("invalid target url %q: %w", serviceURL, err)
	}
	scheme := strings.ToLower(u.Scheme)
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		switch scheme {
		case "https":
			port = "443"
		case "ssh":
			port = "22"
		default:
			port = "80"
		}
	}
	if err := a.guard.CheckHost(host); err != nil {
		return nil, err
	}
	addr := net.JoinHostPort(host, port)
	dialer := &net.Dialer{Timeout: 8 * time.Second}
	if scheme == "https" {
		td := &tls.Dialer{
			NetDialer: dialer,
			Config: &tls.Config{
				ServerName:         host,
				InsecureSkipVerify: !verifyTLS,
			},
		}
		return td.DialContext(ctx, "tcp", addr)
	}
	return dialer.DialContext(ctx, "tcp", addr)
}

func hostOnlyStr(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}
