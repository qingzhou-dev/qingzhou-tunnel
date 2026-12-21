package server_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/qingzhou/qingzhou-tunnel/internal/agent"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/server"
)

func freePort(t *testing.T, network string) int {
	t.Helper()
	if network == "udp" {
		pc, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer pc.Close()
		return pc.LocalAddr().(*net.UDPAddr).Port
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

func waitTCP(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		c, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err == nil {
			_ = c.Close()
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", addr)
}

func TestEndToEndDualStackAndTCP(t *testing.T) {
	// 1. Local origin HTTP + WebSocket echo server.
	originMux := http.NewServeMux()
	originMux.HandleFunc("/hello", func(w http.ResponseWriter, r *http.Request) {
		_, _ = fmt.Fprintf(w, "hello:%s:%s", r.Host, r.Header.Get("X-Real-IP"))
	})
	originMux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, &websocket.AcceptOptions{InsecureSkipVerify: true})
		if err != nil {
			return
		}
		defer c.Close(websocket.StatusNormalClosure, "")
		typ, msg, err := c.Read(r.Context())
		if err != nil {
			return
		}
		_ = c.Write(r.Context(), typ, append([]byte("echo:"), msg...))
	})
	originSrv := httptest.NewServer(originMux)
	defer originSrv.Close()

	// 2. Local TCP echo server (simulating SSH/Postgres).
	tcpLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer tcpLn.Close()
	go func() {
		for {
			c, err := tcpLn.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				_, _ = io.Copy(conn, conn)
			}(c)
		}
	}()

	// 3. Start qingzhou-server with dual-stack tunnel listener.
	httpPort := freePort(t, "tcp")
	adminPort := freePort(t, "tcp")
	tunnelPort := freePort(t, "tcp")
	edgeAddr := fmt.Sprintf("127.0.0.1:%d", httpPort)
	adminAddr := fmt.Sprintf("127.0.0.1:%d", adminPort)
	tunnelAddr := fmt.Sprintf("127.0.0.1:%d", tunnelPort)

	srv, err := server.New(server.Config{
		HTTPAddr:         edgeAddr,
		AdminAddr:        adminAddr,
		TunnelAddr:       tunnelAddr,
		DataDir:          t.TempDir(),
		PublicEdgeURL:    "http://" + edgeAddr,
		PublicTunnelAddr: tunnelAddr,
		TLSMode:          "http",
		InitialAdmin:     "admin",
		InitialPassword:  "secret123",
	})
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Run(ctx) }()

	waitTCP(t, adminAddr)
	waitTCP(t, edgeAddr)
	waitTCP(t, tunnelAddr)

	// 4. Verify embedded Vue 3 SPA is served at /.
	resp, err := http.Get("http://" + adminAddr + "/")
	if err != nil {
		t.Fatalf("GET /: %v", err)
	}
	htmlBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(htmlBody), "轻舟隧道") {
		t.Fatalf("unexpected SPA response: status=%d body=%s", resp.StatusCode, htmlBody)
	}

	// 5. Authenticate admin API.
	jar, _ := cookiejar.New(nil)
	apiClient := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	var csrfToken string
	apiPost := func(path, body string) map[string]any {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, "http://"+adminAddr+path, strings.NewReader(body))
		if err != nil {
			t.Fatalf("NEW POST %s: %v", path, err)
		}
		nonce, err := protocol.RandomHex(16)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Request-Timestamp", fmt.Sprintf("%d", time.Now().UTC().UnixMilli()))
		req.Header.Set("X-Request-Nonce", nonce)
		if csrfToken != "" {
			req.Header.Set("X-CSRF-Token", csrfToken)
		}
		r, err := apiClient.Do(req)
		if err != nil {
			t.Fatalf("POST %s: %v", path, err)
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode >= 300 {
			t.Fatalf("POST %s status=%d body=%s", path, r.StatusCode, b)
		}
		var out map[string]any
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("unmarshal %s: %v", path, err)
		}
		if tok, ok := out["csrf_token"].(string); ok && tok != "" {
			csrfToken = tok
		}
		return out
	}

	apiPost("/api/v1/auth/login", `{"username":"admin","password":"secret123"}`)

	// Fetch server TLS fingerprint for pinning.
	sr, err := apiClient.Get("http://" + adminAddr + "/api/v1/settings")
	if err != nil {
		t.Fatal(err)
	}
	sb, _ := io.ReadAll(sr.Body)
	_ = sr.Body.Close()
	var settingsResp struct {
		Fingerprint string `json:"server_fingerprint"`
	}
	if err := json.Unmarshal(sb, &settingsResp); err != nil || settingsResp.Fingerprint == "" {
		t.Fatalf("missing server fingerprint: %s (%v)", sb, err)
	}

	// Create tunnel.
	created := apiPost("/api/v1/tunnels", `{"name":"e2e-tunnel","description":"test"}`)
	tunnelID := created["tunnel"].(map[string]any)["id"].(string)
	token := created["token"].(string)

	// Add initial HTTP route.
	apiPost("/api/v1/rules", fmt.Sprintf(
		`{"tunnel_id":%q,"hostname":"app.test.local","protocol":"http","service_url":%q,"enabled":true}`,
		tunnelID, originSrv.URL,
	))

	// Run full test suite for BOTH QUIC and TLS+yamux transports!
	for i, mode := range []protocol.TransportMode{protocol.TransportQUIC, protocol.TransportTLSYamux} {
		t.Run(string(mode), func(t *testing.T) {
			agCtx, agCancel := context.WithCancel(ctx)
			defer agCancel()

			ag, err := agent.New(agent.Config{
				ServerAddr:        tunnelAddr,
				Token:             token,
				TransportMode:     mode,
				ServerFingerprint: settingsResp.Fingerprint,
				Version:           "test",
			})
			if err != nil {
				t.Fatal(err)
			}
			go func() { _ = ag.Run(agCtx) }()

			// Wait until tunnel shows online via API.
			waitOnline := time.Now().Add(5 * time.Second)
			for time.Now().Before(waitOnline) {
				tr, err := apiClient.Get("http://" + adminAddr + "/api/v1/tunnels/" + tunnelID)
				if err == nil {
					b, _ := io.ReadAll(tr.Body)
					_ = tr.Body.Close()
					if strings.Contains(string(b), `"status":"online"`) && strings.Contains(string(b), string(mode)) {
						break
					}
				}
				time.Sleep(50 * time.Millisecond)
			}

			// Test HTTP forwarding.
			req, _ := http.NewRequest("GET", "http://"+edgeAddr+"/hello", nil)
			req.Host = "app.test.local"
			hresp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("edge HTTP request failed: %v", err)
			}
			hb, _ := io.ReadAll(hresp.Body)
			_ = hresp.Body.Close()
			if hresp.StatusCode != 200 || !strings.HasPrefix(string(hb), "hello:app.test.local:") {
				t.Fatalf("unexpected edge HTTP response: status=%d body=%s", hresp.StatusCode, hb)
			}

			// Test WebSocket forwarding.
			wsConn, _, err := websocket.Dial(agCtx, "ws://"+edgeAddr+"/ws", &websocket.DialOptions{
				Host: "app.test.local",
			})
			if err != nil {
				t.Fatalf("edge WS dial failed: %v", err)
			}
			if err := wsConn.Write(agCtx, websocket.MessageText, []byte("ping-ws")); err != nil {
				t.Fatal(err)
			}
			_, msg, err := wsConn.Read(agCtx)
			_ = wsConn.Close(websocket.StatusNormalClosure, "")
			if err != nil || string(msg) != "echo:ping-ws" {
				t.Fatalf("unexpected WS echo: msg=%q err=%v", msg, err)
			}

			// Test live config hot-push: add protected TCP/SSH route while connected.
			tcpHost := fmt.Sprintf("ssh-%d.test.local", i)
			apiPost("/api/v1/rules", fmt.Sprintf(
				`{"tunnel_id":%q,"hostname":%q,"protocol":"ssh","service_url":"ssh://%s","enabled":true,"access":{"mode":"api_key","api_key":"topsecret"}}`,
				tunnelID, tcpHost, tcpLn.Addr().String(),
			))
			time.Sleep(150 * time.Millisecond)

			// Verify unauthorized TCP access is rejected with 401.
			unauthReq, _ := http.NewRequest("GET", "http://"+edgeAddr+protocol.TCPEndpointPath+"?hostname="+tcpHost, nil)
			uresp, err := http.DefaultClient.Do(unauthReq)
			if err != nil {
				t.Fatal(err)
			}
			_ = uresp.Body.Close()
			if uresp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("expected 401 for missing API key, got %d", uresp.StatusCode)
			}

			// Verify authorized TCP/SSH tunnel via RunAccessTCP.
			localTCPPort := freePort(t, "tcp")
			localTCPAddr := fmt.Sprintf("127.0.0.1:%d", localTCPPort)
			go func() {
				_ = agent.RunAccessTCP(agCtx, agent.AccessTCPConfig{
					EdgeURL:  "http://" + edgeAddr,
					Hostname: tcpHost,
					Listen:   localTCPAddr,
					APIKey:   "topsecret",
				})
			}()
			waitTCP(t, localTCPAddr)

			conn, err := net.DialTimeout("tcp", localTCPAddr, 3*time.Second)
			if err != nil {
				t.Fatalf("dial local tcp proxy: %v", err)
			}
			defer conn.Close()
			payload := []byte("SSH-2.0-QingzhouTest\n")
			if _, err := conn.Write(payload); err != nil {
				t.Fatal(err)
			}
			_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
			buf := make([]byte, len(payload))
			if _, err := io.ReadFull(conn, buf); err != nil {
				t.Fatalf("read echoed tcp payload: %v", err)
			}
			if string(buf) != string(payload) {
				t.Fatalf("tcp echo mismatch: got %q want %q", buf, payload)
			}

			agCancel()
			time.Sleep(150 * time.Millisecond)
		})
	}
}
