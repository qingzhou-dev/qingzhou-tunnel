package hub

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/inspector"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
	"github.com/qingzhou/qingzhou-tunnel/internal/transport"
)

var (
	ErrTunnelOffline = errors.New("tunnel is offline")
	ErrOriginDial    = errors.New("agent failed to dial local target")
)

type RuntimeState struct {
	Online        bool
	TransportMode string
	RTTMs         int64
	ActiveStreams int64
}

type activeTunnel struct {
	id            string
	name          string
	sess          transport.Session
	control       transport.Stream
	writeMu       sync.Mutex
	mode          protocol.TransportMode
	rttMs         atomic.Int64
	activeStreams atomic.Int64
	cfgVersion    atomic.Int64
}

func (a *activeTunnel) send(env protocol.Envelope) error {
	env.SentAt = time.Now().UTC()
	a.writeMu.Lock()
	defer a.writeMu.Unlock()
	_ = a.control.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return protocol.WriteFrame(a.control, env)
}

// Hub tracks all online agent sessions, pushes live config updates,
// and opens multiplexed data streams on behalf of the edge proxy.
type Hub struct {
	st        *store.Store
	inspector *inspector.Inspector
	logger    *slog.Logger
	nonces    *protocol.NonceCache

	mu      sync.RWMutex
	tunnels map[string]*activeTunnel
	version atomic.Int64
}

func New(st *store.Store, ins *inspector.Inspector, logger *slog.Logger) *Hub {
	return &Hub{
		st:        st,
		inspector: ins,
		logger:    logger,
		nonces:    protocol.NewNonceCache(5*time.Minute, 16384),
		tunnels:   make(map[string]*activeTunnel),
	}
}

