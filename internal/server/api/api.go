package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/buildinfo"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/agentdl"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/hub"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/inspector"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/proxy"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
)

const (
	sessionCookieName = "qz_session"
	csrfCookieName    = "qz_csrf"
	requestSkewWindow = 2 * time.Minute
)

type sessionInfo struct {
	UserID    string
	Username  string
	Role      string
	CSRFToken string
	ExpiresAt time.Time
}

type Server struct {
	st             *store.Store
	hub            *hub.Hub
	proxy          *proxy.Proxy
	inspector      *inspector.Inspector
	defaults       store.Settings
	fingerprint    string
	getFingerprint func() string
	certManaged    bool
	rotateCert     func() (string, error)
	loginGuard     *loginGuard
	nonces         *protocol.NonceCache

	mu       sync.RWMutex
	sessions map[string]sessionInfo
}

// SetCertController wires dynamic certificate fingerprint lookup and rotation hooks.
func (s *Server) SetCertController(getFP func() string, managed bool, rotate func() (string, error)) {
	s.getFingerprint = getFP
	s.certManaged = managed
	s.rotateCert = rotate
}

func (s *Server) currentFingerprint() string {
	if s.getFingerprint != nil {
		return s.getFingerprint()
	}
	return s.fingerprint
}

func New(st *store.Store, h *hub.Hub, p *proxy.Proxy, ins *inspector.Inspector, defaults store.Settings, fingerprint string) *Server {
	return &Server{
		st:          st,
		hub:         h,
		proxy:       p,
		inspector:   ins,
		defaults:    defaults,
		fingerprint: fingerprint,
		loginGuard:  newLoginGuard(),
		nonces:      protocol.NewNonceCache(5*time.Minute, 16384),
		sessions:    make(map[string]sessionInfo),
	}
}

func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)

	// First-run setup wizard (only usable before any admin account exists)
	mux.HandleFunc("GET /api/v1/setup/status", s.handleSetupStatus)
	mux.HandleFunc("POST /api/v1/setup/complete", s.handleSetupComplete)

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
	mux.HandleFunc("GET /api/v1/tunnels/{id}/token", s.requireAuth(s.handleGetTunnelToken))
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

	// Audit Logs
	mux.HandleFunc("GET /api/v1/audit-logs", s.requireAuth(s.handleListAuditLogs))

	// System: Agent Downloads & SQLite Maintenance
	mux.HandleFunc("GET /api/v1/system/agent-downloads", s.requireAuth(s.handleAgentDownloads))
	mux.HandleFunc("GET "+protocol.AgentDownloadPrefix, agentdl.Serve)
	mux.HandleFunc("GET /api/v1/system/db", s.requireAuth(s.handleDBStats))
	mux.HandleFunc("POST /api/v1/system/db/migrate", s.requireAuth(s.handleDBMigrate))
	mux.HandleFunc("POST /api/v1/system/db/vacuum", s.requireAuth(s.handleDBVacuum))
	mux.HandleFunc("POST /api/v1/system/db/cleanup", s.requireAuth(s.handleDBCleanup))
	mux.HandleFunc("POST /api/v1/system/db/backup", s.requireAuth(s.handleDBBackup))
	mux.HandleFunc("POST /api/v1/system/tunnel-cert/rotate", s.requireAuth(s.handleRotateTunnelCert))
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	info := buildinfo.Current()
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "ok",
		"version":        info.Version,
		"commit":         info.Commit,
		"online_tunnels": s.hub.OnlineCount(),
	})
}

