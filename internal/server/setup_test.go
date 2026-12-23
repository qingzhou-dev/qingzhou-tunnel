package server_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/server"
)

func TestFirstRunSetupWizardLifecycle(t *testing.T) {
	adminPort := freePort(t, "tcp")
	tunnelPort := freePort(t, "tcp")
	adminAddr := fmt.Sprintf("127.0.0.1:%d", adminPort)
	tunnelAddr := fmt.Sprintf("127.0.0.1:%d", tunnelPort)

	// Start with NO InitialPassword: must boot into first-run setup mode.
	srv, err := server.New(server.Config{
		AdminAddr:  adminAddr,
		TunnelAddr: tunnelAddr,
		DataDir:    t.TempDir(),
		TLSMode:    "http",
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Run(ctx) }()
	waitTCP(t, adminAddr)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}

	// 1. Setup status must report uninitialized.
	resp, err := client.Get("http://" + adminAddr + "/api/v1/setup/status")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	var st struct {
		Initialized bool `json:"initialized"`
	}
	if err := json.Unmarshal(body, &st); err != nil {
		t.Fatal(err)
	}
	if st.Initialized {
		t.Fatalf("expected initialized=false on fresh DB, got %s", body)
	}

	// 2. Complete setup with replay headers.
	postSetup := func(pw string) int {
		req, _ := http.NewRequest("POST", "http://"+adminAddr+"/api/v1/setup/complete",
			strings.NewReader(fmt.Sprintf(`{"username":"owner","password":%q,"public_tunnel_addr":"tunnel.example.com:7844","public_edge_url":"https://tunnel.example.com","base_domain":"example.com"}`, pw)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Request-Timestamp", fmt.Sprintf("%d", time.Now().UnixMilli()))
		req.Header.Set("X-Request-Nonce", fmt.Sprintf("setup-%d", time.Now().UnixNano()))
		r, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = r.Body.Close()
		return r.StatusCode
	}

	if code := postSetup("StrongPass#2026"); code != http.StatusCreated {
		t.Fatalf("expected 201 Created from setup/complete, got %d", code)
	}

	// 3. Setup must now be locked (409 Conflict).
	if code := postSetup("AnotherPass#2026"); code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on repeated setup/complete, got %d", code)
	}

	// 4. Session issued by setup/complete must authenticate /api/v1/auth/me.
	meResp, err := client.Get("http://" + adminAddr + "/api/v1/auth/me")
	if err != nil {
		t.Fatal(err)
	}
	meBody, _ := io.ReadAll(meResp.Body)
	_ = meResp.Body.Close()
	if meResp.StatusCode != http.StatusOK || !strings.Contains(string(meBody), `"username":"owner"`) {
		t.Fatalf("expected authenticated owner session, status=%d body=%s", meResp.StatusCode, meBody)
	}
}
