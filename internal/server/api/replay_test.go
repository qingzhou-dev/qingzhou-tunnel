package api

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/hub"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/inspector"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
)

func TestAPIReplayCSRFAndSessionInvalidation(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.EnsureAdmin(context.Background(), "opsadmin", "initial-pass-123"); err != nil {
		t.Fatal(err)
	}

	ins := inspector.New(st, 50)
	h := hub.New(st, ins, nil)
	srv := New(st, h, nil, ins, store.Settings{}, "")
	mux := http.NewServeMux()
	srv.Register(mux)

	doReq := func(method, path, body string, cookies []*http.Cookie, tsMs int64, nonce, csrf string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:41000"
		for _, c := range cookies {
			req.AddCookie(c)
		}
		if tsMs > 0 {
			req.Header.Set("X-Request-Timestamp", fmt.Sprintf("%d", tsMs))
		}
		if nonce != "" {
			req.Header.Set("X-Request-Nonce", nonce)
		}
		if csrf != "" {
			req.Header.Set("X-CSRF-Token", csrf)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	nowMs := time.Now().UTC().UnixMilli()

	// 1. Missing replay headers on login -> 400.
	rec := doReq(http.MethodPost, "/api/v1/auth/login", `{"username":"opsadmin","password":"initial-pass-123"}`, nil, 0, "", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("missing replay headers: expected 400, got %d", rec.Code)
	}

	// 2. Expired timestamp -> 400.
	staleMs := time.Now().UTC().Add(-5 * time.Minute).UnixMilli()
	rec = doReq(http.MethodPost, "/api/v1/auth/login", `{"username":"opsadmin","password":"initial-pass-123"}`, nil, staleMs, "0123456789abcdef", "")
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expired timestamp: expected 400, got %d", rec.Code)
	}

	// 3. Valid login -> 200; replaying exact same nonce -> 409.
	loginNonce := "abcdef0123456789abcdef0123456789"
	rec = doReq(http.MethodPost, "/api/v1/auth/login", `{"username":"opsadmin","password":"initial-pass-123"}`, nil, nowMs, loginNonce, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("valid login: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
	var loginResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &loginResp); err != nil {
		t.Fatal(err)
	}
	csrf1, _ := loginResp["csrf_token"].(string)
	if csrf1 == "" {
		t.Fatal("expected csrf_token in login response")
	}
	cookies1 := rec.Result().Cookies()

	replayRec := doReq(http.MethodPost, "/api/v1/auth/login", `{"username":"opsadmin","password":"initial-pass-123"}`, nil, nowMs, loginNonce, "")
	if replayRec.Code != http.StatusConflict {
		t.Fatalf("replayed login nonce: expected 409, got %d", replayRec.Code)
	}

	// 4. Second login session (simulates another stolen/older browser session).
	n2, _ := protocol.RandomHex(16)
	rec2 := doReq(http.MethodPost, "/api/v1/auth/login", `{"username":"opsadmin","password":"initial-pass-123"}`, nil, nowMs, n2, "")
	if rec2.Code != http.StatusOK {
		t.Fatalf("second login: expected 200, got %d", rec2.Code)
	}
	cookies2 := rec2.Result().Cookies()

	// 5. Missing CSRF token on mutating authenticated request -> 403.
	n3, _ := protocol.RandomHex(16)
	noCSRF := doReq(http.MethodPost, "/api/v1/tunnels", `{"name":"t1"}`, cookies1, nowMs, n3, "")
	if noCSRF.Code != http.StatusForbidden {
		t.Fatalf("missing CSRF token: expected 403, got %d", noCSRF.Code)
	}

	// 6. Valid mutating request succeeds; replaying its nonce fails with 409.
	n4, _ := protocol.RandomHex(16)
	okMut := doReq(http.MethodPost, "/api/v1/tunnels", `{"name":"t1"}`, cookies1, nowMs, n4, csrf1)
	if okMut.Code != http.StatusCreated {
		t.Fatalf("create tunnel: expected 201, got %d (%s)", okMut.Code, okMut.Body.String())
	}
	n4Replay := doReq(http.MethodPost, "/api/v1/tunnels", `{"name":"t1"}`, cookies1, nowMs, n4, csrf1)
	if n4Replay.Code != http.StatusConflict {
		t.Fatalf("replayed tunnel create: expected 409, got %d", n4Replay.Code)
	}

	// 7. Changing password invalidates old sessions (cookies1 and cookies2) and returns a rotated session.
	n5, _ := protocol.RandomHex(16)
	pwRec := doReq(http.MethodPost, "/api/v1/auth/password", `{"old_password":"initial-pass-123","new_password":"new-strong-pass-456"}`, cookies1, nowMs, n5, csrf1)
	if pwRec.Code != http.StatusOK {
		t.Fatalf("change password: expected 200, got %d (%s)", pwRec.Code, pwRec.Body.String())
	}

	// Both old sessions must now be rejected as unauthorized.
	if rOld := doReq(http.MethodGet, "/api/v1/auth/me", "", cookies1, 0, "", ""); rOld.Code != http.StatusUnauthorized {
		t.Fatalf("old session 1 should be invalidated, got %d", rOld.Code)
	}
	if rOld2 := doReq(http.MethodGet, "/api/v1/auth/me", "", cookies2, 0, "", ""); rOld2.Code != http.StatusUnauthorized {
		t.Fatalf("old session 2 should be invalidated, got %d", rOld2.Code)
	}

	// Rotated session from password-change response remains valid.
	if rNew := doReq(http.MethodGet, "/api/v1/auth/me", "", pwRec.Result().Cookies(), 0, "", ""); rNew.Code != http.StatusOK {
		t.Fatalf("rotated session should remain valid, got %d", rNew.Code)
	}
}