func (s *Server) handleSetupStatus(w http.ResponseWriter, r *http.Request) {
	initialized, err := s.st.HasAnyUser(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	st, _ := s.st.GetSettings(r.Context(), s.defaults)
	writeJSON(w, http.StatusOK, map[string]any{
		"initialized": initialized,
		"defaults":    st,
	})
}

func (s *Server) handleSetupComplete(w http.ResponseWriter, r *http.Request) {
	if !s.validateReplayHeaders(w, r) {
		return
	}
	initialized, err := s.st.HasAnyUser(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if initialized {
		writeError(w, http.StatusConflict, "system is already initialized")
		return
	}

	var body struct {
		Username         string `json:"username"`
		Password         string `json:"password"`
		PublicTunnelAddr string `json:"public_tunnel_addr"`
		PublicEdgeURL    string `json:"public_edge_url"`
		BaseDomain       string `json:"base_domain"`
		PanelHost        string `json:"panel_host"`
		ACMEEmail        string `json:"acme_email"`
		TLSMode          string `json:"tls_mode"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	u, err := s.st.CreateInitialAdmin(r.Context(), body.Username, body.Password)
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, store.ErrAlreadyInitialized) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error())
		return
	}

	cur, _ := s.st.GetSettings(r.Context(), s.defaults)
	if v := strings.TrimSpace(body.PublicTunnelAddr); v != "" {
		cur.PublicTunnelAddr = v
	}
	if v := strings.TrimRight(strings.TrimSpace(body.PublicEdgeURL), "/"); v != "" {
		cur.PublicEdgeURL = v
	}
	cur.BaseDomain = strings.TrimSpace(body.BaseDomain)
	cur.PanelHost = strings.TrimSpace(body.PanelHost)
	cur.ACMEEmail = strings.TrimSpace(body.ACMEEmail)
	if v := strings.TrimSpace(body.TLSMode); v != "" {
		cur.TLSMode = v
	}
	if err := s.st.SaveSettings(r.Context(), cur); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.proxy.Reload(r.Context())

	sess := s.issueSession(w, r, u.ID, u.Username, u.Role)
	s.audit(r, u.Username, "system.setup_complete", "system", u.ID, "success", "完成首次安装初始化向导")
	writeJSON(w, http.StatusCreated, map[string]any{
		"user":       u,
		"csrf_token": sess.CSRFToken,
		"settings":   cur,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if !s.validateReplayHeaders(w, r) {
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	username := strings.TrimSpace(body.Username)
	clientIP := clientIPFromRequest(r)
	if allowed, retryAfter := s.loginGuard.Allow(clientIP, username); !allowed {
		s.audit(r, username, "auth.login", "user", username, "blocked", "触发登录防爆破锁定")
		writeRateLimitError(w, retryAfter)
		return
	}
	u, err := s.st.AuthenticateUser(r.Context(), username, body.Password)
	if err != nil {
		if locked, retryAfter := s.loginGuard.RecordFailure(clientIP, username); locked {
			s.audit(r, username, "auth.login", "user", username, "blocked", "连续失败触发防爆破锁定")
			writeRateLimitError(w, retryAfter)
			return
		}
		s.audit(r, username, "auth.login", "user", username, "failed", "用户名或密码错误")
		writeError(w, http.StatusUnauthorized, "invalid username or password")
		return
	}
	s.loginGuard.ResetAccount(clientIP, username)
	sess := s.issueSession(w, r, u.ID, u.Username, u.Role)
	s.audit(r, u.Username, "auth.login", "user", u.ID, "success", "登录控制台成功")
	writeJSON(w, http.StatusOK, map[string]any{"user": u, "csrf_token": sess.CSRFToken})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if sess, ok := s.sessionFromReq(r); ok {
		if !s.validateCSRF(w, r, sess) || !s.validateReplayHeaders(w, r) {
			return
		}
		s.audit(r, sess.Username, "auth.logout", "user", sess.UserID, "success", "主动退出登录")
	}
	if c, err := r.Cookie(sessionCookieName); err == nil {
		s.mu.Lock()
		delete(s.sessions, c.Value)
		s.mu.Unlock()
	}
	secure := isHTTPSRequest(r)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) issueSession(w http.ResponseWriter, r *http.Request, userID, username, role string) sessionInfo {
	var raw [32]byte
	_, _ = rand.Read(raw[:])
	sid := base64.RawURLEncoding.EncodeToString(raw[:])

	var csrfRaw [24]byte
	_, _ = rand.Read(csrfRaw[:])
	csrf := base64.RawURLEncoding.EncodeToString(csrfRaw[:])

	sess := sessionInfo{
		UserID:    userID,
		Username:  username,
		Role:      role,
		CSRFToken: csrf,
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour),
	}
	s.mu.Lock()
	s.sessions[sid] = sess
	s.mu.Unlock()

	secure := isHTTPSRequest(r)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sid,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 3600,
	})
	http.SetCookie(w, &http.Cookie{
		Name:     csrfCookieName,
		Value:    csrf,
		Path:     "/",
		HttpOnly: false,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 3600,
	})
	return sess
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
		if isMutatingMethod(r.Method) {
			if !s.validateCSRF(w, r, sess) || !s.validateReplayHeaders(w, r) {
				return
			}
		}
		next(w, r, sess)
	}
}

func (s *Server) validateCSRF(w http.ResponseWriter, r *http.Request, sess sessionInfo) bool {
	got := strings.TrimSpace(r.Header.Get("X-CSRF-Token"))
	if got == "" || subtle.ConstantTimeCompare([]byte(got), []byte(sess.CSRFToken)) != 1 {
		writeError(w, http.StatusForbidden, "invalid or missing CSRF token")
		return false
	}
	return true
}

func (s *Server) validateReplayHeaders(w http.ResponseWriter, r *http.Request) bool {
	tsStr := strings.TrimSpace(r.Header.Get("X-Request-Timestamp"))
	nonce := strings.TrimSpace(r.Header.Get("X-Request-Nonce"))
	if tsStr == "" || len(nonce) < 16 || len(nonce) > 128 {
		writeError(w, http.StatusBadRequest, "missing or invalid request replay headers")
		return false
	}
	tsMs, err := strconv.ParseInt(tsStr, 10, 64)
	if err != nil || !protocol.TimestampWithinWindow(tsMs, time.Now().UTC(), requestSkewWindow) {
		writeError(w, http.StatusBadRequest, "request timestamp expired or invalid")
		return false
	}
	if !s.nonces.Use("http:" + nonce) {
		writeError(w, http.StatusConflict, "replayed request nonce rejected")
		return false
	}
	return true
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func isHTTPSRequest(r *http.Request) bool {
	return r.TLS != nil
}

func (s *Server) handleMe(w http.ResponseWriter, _ *http.Request, sess sessionInfo) {
	writeJSON(w, http.StatusOK, map[string]any{
		"user": map[string]any{
			"id":       sess.UserID,
			"username": sess.Username,
			"role":     sess.Role,
		},
		"csrf_token": sess.CSRFToken,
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
	clientIP := clientIPFromRequest(r)
	if allowed, retryAfter := s.loginGuard.AllowPasswordChange(clientIP, sess.UserID); !allowed {
		writeRateLimitError(w, retryAfter)
		return
	}
	if err := s.st.UpdateUserPassword(r.Context(), sess.UserID, body.OldPassword, body.NewPassword); err != nil {
		if locked, retryAfter := s.loginGuard.RecordPasswordChangeFailure(clientIP, sess.UserID); locked {
			s.audit(r, sess.Username, "auth.password_change", "user", sess.UserID, "blocked", "修改密码连续失败触发锁定")
			writeRateLimitError(w, retryAfter)
			return
		}
		s.audit(r, sess.Username, "auth.password_change", "user", sess.UserID, "failed", "当前密码校验失败")
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.loginGuard.ResetPasswordChange(clientIP, sess.UserID)

	// Invalidate all existing sessions for this user and rotate the active session.
	s.mu.Lock()
	for sid, info := range s.sessions {
		if info.UserID == sess.UserID {
			delete(s.sessions, sid)
		}
	}
	s.mu.Unlock()
	rotated := s.issueSession(w, r, sess.UserID, sess.Username, sess.Role)
	s.audit(r, sess.Username, "auth.password_change", "user", sess.UserID, "success", "修改管理员密码并清理旧会话")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "csrf_token": rotated.CSRFToken})
}

func (s *Server) handleDashboardStats(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	minutes, _ := strconv.Atoi(r.URL.Query().Get("minutes"))
	st, err := s.st.GetDashboardStats(r.Context(), minutes)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	st.OnlineTunnels = s.hub.OnlineCount()
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleDashboardTimeseries(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	minutes, _ := strconv.Atoi(r.URL.Query().Get("minutes"))
	tunnelID := strings.TrimSpace(r.URL.Query().Get("tunnel_id"))
	pts, err := s.st.GetTrafficTimeseries(r.Context(), minutes, tunnelID)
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
	minutes, _ := strconv.Atoi(r.URL.Query().Get("minutes"))
	latest := buildinfo.Normalize(buildinfo.Version)
	rt := s.hub.RuntimeSnapshot()
	traffic24h, _ := s.st.GetTunnelTraffic24h(r.Context(), minutes)
	for i := range tunnels {
		tunnels[i].LatestAgentVersion = latest
		if tr, ok := traffic24h[tunnels[i].ID]; ok {
			tunnels[i].BytesIn24h = tr[0]
			tunnels[i].BytesOut24h = tr[1]
		}
		if st, ok := rt[tunnels[i].ID]; ok {
			tunnels[i].Status = "online"
			tunnels[i].TransportMode = st.TransportMode
			tunnels[i].RTTMs = st.RTTMs
			tunnels[i].ActiveStreams = st.ActiveStreams
		} else {
			tunnels[i].Status = "offline"
		}
		if tunnels[i].ClientVersion != "" {
			tunnels[i].UpdateAvailable = buildinfo.IsOutdated(tunnels[i].ClientVersion, latest)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tunnels": tunnels})
}

func (s *Server) handleCreateTunnel(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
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
	s.audit(r, sess.Username, "tunnel.create", "tunnel", t.ID, "success", "创建隧道："+t.Name)
	settings, _ := s.st.GetSettings(r.Context(), s.defaults)
	writeJSON(w, http.StatusCreated, map[string]any{
		"tunnel":   t,
		"token":    token,
		"commands": s.buildAgentCommands(settings, adminOriginFromRequest(r), token, t.Name),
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
	minutes, _ := strconv.Atoi(r.URL.Query().Get("minutes"))
	latest := buildinfo.Normalize(buildinfo.Version)
	t.LatestAgentVersion = latest
	if traffic24h, err := s.st.GetTunnelTraffic24h(r.Context(), minutes); err == nil {
		if tr, ok := traffic24h[id]; ok {
			t.BytesIn24h = tr[0]
			t.BytesOut24h = tr[1]
		}
	}
	if st, ok := s.hub.RuntimeSnapshot()[id]; ok {
		t.Status = "online"
		t.TransportMode = st.TransportMode
		t.RTTMs = st.RTTMs
		t.ActiveStreams = st.ActiveStreams
	} else {
		t.Status = "offline"
	}
	if t.ClientVersion != "" {
		t.UpdateAvailable = buildinfo.IsOutdated(t.ClientVersion, latest)
	}
	writeJSON(w, http.StatusOK, map[string]any{"tunnel": t})
}

func (s *Server) handleUpdateTunnel(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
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
	s.audit(r, sess.Username, "tunnel.update", "tunnel", t.ID, "success", "更新隧道名称："+t.Name)
	writeJSON(w, http.StatusOK, map[string]any{"tunnel": t})
}

func (s *Server) handleDeleteTunnel(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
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
	s.audit(r, sess.Username, "tunnel.delete", "tunnel", id, "success", "删除隧道及其关联路由")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGetTunnelToken(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	id := r.PathValue("id")
	t, token, err := s.st.GetTunnelToken(r.Context(), id)
	if err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, store.ErrNotFound) {
			status = http.StatusNotFound
		}
		writeError(w, status, err.Error())
		return
	}
	available := token != ""
	var commands map[string]string
	if available {
		settings, _ := s.st.GetSettings(r.Context(), s.defaults)
		commands = s.buildAgentCommands(settings, adminOriginFromRequest(r), token, t.Name)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tunnel":          t,
		"token":           token,
		"token_available": available,
		"commands":        commands,
	})
}

func (s *Server) handleRotateToken(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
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
	s.audit(r, sess.Username, "tunnel.rotate_token", "tunnel", t.ID, "success", "轮换隧道密钥："+t.Name)
	settings, _ := s.st.GetSettings(r.Context(), s.defaults)
	writeJSON(w, http.StatusOK, map[string]any{
		"tunnel":   t,
		"token":    token,
		"commands": s.buildAgentCommands(settings, adminOriginFromRequest(r), token, t.Name),
	})
}

func (s *Server) handleKickTunnel(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
	id := r.PathValue("id")
	kicked := s.hub.Kick(id, "disconnected by administrator")
	detail := "客户端未在线"
	if kicked {
		detail = "强制断开在线客户端连接"
	}
	s.audit(r, sess.Username, "tunnel.kick", "tunnel", id, "success", detail)
	writeJSON(w, http.StatusOK, map[string]any{"kicked": kicked})
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	tunnelID := r.URL.Query().Get("tunnel_id")
	rules, err := s.st.ListRules(r.Context(), tunnelID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	errs := s.proxy.TCPListenerErrors()
	for i := range rules {
		if rules[i].Enabled && rules[i].PublicPort > 0 {
			if msg, ok := errs[rules[i].PublicPort]; ok {
				rules[i].ListenError = msg
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
	var body store.Rule
	body.OriginTLSVerify = true
	body.Enabled = true
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid rule payload")
		return
	}
	if body.Enabled && body.PublicPort > 0 && (body.Protocol == protocol.RuleProtocolTCP || body.Protocol == protocol.RuleProtocolSSH) {
		if err := s.proxy.CheckPortAvailable(body.PublicPort, 0); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	created, err := s.st.CreateRule(r.Context(), &body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.proxy.Reload(r.Context())
	if msg, ok := s.proxy.TCPListenerErrors()[created.PublicPort]; ok && created.Enabled && created.PublicPort > 0 {
		created.ListenError = msg
	}
	s.hub.PushConfig(r.Context(), created.TunnelID)
	s.audit(r, sess.Username, "rule.create", "rule", created.ID, "success",
		fmt.Sprintf("新增路由 %s%s -> %s", created.Hostname, created.PathPrefix, created.ServiceURL))
	writeJSON(w, http.StatusCreated, map[string]any{"rule": created})
}

func (s *Server) handleUpdateRule(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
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
	prevOwnedPort := 0
	if prev.Enabled {
		prevOwnedPort = prev.PublicPort
	}
	if body.Enabled && body.PublicPort > 0 && (body.Protocol == protocol.RuleProtocolTCP || body.Protocol == protocol.RuleProtocolSSH) {
		if err := s.proxy.CheckPortAvailable(body.PublicPort, prevOwnedPort); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	updated, err := s.st.UpdateRule(r.Context(), id, &body)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	_ = s.proxy.Reload(r.Context())
	if msg, ok := s.proxy.TCPListenerErrors()[updated.PublicPort]; ok && updated.Enabled && updated.PublicPort > 0 {
		updated.ListenError = msg
	}
	s.hub.PushConfig(r.Context(), updated.TunnelID)
	if prev.TunnelID != updated.TunnelID {
		s.hub.PushConfig(r.Context(), prev.TunnelID)
	}
	stateText := "停用"
	if updated.Enabled {
		stateText = "启用"
	}
	s.audit(r, sess.Username, "rule.update", "rule", updated.ID, "success",
		fmt.Sprintf("更新路由 %s%s（状态：%s）", updated.Hostname, updated.PathPrefix, stateText))
	writeJSON(w, http.StatusOK, map[string]any{"rule": updated})
}

func (s *Server) handleDeleteRule(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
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
	s.audit(r, sess.Username, "rule.delete", "rule", id, "success", "删除路由（所属隧道："+tunnelID+"）")
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleReorderRules(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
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
	s.audit(r, sess.Username, "rule.reorder", "rule", "", "success", fmt.Sprintf("调整 %d 条路由优先级", len(body.IDs)))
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
		"server_fingerprint": s.currentFingerprint(),
		"cert_managed":       s.certManaged,
	})
}

func (s *Server) handleRotateTunnelCert(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
	if s.rotateCert == nil || !s.certManaged {
		writeError(w, http.StatusBadRequest, "externally configured TLS certificate cannot be rotated from dashboard")
		return
	}
	fp, err := s.rotateCert()
	if err != nil {
		s.audit(r, sess.Username, "system.tunnel_cert_rotate", "certificate", "tunnel", "failed", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, sess.Username, "system.tunnel_cert_rotate", "certificate", "tunnel", "success", "轮换隧道通信证书，新指纹："+fp[:16]+"...")
	writeJSON(w, http.StatusOK, map[string]any{
		"server_fingerprint": fp,
	})
}

func (s *Server) handleSaveSettings(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
	cur, _ := s.st.GetSettings(r.Context(), s.defaults)
	if err := readJSON(r, &cur); err != nil {
		writeError(w, http.StatusBadRequest, "invalid settings payload")
		return
	}
	if err := s.st.SaveSettings(r.Context(), cur); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.proxy.Reload(r.Context())
	s.audit(r, sess.Username, "settings.update", "settings", "global", "success",
		fmt.Sprintf("更新接入设置：隧道 %s，边缘 %s", cur.PublicTunnelAddr, cur.PublicEdgeURL))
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

func (s *Server) handleListAuditLogs(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	prefix := r.URL.Query().Get("prefix")
	query := r.URL.Query().Get("q")
	logs, total, err := s.st.ListAuditLogs(r.Context(), store.AuditFilter{
		Limit:  limit,
		Offset: offset,
		Prefix: prefix,
		Query:  query,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"logs":  logs,
		"total": total,
	})
}

func (s *Server) handleAgentDownloads(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	adminBase := adminOriginFromRequest(r)
	info := buildinfo.Current()
	writeJSON(w, http.StatusOK, map[string]any{
		"edge_url":   adminBase,
		"admin_url":  adminBase,
		"version":    info.Version,
		"commit":     info.Commit,
		"build_time": info.BuildTime,
		"platforms":  agentdl.ListStatus(),
	})
}

func (s *Server) handleDBStats(w http.ResponseWriter, r *http.Request, _ sessionInfo) {
	st, err := s.st.GetDBStats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleDBMigrate(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
	applied, ver, err := s.st.RunMigrations(r.Context())
	if err != nil {
		s.audit(r, sess.Username, "system.db_migrate", "database", "", "failed", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, sess.Username, "system.db_migrate", "database", "", "success",
		fmt.Sprintf("检查并执行结构迁移：新增 %d 项，当前版本 v%d", applied, ver))
	writeJSON(w, http.StatusOK, map[string]any{
		"applied_count":  applied,
		"schema_version": ver,
		"latest_version": store.LatestSchemaVersion(),
	})
}

func (s *Server) handleDBVacuum(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
	res, err := s.st.VacuumDB(r.Context())
	if err != nil {
		s.audit(r, sess.Username, "system.db_vacuum", "database", "", "failed", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, sess.Username, "system.db_vacuum", "database", "", "success",
		fmt.Sprintf("压缩数据库：优化前 %d 字节，优化后 %d 字节，回收 %d 字节", res.BeforeBytes, res.AfterBytes, res.ReclaimedBytes))
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDBCleanup(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
	var body struct {
		RetentionDays int  `json:"retention_days"`
		CleanMetrics  bool `json:"clean_metrics"`
		CleanAudit    bool `json:"clean_audit"`
	}
	if err := readJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid cleanup payload")
		return
	}
	if !body.CleanMetrics && !body.CleanAudit {
		writeError(w, http.StatusBadRequest, "select at least one cleanup target")
		return
	}
	res, err := s.st.CleanupOldData(r.Context(), body.RetentionDays, body.CleanMetrics, body.CleanAudit)
	if err != nil {
		s.audit(r, sess.Username, "system.db_cleanup", "database", "", "failed", err.Error())
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(r, sess.Username, "system.db_cleanup", "database", "", "success",
		fmt.Sprintf("清理 %d 天前历史数据：流量指标 %d 条，审计日志 %d 条", body.RetentionDays, res.DeletedMetrics, res.DeletedAuditLogs))
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleDBBackup(w http.ResponseWriter, r *http.Request, sess sessionInfo) {
	tmpFile, err := s.st.BackupToTempFile(r.Context())
	if err != nil {
		s.audit(r, sess.Username, "system.db_backup", "database", "", "failed", err.Error())
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer func() { _ = os.Remove(tmpFile) }()

	f, err := os.Open(tmpFile)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()

	filename := fmt.Sprintf("qingzhou-backup-%s.db", time.Now().UTC().Format("20060102-150405"))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)

	s.audit(r, sess.Username, "system.db_backup", "database", "", "success", "导出数据库备份："+filename)
}

func (s *Server) audit(r *http.Request, actor, action, resourceType, resourceID, status, detail string) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	_ = s.st.AddAuditLog(ctx, store.AuditLog{
		Actor:        actor,
		Action:       action,
		ResourceType: resourceType,
		ResourceID:   resourceID,
		Detail:       detail,
		ClientIP:     clientIPFromRequest(r),
		Status:       status,
	})
}

func adminOriginFromRequest(r *http.Request) string {
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	host := strings.TrimSpace(r.Host)
	if host == "" {
		host = "127.0.0.1:8080"
	}
	return scheme + "://" + host
}

func (s *Server) buildAgentCommands(st store.Settings, adminBase, token, name string) map[string]string {
	addr := st.PublicTunnelAddr
	if addr == "" {
		addr = "127.0.0.1:7844"
	}
	dlBase := strings.TrimRight(adminBase, "/")
	if dlBase == "" {
		dlBase = "http://127.0.0.1:8080"
	}
	pinFlag := ""
	if fp := s.currentFingerprint(); fp != "" {
		pinFlag = fmt.Sprintf(" --server-fingerprint %s", fp)
	}
	cli := fmt.Sprintf("qingzhou-agent run --server %s --token %s%s", addr, token, pinFlag)
	dlLinuxAmd64 := fmt.Sprintf("curl -fL \"%s/_qingzhou/agent/linux-amd64\" -o qingzhou-agent && chmod +x qingzhou-agent && ./%s", dlBase, cli)
	dlLinuxArm64 := fmt.Sprintf("curl -fL \"%s/_qingzhou/agent/linux-arm64\" -o qingzhou-agent && chmod +x qingzhou-agent && ./%s", dlBase, cli)
	dlDarwinArm64 := fmt.Sprintf("curl -fL \"%s/_qingzhou/agent/darwin-arm64\" -o qingzhou-agent && chmod +x qingzhou-agent && ./%s", dlBase, cli)
	dlDarwinAmd64 := fmt.Sprintf("curl -fL \"%s/_qingzhou/agent/darwin-amd64\" -o qingzhou-agent && chmod +x qingzhou-agent && ./%s", dlBase, cli)
	dlWindows := fmt.Sprintf("Invoke-WebRequest -Uri \"%s/_qingzhou/agent/windows-amd64.exe\" -OutFile \"qingzhou-agent.exe\"; .\\qingzhou-agent.exe run --server %s --token %s%s", dlBase, addr, token, pinFlag)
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
		"cli":                  cli,
		"docker":               docker,
		"systemd":              systemd,
		"download_linux_amd64": dlLinuxAmd64,
		"download_linux_arm64": dlLinuxArm64,
		"download_darwin_arm64": dlDarwinArm64,
		"download_darwin_amd64": dlDarwinAmd64,
		"download_windows":      dlWindows,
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

func writeRateLimitError(w http.ResponseWriter, retryAfter time.Duration) {
	secs := max(1, int(retryAfter.Round(time.Second).Seconds()))
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeJSON(w, http.StatusTooManyRequests, map[string]any{
		"error":       fmt.Sprintf("too many failed login attempts, please try again in %d seconds", secs),
		"retry_after": secs,
	})
}
