package proxy

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/access"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/agentdl"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/hub"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/inspector"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
	"github.com/qingzhou/qingzhou-tunnel/internal/transport"
)

// Proxy handles public HTTP/HTTPS/WebSocket and WebSocket-encapsulated TCP/SSH traffic.
type Proxy struct {
	st        *store.Store
	hub       *hub.Hub
	access    *access.Enforcer
	inspector *inspector.Inspector
	tcpMgr    *TCPManager

	mu          sync.RWMutex
	rules       []store.Rule
	notFoundMsg string
}

func New(st *store.Store, h *hub.Hub, acc *access.Enforcer, ins *inspector.Inspector) *Proxy {
	return &Proxy{
		st:        st,
		hub:       h,
		access:    acc,
		inspector: ins,
		tcpMgr:    NewTCPManager(h, acc, ins, nil),
	}
}

// Reload refreshes the in-memory routing table and reconciles direct public TCP listeners.
func (p *Proxy) Reload(ctx context.Context) error {
	rules, err := p.st.ListEnabledRules(ctx)
	if err != nil {
		return err
	}
	settings, _ := p.st.GetSettings(ctx, store.Settings{})
	p.mu.Lock()
	p.rules = rules
	p.notFoundMsg = strings.TrimSpace(settings.DefaultNotFoundMsg)
	p.mu.Unlock()
	p.tcpMgr.Sync(rules)
	return nil
}

// Close shuts down all direct public TCP listeners.
func (p *Proxy) Close() {
	p.tcpMgr.Close()
}

// CheckPortAvailable checks whether a public direct TCP port can be bound on this host.
func (p *Proxy) CheckPortAvailable(port, currentOwnedPort int) error {
	return p.tcpMgr.CheckPortAvailable(port, currentOwnedPort)
}

// TCPListenerErrors returns bind errors for any enabled direct TCP rules that failed to listen.
func (p *Proxy) TCPListenerErrors() map[int]string {
	return p.tcpMgr.ListenerErrors()
}

// MatchHost checks if a hostname has an active route (used by ACME On-Demand TLS).
func (p *Proxy) MatchHost(hostname string) bool {
	host := stripPort(strings.ToLower(strings.TrimSpace(hostname)))
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, r := range p.rules {
		if hostMatches(r.Hostname, host) {
			return true
		}
	}
	return false
}

func (p *Proxy) matchRule(host, path string, tcpOnly bool) (store.Rule, bool) {
	host = stripPort(strings.ToLower(strings.TrimSpace(host)))
	p.mu.RLock()
	defer p.mu.RUnlock()
	for _, r := range p.rules {
		if !hostMatches(r.Hostname, host) {
			continue
		}
		isTCP := r.Protocol == protocol.RuleProtocolTCP || r.Protocol == protocol.RuleProtocolSSH
		if tcpOnly && !isTCP {
			continue
		}
		if !tcpOnly && isTCP {
			continue
		}
		if r.PathPrefix != "" && !strings.HasPrefix(path, r.PathPrefix) {
			continue
		}
		return r, true
	}
	return store.Rule{}, false
}

func hostMatches(pattern, host string) bool {
	if pattern == host {
		return true
	}
	if strings.HasPrefix(pattern, "*.") {
		suffix := pattern[1:] // ".example.com"
		if strings.HasSuffix(host, suffix) && len(host) > len(suffix) {
			return true
		}
	}
	return false
}

