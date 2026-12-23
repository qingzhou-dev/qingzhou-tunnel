package proxy

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/access"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/hub"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/inspector"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
	"github.com/qingzhou/qingzhou-tunnel/internal/transport"
)

type tcpRuleListener struct {
	port int
	ln   net.Listener
	rule atomic.Pointer[store.Rule]
	done chan struct{}
}

// TCPManager manages direct public TCP listeners bound to tcp/ssh routes with public_port > 0.
type TCPManager struct {
	hub       *hub.Hub
	access    *access.Enforcer
	inspector *inspector.Inspector
	logger    *slog.Logger

	mu           sync.Mutex
	listeners    map[int]*tcpRuleListener
	listenErrors map[int]string
	closed       bool
}

func NewTCPManager(h *hub.Hub, acc *access.Enforcer, ins *inspector.Inspector, logger *slog.Logger) *TCPManager {
	if logger == nil {
		logger = slog.Default()
	}
	return &TCPManager{
		hub:          h,
		access:       acc,
		inspector:    ins,
		logger:       logger,
		listeners:    make(map[int]*tcpRuleListener),
		listenErrors: make(map[int]string),
	}
}

// CheckPortAvailable tests whether port can be bound on the host.
// If the port is already owned by this manager's own listener for the rule being edited, it succeeds.
func (m *TCPManager) CheckPortAvailable(port int, currentOwnedPort int) error {
	if port <= 0 {
		return nil
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("public_port must be between 1 and 65535")
	}
	m.mu.Lock()
	_, owned := m.listeners[port]
	m.mu.Unlock()
	if owned && port == currentOwnedPort {
		return nil
	}
	if owned {
		return fmt.Errorf("公网端口 %d 已被另一条路由占用", port)
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
	if err != nil {
		return fmt.Errorf("公网端口 %d 无法监听（可能已被宿主机其他服务占用）: %v", port, err)
	}
	_ = ln.Close()
	return nil
}

// ListenerErrors returns a snapshot of bind errors keyed by public_port.
func (m *TCPManager) ListenerErrors() map[int]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[int]string, len(m.listenErrors))
	for p, msg := range m.listenErrors {
		out[p] = msg
	}
	return out
}

// Sync reconciles active public TCP listeners against the latest enabled rules.
func (m *TCPManager) Sync(rules []store.Rule) {
	desired := make(map[int]store.Rule)
	for _, r := range rules {
		if !r.Enabled || r.PublicPort <= 0 || r.PublicPort > 65535 {
			continue
		}
		if r.Protocol != protocol.RuleProtocolTCP && r.Protocol != protocol.RuleProtocolSSH {
			continue
		}
		desired[r.PublicPort] = r
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return
	}

	// Stop listeners no longer desired.
	for port, entry := range m.listeners {
		if _, ok := desired[port]; !ok {
			_ = entry.ln.Close()
			delete(m.listeners, port)
			m.logger.Info("public tcp listener stopped", "port", port)
		}
	}
	m.listenErrors = make(map[int]string)

	// Update existing listeners or start new ones.
	for port, r := range desired {
		rCopy := r
		if entry, ok := m.listeners[port]; ok {
			entry.rule.Store(&rCopy)
			continue
		}
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", port))
		if err != nil {
			m.listenErrors[port] = fmt.Sprintf("端口 %d 监听失败：%v", port, err)
			m.logger.Error("failed to start public tcp listener", "port", port, "hostname", r.Hostname, "err", err)
			continue
		}
		entry := &tcpRuleListener{
			port: port,
			ln:   ln,
			done: make(chan struct{}),
		}
		entry.rule.Store(&rCopy)
		m.listeners[port] = entry
		m.logger.Info("public tcp listener started", "port", port, "hostname", r.Hostname, "target", r.ServiceURL)
		go m.serveListener(entry)
	}
}

func (m *TCPManager) serveListener(entry *tcpRuleListener) {
	defer close(entry.done)
	for {
		conn, err := entry.ln.Accept()
		if err != nil {
			return
		}
		go m.handleConn(entry, conn)
	}
}

func (m *TCPManager) handleConn(entry *tcpRuleListener, conn net.Conn) {
	defer func() { _ = conn.Close() }()
	rulePtr := entry.rule.Load()
	if rulePtr == nil {
		return
	}
	rule := *rulePtr
	start := time.Now()
	clientIP := stripPort(conn.RemoteAddr().String())
	traceID := uuid.NewString()

	res := m.access.CheckTCP(rule, clientIP)
	if !res.Allowed {
		m.inspector.RecordRequest(store.RequestLog{
			ID:         traceID,
			Timestamp:  start.UTC(),
			TunnelID:   rule.TunnelID,
			TunnelName: rule.TunnelName,
			RuleID:     rule.ID,
			Protocol:   string(rule.Protocol),
			Method:     "TCP",
			Hostname:   rule.Hostname,
			Path:       fmt.Sprintf(":%d", entry.port),
			Status:     res.Status,
			LatencyMs:  time.Since(start).Milliseconds(),
			ClientIP:   clientIP,
			Error:      res.Reason,
		})
		return
	}

	openCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	st, err := m.hub.OpenDataStream(openCtx, rule.TunnelID, protocol.StreamHeader{
		Kind:     protocol.StreamKindTCP,
		TraceID:  traceID,
		RuleID:   rule.ID,
		Hostname: rule.Hostname,
		Target:   rule.ServiceURL,
		ClientIP: clientIP,
	})
	cancel()
	if err != nil {
		m.inspector.RecordRequest(store.RequestLog{
			ID:         traceID,
			Timestamp:  start.UTC(),
			TunnelID:   rule.TunnelID,
			TunnelName: rule.TunnelName,
			RuleID:     rule.ID,
			Protocol:   string(rule.Protocol),
			Method:     "TCP",
			Hostname:   rule.Hostname,
			Path:       fmt.Sprintf(":%d", entry.port),
			Status:     http.StatusBadGateway,
			LatencyMs:  time.Since(start).Milliseconds(),
			ClientIP:   clientIP,
			Error:      err.Error(),
		})
		return
	}

	bytesIn, bytesOut := transport.Pipe(conn, st)
	m.inspector.RecordRequest(store.RequestLog{
		ID:         traceID,
		Timestamp:  start.UTC(),
		TunnelID:   rule.TunnelID,
		TunnelName: rule.TunnelName,
		RuleID:     rule.ID,
		Protocol:   string(rule.Protocol),
		Method:     "TCP",
		Hostname:   rule.Hostname,
		Path:       fmt.Sprintf(":%d", entry.port),
		Status:     http.StatusOK,
		LatencyMs:  time.Since(start).Milliseconds(),
		BytesIn:    bytesIn,
		BytesOut:   bytesOut,
		ClientIP:   clientIP,
	})
}

func (m *TCPManager) Close() {
	m.mu.Lock()
	m.closed = true
	entries := make([]*tcpRuleListener, 0, len(m.listeners))
	for port, entry := range m.listeners {
		_ = entry.ln.Close()
		entries = append(entries, entry)
		delete(m.listeners, port)
	}
	m.mu.Unlock()
	for _, entry := range entries {
		<-entry.done
	}
}