func (h *Hub) HandleSession(ctx context.Context, sess transport.Session) {
	defer func() { _ = sess.Close() }()

	// First stream opened by the agent must be the control stream.
	acceptCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	ctrl, err := sess.AcceptStream(acceptCtx)
	cancel()
	if err != nil {
		h.logger.Warn("accept control stream failed", "mode", sess.Mode(), "remote", sess.RemoteAddr(), "err", err)
		return
	}
	defer func() { _ = ctrl.Close() }()

	_ = ctrl.SetReadDeadline(time.Now().Add(10 * time.Second))
	var hdr protocol.StreamHeader
	if err := protocol.ReadFrame(ctrl, &hdr); err != nil || hdr.Kind != protocol.StreamKindControl {
		h.logger.Warn("invalid control stream header", "remote", sess.RemoteAddr(), "err", err)
		return
	}

	challenge, err := protocol.RandomHex(32)
	if err != nil {
		h.logger.Error("generate auth challenge failed", "err", err)
		return
	}
	if err := protocol.WriteFrame(ctrl, protocol.Envelope{
		Type: protocol.MsgAuthChallenge,
		AuthChallenge: &protocol.AuthChallenge{
			Challenge:   challenge,
			TimestampMs: time.Now().UTC().UnixMilli(),
		},
		SentAt: time.Now().UTC(),
	}); err != nil {
		h.logger.Warn("send auth challenge failed", "remote", sess.RemoteAddr(), "err", err)
		return
	}

	var authEnv protocol.Envelope
	if err := protocol.ReadFrame(ctrl, &authEnv); err != nil || authEnv.Type != protocol.MsgAuthReq || authEnv.AuthReq == nil {
		h.logger.Warn("missing auth request", "remote", sess.RemoteAddr(), "err", err)
		return
	}
	req := authEnv.AuthReq

	if req.Challenge != challenge ||
		len(req.Nonce) < 16 ||
		!protocol.TimestampWithinWindow(req.TimestampMs, time.Now().UTC(), 2*time.Minute) ||
		!h.nonces.Use(req.Nonce) {
		h.logger.Warn("tunnel auth replay or stale request rejected", "remote", sess.RemoteAddr())
		_ = protocol.WriteFrame(ctrl, protocol.Envelope{
			Type:     protocol.MsgAuthResp,
			AuthResp: &protocol.AuthResponse{OK: false, Error: "invalid, expired, or replayed auth challenge"},
		})
		return
	}

	tunnel, err := h.st.GetTunnelByToken(ctx, req.Token)
	if err != nil || !protocol.VerifyAuthProof(store.HashToken(req.Token), challenge, req.Nonce, req.TimestampMs, req.Proof) {
		h.logger.Warn("tunnel auth rejected", "remote", sess.RemoteAddr(), "err", err)
		_ = protocol.WriteFrame(ctrl, protocol.Envelope{
			Type:     protocol.MsgAuthResp,
			AuthResp: &protocol.AuthResponse{OK: false, Error: "invalid or revoked tunnel token"},
		})
		return
	}

	rules, err := h.loadProtocolRules(ctx, tunnel.ID)
	if err != nil {
		h.logger.Error("load tunnel rules failed", "tunnel_id", tunnel.ID, "err", err)
		_ = protocol.WriteFrame(ctrl, protocol.Envelope{
			Type:     protocol.MsgAuthResp,
			AuthResp: &protocol.AuthResponse{OK: false, Error: "internal server error"},
		})
		return
	}

	ver := h.version.Add(1)
	if err := protocol.WriteFrame(ctrl, protocol.Envelope{
		Type: protocol.MsgAuthResp,
		AuthResp: &protocol.AuthResponse{
			OK:            true,
			TunnelID:      tunnel.ID,
			TunnelName:    tunnel.Name,
			ConfigVersion: ver,
			Rules:         rules,
		},
	}); err != nil {
		return
	}
	_ = ctrl.SetReadDeadline(time.Time{})

	remoteIP := hostOnly(sess.RemoteAddr())
	at := &activeTunnel{
		id:      tunnel.ID,
		name:    tunnel.Name,
		sess:    sess,
		control: ctrl,
		mode:    sess.Mode(),
	}
	at.cfgVersion.Store(ver)

	// Replace any stale session for the same tunnel.
	h.mu.Lock()
	if prev := h.tunnels[tunnel.ID]; prev != nil {
		go func(old *activeTunnel) {
			_ = old.send(protocol.Envelope{
				Type: protocol.MsgKick,
				Kick: &protocol.Kick{Reason: "replaced by newer connection"},
			})
			_ = old.sess.Close()
		}(prev)
	}
	h.tunnels[tunnel.ID] = at
	h.mu.Unlock()

	_ = h.st.MarkTunnelOnline(ctx, tunnel.ID, string(sess.Mode()), req.Version, req.Hostname, remoteIP)
	h.inspector.PublishTunnelStatus(map[string]any{
		"tunnel_id":      tunnel.ID,
		"name":           tunnel.Name,
		"status":         "online",
		"transport_mode": sess.Mode(),
		"remote_ip":      remoteIP,
	})
	h.logger.Info("tunnel connected",
		"tunnel_id", tunnel.ID,
		"name", tunnel.Name,
		"mode", sess.Mode(),
		"version", req.Version,
		"remote", remoteIP,
	)

	defer func() {
		shouldMarkOffline := false
		h.mu.Lock()
		if cur := h.tunnels[tunnel.ID]; cur == at {
			delete(h.tunnels, tunnel.ID)
			shouldMarkOffline = true
		}
		h.mu.Unlock()
		if shouldMarkOffline {
			offCtx, offCancel := context.WithTimeout(context.Background(), 3*time.Second)
			_ = h.st.MarkTunnelOffline(offCtx, tunnel.ID)
			offCancel()
			h.inspector.PublishTunnelStatus(map[string]any{
				"tunnel_id": tunnel.ID,
				"name":      tunnel.Name,
				"status":    "offline",
			})
			h.logger.Info("tunnel disconnected", "tunnel_id", tunnel.ID, "name", tunnel.Name)
		}
	}()

	// Read control messages until the stream or session closes.
	for {
		var env protocol.Envelope
		if err := protocol.ReadFrame(ctrl, &env); err != nil {
			return
		}
		switch env.Type {
		case protocol.MsgPing:
			if env.Ping != nil {
				at.activeStreams.Store(env.Ping.ActiveStreams)
				_ = h.st.TouchTunnelHeartbeat(ctx, tunnel.ID)
				_ = at.send(protocol.Envelope{
					Type: protocol.MsgPong,
					Pong: &protocol.Pong{TimestampMs: env.Ping.TimestampMs},
				})
			}
		case protocol.MsgPong:
			if env.Pong != nil {
				rtt := time.Now().UnixMilli() - env.Pong.TimestampMs
				if rtt >= 0 {
					at.rttMs.Store(rtt)
				}
			}
		case protocol.MsgConfigAck:
			if env.ConfigAck != nil && !env.ConfigAck.OK {
				h.logger.Warn("agent rejected config sync",
					"tunnel_id", tunnel.ID,
					"version", env.ConfigAck.Version,
					"err", env.ConfigAck.Error,
				)
				h.inspector.RecordRequest(store.RequestLog{
					Timestamp:  time.Now().UTC(),
					TunnelID:   tunnel.ID,
					TunnelName: tunnel.Name,
					Protocol:   "agent",
					Method:     "SYNC",
					Hostname:   fmt.Sprintf("config v%d", env.ConfigAck.Version),
					Path:       "rejected",
					Status:     500,
					ClientIP:   remoteIP,
					Error:      env.ConfigAck.Error,
				})
				auditCtx, auditCancel := context.WithTimeout(context.Background(), 2*time.Second)
				_ = h.st.AddAuditLog(auditCtx, store.AuditLog{
					Actor:        "agent:" + tunnel.Name,
					Action:       "agent.config_sync",
					ResourceType: "tunnel",
					ResourceID:   tunnel.ID,
					Detail:       fmt.Sprintf("v%d 配置下发被拒绝：%s", env.ConfigAck.Version, env.ConfigAck.Error),
					ClientIP:     remoteIP,
					Status:       "failed",
				})
				auditCancel()
			}
		case protocol.MsgAgentLog:
			if env.AgentLog != nil {
				lvl := strings.ToLower(strings.TrimSpace(env.AgentLog.Level))
				status := 200
				if lvl == "warn" || lvl == "warning" {
					status = 400
					h.logger.Warn("agent log", "tunnel_id", tunnel.ID, "name", tunnel.Name, "target", env.AgentLog.Target, "msg", env.AgentLog.Message)
				} else if lvl == "error" {
					status = 500
					h.logger.Error("agent log", "tunnel_id", tunnel.ID, "name", tunnel.Name, "target", env.AgentLog.Target, "msg", env.AgentLog.Message)
				} else {
					lvl = "info"
					h.logger.Info("agent log", "tunnel_id", tunnel.ID, "name", tunnel.Name, "target", env.AgentLog.Target, "msg", env.AgentLog.Message)
				}
				h.inspector.RecordRequest(store.RequestLog{
					ID:         env.AgentLog.TraceID,
					Timestamp:  time.Now().UTC(),
					TunnelID:   tunnel.ID,
					TunnelName: tunnel.Name,
					Protocol:   "agent",
					Method:     "AGENT",
					Hostname:   strings.ToUpper(lvl),
					Path:       env.AgentLog.Target,
					Status:     status,
					ClientIP:   remoteIP,
					Error:      env.AgentLog.Message,
				})
			}
		}
	}
}

