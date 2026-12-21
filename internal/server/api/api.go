package api

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/server/hub"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/inspector"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/proxy"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
)

const sessionCookieName = "qz_session"

type sessionInfo struct {
	UserID    string
	Username  string
	Role      string
	ExpiresAt time.Time
}

type Server struct {
	st          *store.Store
	hub         *hub.Hub
	proxy       *proxy.Proxy
	inspector   *inspector.Inspector
	defaults    store.Settings
	fingerprint string

	mu       sync.RWMutex
	sessions map[string]sessionInfo
}

func New(st *store.Store, h *hub.Hub, p *proxy.Proxy, ins *inspector.Inspector, defaults store.Settings, fingerprint string) *Server {
	return &Server{
		st:          st,
		hub:         h,
		proxy:       p,
		inspector:   ins,
		defaults:    defaults,
		fingerprint: fingerprint,
		sessions:    make(map[string]sessionInfo),
	}
}

func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)

	// Auth
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/me", s.requireAuth(s.handleMe))
	mux.HandleFunc("POST /api/v1/auth/password", s.requireAuth(s.handleChangePassword))

	// Dashboard
	mux.HandleFunc("GET /api/v1/dashboard/stats", s.requireAuth(s.handleDashboardStats))
	mux.HandleFunc("GET /api/v1/dashboard/timeseries", s.requireAuth(s.handleDashboardTimeseries))

	// Tunnels
	mux.HandleFunc("GET /api/v1/tunnels", s.requireAuth(s.handleListTunnels))
	mux.HandleFunc("POST /api/v1/tunnels", s.requireAuth(s.handleCreateTunnel))
	mux.HandleFunc("GET /api/v1/tunnels/{id}", s.requireAuth(s.handleGetTunnel))
	mux.HandleFunc("PATCH /api/v1/tunnels/{id}", s.requireAuth(s.handleUpdateTunnel))
	mux.HandleFunc("DELETE /api/v1/tunnels/{id}", s.requireAuth(s.handleDeleteTunnel))
	mux.HandleFunc("POST /api/v1/tunnels/{id}/rotate-token", s.requireAuth(s.handleRotateToken))
	mux.HandleFunc("POST /api/v1/tunnels/{id}/kick", s.requireAuth(s.handleKickTunnel))

	// Rules (Ingress)
	mux.HandleFunc("GET /api/v1/rules", s.requireAuth(s.handleListRules))
	mux.HandleFunc("POST /api/v1/rules", s.requireAuth(s.handleCreateRule))
	mux.HandleFunc("PATCH /api/v1/rules/{id}", s.requireAuth(s.handleUpdateRule))
	mux.HandleFunc("DELETE /api/v1/rules/{id}", s.requireAuth(s.handleDeleteRule))
	mux.HandleFunc("POST /api/v1/rules/reorder", s.requireAuth(s.handleReorderRules))

	// Settings
	mux.HandleFunc("GET /api/v1/settings", s.requireAuth(s.handleGetSettings))
	mux.HandleFunc("PATCH /api/v1/settings", s.requireAuth(s.handleSaveSettings))

	// Live Inspector
	mux.HandleFunc("GET /api/v1/inspector/logs", s.requireAuth(s.handleInspectorLogs))
	mux.HandleFunc("GET /api/v1/inspector/stream", s.requireAuth(s.handleInspectorStream))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"online_tunnels": s.hub.OnlineCount(),
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	u, err := s.st.AuthenticateUser(r.Context(), strings.TrimSpace(body.Username), body.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	var raw [32]byte
	_, _ = rand.Read(raw[:])
	sid := base64.RawURLEncoding.EncodeToString(raw[:])
	s.mu.Lock()
	s.sessions[sid] = sessionInfo{
		UserID:    u.ID,
		Username:  u.Username,
		Role:      u.Role,
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
	}
	s.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 3600,
	})
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil {
		s.mu.Lock()
		delete(s.sessions, c.Value)
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) sessionFromReq(r *http.Request) (sessionInfo, bool) {
	c, err := r.Cookie(sessionCookieName)
	if err != nil || c.Value == "" {
		return sessionInfo{}, false
	}
	s.mu.RLock()
	info, ok := s.sessions[c.Value]
	s.mu.RUnlock()
	if !ok || time.Now().After(info.ExpiresAt) {
		return sessionInfo{}, false
	}
	return info, true
}