func (p *Proxy) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == protocol.TCPEndpointPath {
		p.handleTCPTunnel(w, r)
		return
	}
	if strings.HasPrefix(r.URL.Path, protocol.AgentDownloadPrefix) {
		agentdl.Serve(w, r)
		return
	}

	start := time.Now()
	clientIP := realClientIP(r)
	host := stripPort(strings.ToLower(r.Host))
	rule, ok := p.matchRule(host, r.URL.Path, false)
	if !ok {
		p.mu.RLock()
		customMsg := p.notFoundMsg
		p.mu.RUnlock()
		if customMsg == "" {
			customMsg = fmt.Sprintf("No active tunnel route matches host %q and path %q.", host, r.URL.Path)
		}
		writeErrorPage(w, http.StatusNotFound, "Route Not Found", customMsg)
		return
	}

	// Enforce route-level access policy & rate limit.
	res := p.access.Check(r, rule, clientIP)
	if !res.Allowed {
		if res.Challenge {
			w.Header().Set("WWW-Authenticate", `Basic realm="Qingzhou Tunnel"`)
		}
		writeErrorPage(w, res.Status, "Access Denied", res.Reason)
		p.inspector.RecordRequest(store.RequestLog{
			Timestamp: start.UTC(),
			TunnelID:  rule.TunnelID,
			TunnelName: rule.TunnelName,
			RuleID:    rule.ID,
			Protocol:  string(rule.Protocol),
			Method:    r.Method,
			Hostname:  host,
			Path:      r.URL.RequestURI(),
			Status:    res.Status,
			LatencyMs: time.Since(start).Milliseconds(),
			ClientIP:  clientIP,
			UserAgent: r.UserAgent(),
			Error:     res.Reason,
		})
		return
	}

	targetURL, err := url.Parse(rule.ServiceURL)
	if err != nil {
		writeErrorPage(w, http.StatusBadGateway, "Invalid Target", "Configured service URL is invalid.")
		return
	}

	traceID := uuid.NewString()
	hdr := protocol.StreamHeader{
		Kind:            protocol.StreamKindHTTP,
		TraceID:         traceID,
		RuleID:          rule.ID,
		Hostname:        host,
		Target:          rule.ServiceURL,
		HostOverride:    rule.HostOverride,
		OriginTLSVerify: rule.OriginTLSVerify,
		ClientIP:        clientIP,
	}

	var proxyErr string
	sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
	tr := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return p.hub.OpenDataStream(ctx, rule.TunnelID, hdr)
		},
		ForceAttemptHTTP2: false,
	}
	rp := &httputil.ReverseProxy{
		Transport: tr,
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.Out.URL.Scheme = "http"
			pr.Out.URL.Host = targetURL.Host
			if targetURL.Path != "" && targetURL.Path != "/" {
				pr.Out.URL.Path = singleJoiningSlash(targetURL.Path, pr.In.URL.Path)
			}
			if rule.HostOverride != "" {
				pr.Out.Host = rule.HostOverride
			} else {
				pr.Out.Host = pr.In.Host
			}
			pr.SetXForwarded()
			pr.Out.Header.Set("X-Real-IP", clientIP)
			pr.Out.Header.Set("X-Qingzhou-Trace-ID", traceID)
		},
		ErrorHandler: func(rw http.ResponseWriter, _ *http.Request, e error) {
			proxyErr = e.Error()
			code := http.StatusBadGateway
			title := "Origin Unreachable"
			msg := "The local service behind this tunnel could not be reached."
			if errors.Is(e, hub.ErrTunnelOffline) {
				code = http.StatusBadGateway
				title = "Tunnel Offline"
				msg = fmt.Sprintf("Tunnel %q is currently disconnected.", rule.TunnelName)
			}
			writeErrorPage(rw, code, title, msg)
		},
	}

	rp.ServeHTTP(sw, r)

	p.inspector.RecordRequest(store.RequestLog{
		ID:         traceID,
		Timestamp:  start.UTC(),
		TunnelID:   rule.TunnelID,
		TunnelName: rule.TunnelName,
		RuleID:     rule.ID,
		Protocol:   string(rule.Protocol),
		Method:     r.Method,
		Hostname:   host,
		Path:       r.URL.RequestURI(),
		Status:     sw.status,
		LatencyMs:  time.Since(start).Milliseconds(),
		BytesIn:    max(0, r.ContentLength),
		BytesOut:   sw.bytes,
		ClientIP:   clientIP,
		UserAgent:  r.UserAgent(),
		Error:      proxyErr,
	})
}