func (h *Hub) loadProtocolRules(ctx context.Context, tunnelID string) ([]protocol.IngressRule, error) {
	rows, err := h.st.ListRules(ctx, tunnelID)
	if err != nil {
		return nil, err
	}
	out := make([]protocol.IngressRule, 0, len(rows))
	for _, r := range rows {
		if r.Enabled {
			out = append(out, r.ToProtocol())
		}
	}
	return out, nil
}

// PushConfig sends the latest ingress rules to an online tunnel.
func (h *Hub) PushConfig(ctx context.Context, tunnelID string) {
	h.mu.RLock()
	at := h.tunnels[tunnelID]
	h.mu.RUnlock()
	if at == nil {
		return
	}
	rules, err := h.loadProtocolRules(ctx, tunnelID)
	if err != nil {
		h.logger.Error("push config load failed", "tunnel_id", tunnelID, "err", err)
		return
	}
	ver := h.version.Add(1)
	if err := at.send(protocol.Envelope{
		Type: protocol.MsgConfigSync,
		ConfigSync: &protocol.ConfigSync{
			Version: ver,
			Rules:   rules,
		},
	}); err != nil {
		h.logger.Warn("push config send failed", "tunnel_id", tunnelID, "err", err)
		return
	}
	at.cfgVersion.Store(ver)
}

// Kick intentionally disconnects an online tunnel session.
func (h *Hub) Kick(tunnelID, reason string) bool {
	h.mu.RLock()
	at := h.tunnels[tunnelID]
	h.mu.RUnlock()
	if at == nil {
		return false
	}
	_ = at.send(protocol.Envelope{
		Type: protocol.MsgKick,
		Kick: &protocol.Kick{Reason: reason},
	})
	_ = at.sess.Close()
	return true
}

// OpenDataStream opens a new multiplexed stream to the target tunnel,
// writes the StreamHeader, and waits for the agent's local dial StreamAck.
func (h *Hub) OpenDataStream(ctx context.Context, tunnelID string, hdr protocol.StreamHeader) (transport.Stream, error) {
	h.mu.RLock()
	at := h.tunnels[tunnelID]
	h.mu.RUnlock()
	if at == nil {
		return nil, ErrTunnelOffline
	}

	openCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	st, err := at.sess.OpenStream(openCtx)
	if err != nil {
		return nil, fmt.Errorf("open stream: %w", err)
	}
	if err := st.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		_ = st.Close()
		return nil, err
	}
	if err := protocol.WriteFrame(st, hdr); err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("write stream header: %w", err)
	}
	var ack protocol.StreamAck
	if err := protocol.ReadFrame(st, &ack); err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("read stream ack: %w", err)
	}
	if !ack.OK {
		_ = st.Close()
		return nil, fmt.Errorf("%w: %s", ErrOriginDial, ack.Error)
	}
	_ = st.SetDeadline(time.Time{})
	return st, nil
}

// RuntimeSnapshot returns live RTT, active stream counts, and mode for online tunnels.
func (h *Hub) RuntimeSnapshot() map[string]RuntimeState {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make(map[string]RuntimeState, len(h.tunnels))
	for id, at := range h.tunnels {
		out[id] = RuntimeState{
			Online:        true,
			TransportMode: string(at.mode),
			RTTMs:         at.rttMs.Load(),
			ActiveStreams: at.activeStreams.Load(),
		}
	}
	return out
}

// OnlineCount returns how many tunnels are currently connected.
func (h *Hub) OnlineCount() int {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.tunnels)
}

func hostOnly(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	h, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return h
}