func (s *Server) requireAuth(next func(http.ResponseWriter, *http.Request, sessionInfo)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, ok := s.sessionFromReq(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r, sess)
	}
}

func (s *Server) handleMe(w http.ResponseWriter, _ *http.Request, sess sessionInfo) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id":       sess.UserID,
			"username": sess.Username,
			"role":     sess.Role,
		},
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
	var body struct {
		OldPassword string `json:"old_password"`
		NewPassword string `json:"new_password"`
	}
	if err := readJSON(r, &body); err != nil || len(body.NewPassword) < 6 {
		writeError(w, http.StatusBadRequest, "new password must be at least 6 characters")
		return
	}
	if err := s.st.UpdateUserPassword(r.Context(), sess.UserID, body.OldPassword, body.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDashboardStats(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	st, err := s.st.GetDashboardStats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	st.OnlineTunnels = s.hub.OnlineCount()
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleDashboardTimeseries(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	minutes, _ := strconv.Atoi(r.URL.Query().Get("minutes"))
	pts, err := s.st.GetTrafficTimeseries(r.Context(), minutes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"points": pts})
}

func (s *Server) handleListTunnels(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	tunnels, err := s.st.ListTunnels(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	rt := s.hub.RuntimeSnapshot()
	for i := range tunnels {
		if st, ok := rt[tunnels[i].ID]; ok {
			tunnels[i].Status = "online"
			tunnels[i].TransportMode = st.TransportMode
			tunnels[i].RTTMs = st.RTTMs
			tunnels[i].ActiveStreams = st.ActiveStreams
		} else {
			tunnels[i].Status = "offline"
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tunnels": tunnels})
}

func (s *Server) handleCreateTunnel(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "tunnel name is required")
		return
	}
	t, token, err := s.st.CreateTunnel(r.Context(), body.Name, body.Description)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	settings, _ := s.st.GetSettings(r.Context(), s.defaults)
	writeJSON(w, http.StatusCreated, map[string]any{
		"tunnel":   t,
		"token":    token,
		"commands": s.buildAgentCommands(settings, token, t.Name),
	})
}

func (s *Server) handleGetTunnel(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	id := r.PathValue("id")
	t, err := s.st.GetTunnel(r.Context(), id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	if st, ok := s.hub.RuntimeSnapshot()[id]; ok {
		t.Status = "online"
		t.TransportMode = st.TransportMode
		t.RTTMs = st.RTTMs
		t.ActiveStreams = st.ActiveStreams
	} else {
		t.Status = "offline"
	}
	writeJSON(w, http.StatusOK, map[string]any{"tunnel": t})
}

func (s *Server) handleUpdateTunnel(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	id := r.PathValue("id")
	var body struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := readJSON(r, &body); err != nil || strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "tunnel name is required")
		return
	}
	t, err := s.st.UpdateTunnel(r.Context(), id, body.Name, body.Description)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tunnel": t})
}

func (s *Server) handleDeleteTunnel(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	id := r.PathValue("id")
	s.hub.Kick(id, "tunnel deleted")
	if err := s.st.DeleteTunnel(r.Context(), id); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	_ = s.proxy.Reload(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleRotateToken(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	id := r.PathValue("id")
	t, token, err := s.st.RotateTunnelToken(r.Context(), id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	s.hub.Kick(id, "token rotated")
	settings, _ := s.st.GetSettings(r.Context(), s.defaults)
	writeJSON(w, http.StatusOK, map[string]any{
		"tunnel":   t,
		"token":    token,
		"commands": s.buildAgentCommands(settings, token, t.Name),
	})
}

func (s *Server) handleKickTunnel(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	id := r.PathValue("id")
	kicked := s.hub.Kick(id, "disconnected by administrator")
	writeJSON(w, http.StatusOK, map[string]any{"kicked": kicked})
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	tunnelID := r.URL.Query().Get("tunnel_id")
	rules, err := s.st.ListRules(r.Context(), tunnelID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	var body store.Rule
	body.OriginTLSVerify = true
	body.Enabled = true
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid rule payload")
		return
	}
	created, err := s.st.CreateRule(r.Context(), &body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.proxy.Reload(r.Context())
	s.hub.PushConfig(r.Context(), created.TunnelID)
	writeJSON(w, http.StatusCreated, map[string]any{"rule": created})
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	id := r.PathValue("id")
	prev, err := s.st.GetRule(r.Context(), id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	body := *prev
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid rule payload")
		return
	}
	updated, err := s.st.UpdateRule(r.Context(), id, &body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.proxy.Reload(r.Context())
	s.hub.PushConfig(r.Context(), updated.TunnelID)
	if prev.TunnelID != updated.TunnelID {
		s.hub.PushConfig(r.Context(), prev.TunnelID)
	}
	writeJSON(w, http.StatusOK, map[string]any{"rule": updated})
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	id := r.PathValue("id")
	tunnelID, err := s.st.DeleteRule(r.Context(), id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	_ = s.proxy.Reload(r.Context())
	s.hub.PushConfig(r.Context(), tunnelID)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleReorderRules(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	var body struct {
		IDs []string `json:"ids"`
	}
	if err := readJSON(r, &body); err != nil || len(body.IDs) == 0 {
		writeError(w, http.StatusBadRequest, "ids are required")
		return
	}
	if err := s.st.ReorderRules(r.Context(), body.IDs); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.proxy.Reload(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGetSettings(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	st, err := s.st.GetSettings(r.Context(), s.defaults)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings":           st,
		"server_fingerprint": s.fingerprint,
	})
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	cur, _ := s.st.GetSettings(r.Context(), s.defaults)
	if err := readJSON(r, &cur); err != nil {
		writeError(w, http.StatusBadRequest, "invalid settings payload")
		return
	}
	if err := s.st.SaveSettings(r.Context(), cur); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": cur})
}

func (s *Server) handleInspectorLogs(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	tunnelID := r.URL.Query().Get("tunnel_id")
	hostname := r.URL.Query().Get("hostname")
	logs := s.inspector.Recent(limit, tunnelID, hostname)
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Server) handleInspectorStream(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, unsub := s.inspector.Subscribe()
	defer unsub()

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	_, _ = fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			_, _ = fmt.Fprintf(w, ": ping\n\n")
			flusher.Flush()
		case ev, open := <-ch:
			if !open {
				return
			}
			b, err := json.Marshal(ev)
			if err != nil {
				continue
			}
			_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
			flusher.Flush()
		}
	}
}

func (s *Server) buildAgentCommands(st store.Settings, token, name string) map[string]string {
	addr := st.PublicTunnelAddr
	if addr == "" {
		addr = "127.0.0.1:7844"
	}
	pinFlag := ""
	if s.fingerprint != "" {
		pinFlag = fmt.Sprintf(" --server-fingerprint %s", s.fingerprint)
	}
	cli := fmt.Sprintf("qingzhou-agent run --server %s --token %s%s", addr, token, pinFlag)
	docker := fmt.Sprintf(`docker run -d --restart unless-stopped --name qz-%s --network host ghcr.io/qingzhou/qingzhou-agent:latest run --server %s --token %s%s`,
		sanitizeName(name), addr, token, pinFlag)
	systemd := fmt.Sprintf(`[Unit]
Description=Qingzhou Tunnel Agent (%s)
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/local/bin/%s
Restart=always
RestartSec=3

[Install]
WantedBy=multi-user.target`, name, cli)
	return map[string]string{
		"cli":     cli,
		"docker":  docker,
		"systemd": systemd,
	}
}

func sanitizeName(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "agent"
	}
	return b.String()
}

func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	buf := make([]byte, 0, 512)
	tmp := make([]byte, 4096)
	for {
		n, err := r.Body.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
			if len(buf) > 2*1024*1024 {
				return errors.New("body too large")
			}
		}
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			return err
		}
	}
	if len(buf) == 0 {
		return nil
	}
	return json.Unmarshal(buf, v)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	b, err := json.Marshal(v)
	if err != nil {
		return
	}
	_, _ = w.Write(b)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"error": msg})
}