func (p *Proxy) handleTCPTunnel(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	clientIP := realClientIP(r)
	host := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("hostname")))
	if host == "" {
		host = strings.ToLower(strings.TrimSpace(r.Header.Get("X-Qingzhou-Host")))
	}
	if host == "" {
		host = stripPort(strings.ToLower(r.Host))
	}

	rule, ok := p.matchRule(host, "/", true)
	if !ok {
		http.Error(w, fmt.Sprintf("no active TCP/SSH route for host %q", host), http.StatusNotFound)
		return
	}

	res := p.access.Check(r, rule, clientIP)
	if !res.Allowed {
		if res.Challenge {
			w.Header().Set("WWW-Authenticate", `Basic realm="Qingzhou Tunnel"`)
		}
		http.Error(w, res.Reason, res.Status)
		p.inspector.RecordRequest(store.RequestLog{
			Timestamp:  start.UTC(),
			TunnelID:   rule.TunnelID,
			TunnelName: rule.TunnelName,
			RuleID:     rule.ID,
			Protocol:   string(rule.Protocol),
			Method:     "TCP",
			Hostname:   host,
			Path:       protocol.TCPEndpointPath,
			Status:     res.Status,
			LatencyMs:  time.Since(start).Milliseconds(),
			ClientIP:   clientIP,
			Error:      res.Reason,
		})
		return
	}

	traceID := uuid.NewString()
	st, err := p.hub.OpenDataStream(r.Context(), rule.TunnelID, protocol.StreamHeader{
		Kind:     protocol.StreamKindTCP,
		TraceID:  traceID,
		RuleID:   rule.ID,
		Hostname: host,
		Target:   rule.ServiceURL,
		ClientIP: clientIP,
	})
	if err != nil {
		status := http.StatusBadGateway
		http.Error(w, err.Error(), status)
		p.inspector.RecordRequest(store.RequestLog{
			ID:         traceID,
			Timestamp:  start.UTC(),
			TunnelID:   rule.TunnelID,
			TunnelName: rule.TunnelName,
			RuleID:     rule.ID,
			Protocol:   string(rule.Protocol),
			Method:     "TCP",
			Hostname:   host,
			Path:       protocol.TCPEndpointPath,
			Status:     status,
			LatencyMs:  time.Since(start).Milliseconds(),
			ClientIP:   clientIP,
			Error:      err.Error(),
		})
		return
	}

	wsConn, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		InsecureSkipVerify: true,
	})
	if err != nil {
		_ = st.Close()
		return
	}
	netConn := websocket.NetConn(r.Context(), wsConn, websocket.MessageBinary)
	bytesIn, bytesOut := transport.Pipe(netConn, st)

	p.inspector.RecordRequest(store.RequestLog{
		ID:         traceID,
		Timestamp:  start.UTC(),
		TunnelID:   rule.TunnelID,
		TunnelName: rule.TunnelName,
		RuleID:     rule.ID,
		Protocol:   string(rule.Protocol),
		Method:     "TCP",
		Hostname:   host,
		Path:       protocol.TCPEndpointPath,
		Status:     http.StatusSwitchingProtocols,
		LatencyMs:  time.Since(start).Milliseconds(),
		BytesIn:    bytesIn,
		BytesOut:   bytesOut,
		ClientIP:   clientIP,
	})
}

type statusWriter struct {
	http.ResponseWriter
	status      int
	bytes       int64
	wroteHeader bool
}

func (w *statusWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.status = code
		w.wroteHeader = true
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.wroteHeader = true
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if hj, ok := w.ResponseWriter.(http.Hijacker); ok {
		w.status = http.StatusSwitchingProtocols
		return hj.Hijack()
	}
	return nil, nil, errors.New("hijack not supported")
}

func (w *statusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func stripPort(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}

func realClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		if first, _, ok := strings.Cut(xff, ","); ok {
			return strings.TrimSpace(first)
		}
		return strings.TrimSpace(xff)
	}
	return stripPort(r.RemoteAddr)
}

func singleJoiningSlash(a, b string) string {
	aslash := strings.HasSuffix(a, "/")
	bslash := strings.HasPrefix(b, "/")
	switch {
	case aslash && bslash:
		return a + b[1:]
	case !aslash && !bslash:
		return a + "/" + b
	}
	return a + b
}

func writeErrorPage(w http.ResponseWriter, code int, title, msg string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(code)
	_, _ = fmt.Fprintf(w, `<!doctype html>
<html lang="zh-CN">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width,initial-scale=1"/>
<title>%d %s — Qingzhou Tunnel</title>
<style>
  body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;background:#0b1120;color:#e2e8f0;font-family:-apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;}
  .card{max-width:460px;padding:36px;border-radius:16px;background:#111827;border:1px solid #1e293b;box-shadow:0 20px 50px rgba(0,0,0,.45);}
  .code{display:inline-block;padding:4px 10px;border-radius:999px;background:rgba(56,189,248,.12);color:#38bdf8;font-size:13px;font-weight:600;margin-bottom:14px;}
  h1{margin:0 0 10px;font-size:22px;color:#f8fafc;}
  p{margin:0;font-size:14px;line-height:1.6;color:#94a3b8;}
  .foot{margin-top:22px;padding-top:16px;border-top:1px solid #1e293b;font-size:12px;color:#64748b;}
</style>
</head>
<body>
  <div class="card">
    <div class="code">HTTP %d</div>
    <h1>%s</h1>
    <p>%s</p>
    <div class="foot">Powered by Qingzhou Tunnel (轻舟隧道)</div>
  </div>
</body>
</html>`, code, html.EscapeString(title), code, html.EscapeString(title), html.EscapeString(msg))
}
