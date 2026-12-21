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
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
)

func TestLoginGuardAccountAndIPSprayLockout(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	g := newLoginGuardWithClock(func() time.Time { return now })

	// 4 failures are allowed before lockout on the 5th.
	for i := 0; i < 4; i++ {
		if ok, _ := g.Allow("10.0.0.1", "alice"); !ok {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
		if locked, _ := g.RecordFailure("10.0.0.1", "alice"); locked {
			t.Fatalf("attempt %d should not lock yet", i+1)
		}
	}

	// 5th failure locks (10.0.0.1, alice) for 5 minutes.
	locked, dur := g.RecordFailure("10.0.0.1", "alice")
	if !locked || dur != 5*time.Minute {
		t.Fatalf("expected 5m lock on 5th failure, got locked=%v dur=%v", locked, dur)
	}
	if ok, _ := g.Allow("10.0.0.1", "ALICE"); ok {
		t.Fatal("case-insensitive username should be locked")
	}
	// Another IP is not locked out for alice (prevents external DoS on valid user).
	if ok, _ := g.Allow("10.0.0.2", "alice"); !ok {
		t.Fatal("different IP should still be allowed")
	}

	// After 5m01s, lock expires and another 5 failures double lockout to 10m.
	now = now.Add(5*time.Minute + time.Second)
	if ok, _ := g.Allow("10.0.0.1", "alice"); !ok {
		t.Fatal("lock should expire after 5m")
	}
	for i := 0; i < 4; i++ {
		if locked, _ := g.RecordFailure("10.0.0.1", "alice"); locked {
			t.Fatalf("second cycle attempt %d should not lock yet", i+1)
		}
	}
	locked, dur = g.RecordFailure("10.0.0.1", "alice")
	if !locked || dur != 10*time.Minute {
		t.Fatalf("expected progressive 10m lock, got locked=%v dur=%v", locked, dur)
	}

	// Password spraying across distinct usernames from a single IP locks the entire IP at 15 failures.
	for i := 0; i < 14; i++ {
		if locked, _ := g.RecordFailure("10.0.0.9", fmt.Sprintf("user-%d", i)); locked {
			t.Fatalf("spray attempt %d should not lock IP yet", i+1)
		}
	}
	locked, dur = g.RecordFailure("10.0.0.9", "user-14")
	if !locked || dur != 10*time.Minute {
		t.Fatalf("expected 10m IP lock on 15th spray failure, got locked=%v dur=%v", locked, dur)
	}
	if ok, _ := g.Allow("10.0.0.9", "fresh-user"); ok {
		t.Fatal("locked IP should be blocked even for a new username")
	}
}

func TestLoginEndpointBruteForceProtection(t *testing.T) {
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if err := st.EnsureAdmin(context.Background(), "opsuser", "correct-pass-123"); err != nil {
		t.Fatal(err)
	}

	srv := New(st, nil, nil, nil, store.Settings{}, "")
	mux := http.NewServeMux()
	srv.Register(mux)

	postLogin := func(remoteAddr, xff, user, pass string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login",
			strings.NewReader(fmt.Sprintf(`{"username":%q,"password":%q}`, user, pass)))
		req.RemoteAddr = remoteAddr
		nonce, err := protocol.RandomHex(16)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Request-Timestamp", fmt.Sprintf("%d", time.Now().UTC().UnixMilli()))
		req.Header.Set("X-Request-Nonce", nonce)
		if xff != "" {
			req.Header.Set("X-Forwarded-For", xff)
		}
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	// 4 wrong attempts -> 401; spoofing X-Forwarded-For must NOT bypass tracking.
	for i := 0; i < 4; i++ {
		rec := postLogin("192.0.2.10:50000", fmt.Sprintf("198.51.100.%d", i), "opsuser", "wrong")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d (%s)", i+1, rec.Code, rec.Body.String())
		}
	}

	// 5th wrong attempt -> 429 Too Many Requests with Retry-After.
	rec := postLogin("192.0.2.10:50001", "198.51.100.99", "opsuser", "wrong")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("5th attempt: expected 429, got %d (%s)", rec.Code, rec.Body.String())
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if _, ok := payload["retry_after"]; !ok {
		t.Fatalf("expected retry_after in response JSON, got %s", rec.Body.String())
	}

	// Even with the right password from the locked IP, login must remain blocked until lockout expires.
	rec = postLogin("192.0.2.10:50002", "203.0.113.7", "opsuser", "correct-pass-123")
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("locked IP with valid password: expected 429, got %d", rec.Code)
	}

	// A different IP can still log in normally with valid credentials.
	rec = postLogin("192.0.2.20:50000", "", "opsuser", "correct-pass-123")
	if rec.Code != http.StatusOK {
		t.Fatalf("valid login from other IP: expected 200, got %d (%s)", rec.Code, rec.Body.String())
	}
}
