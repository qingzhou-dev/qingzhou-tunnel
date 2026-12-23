package server_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/agent"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/server"
)

func TestDirectPublicPortTCPAndAdminDownloadURL(t *testing.T) {
	// Local echo TCP service simulating RDP (3389).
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

	httpPort := freePort(t, "tcp")
	adminPort := freePort(t, "tcp")
	tunnelPort := freePort(t, "tcp")
	publicRDPPort := freePort(t, "tcp")

	adminAddr := fmt.Sprintf("127.0.0.1:%d", adminPort)
	tunnelAddr := fmt.Sprintf("127.0.0.1:%d", tunnelPort)

	srv, err := server.New(server.Config{
		HTTPAddr:         fmt.Sprintf("127.0.0.1:%d", httpPort),
		AdminAddr:        adminAddr,
		TunnelAddr:       tunnelAddr,
		DataDir:          t.TempDir(),
		PublicEdgeURL:    "http://should-not-be-used-for-download.example.com:9999",
		PublicTunnelAddr: tunnelAddr,
		TLSMode:          "http",
		InitialAdmin:     "admin",
		InitialPassword:  "secret123",
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Run(ctx) }()
	waitTCP(t, adminAddr)
	waitTCP(t, tunnelAddr)

	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}

	post := func(path, body string) map[string]any {
		t.Helper()
		req, _ := http.NewRequest("POST", "http://"+adminAddr+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Request-Timestamp", fmt.Sprintf("%d", time.Now().UnixMilli()))
		req.Header.Set("X-Request-Nonce", fmt.Sprintf("dt-%d", time.Now().UnixNano()))
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			t.Fatalf("POST %s status=%d body=%s", path, resp.StatusCode, b)
		}
		var out map[string]any
		_ = json.Unmarshal(b, &out)
		return out
	}

	login := post("/api/v1/auth/login", `{"username":"admin","password":"secret123"}`)
	csrf := login["csrf_token"].(string)

	postCSRF := func(path, body string) map[string]any {
		t.Helper()
		req, _ := http.NewRequest("POST", "http://"+adminAddr+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-CSRF-Token", csrf)
		req.Header.Set("X-Request-Timestamp", fmt.Sprintf("%d", time.Now().UnixMilli()))
		req.Header.Set("X-Request-Nonce", fmt.Sprintf("dt-%d", time.Now().UnixNano()))
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 300 {
			t.Fatalf("POST %s status=%d body=%s", path, resp.StatusCode, b)
		}
		var out map[string]any
		_ = json.Unmarshal(b, &out)
		return out
	}

	// Verify agent download URL matches admin port, NOT PublicEdgeURL.
	dlResp, err := client.Get("http://" + adminAddr + "/api/v1/system/agent-downloads")
	if err != nil {
		t.Fatal(err)
	}
	dlBytes, _ := io.ReadAll(dlResp.Body)
	_ = dlResp.Body.Close()
	wantAdmin := "http://" + adminAddr
	if !strings.Contains(string(dlBytes), wantAdmin) {
		t.Fatalf("expected agent-downloads to use admin origin %q, got %s", wantAdmin, dlBytes)
	}

	// Fetch fingerprint & create tunnel + direct TCP route.
	sr, _ := client.Get("http://" + adminAddr + "/api/v1/settings")
	sb, _ := io.ReadAll(sr.Body)
	_ = sr.Body.Close()
	var sResp struct {
		FP string `json:"server_fingerprint"`
	}
	_ = json.Unmarshal(sb, &sResp)

	created := postCSRF("/api/v1/tunnels", `{"name":"rdp-box"}`)
	tunnelID := created["tunnel"].(map[string]any)["id"].(string)
	token := created["token"].(string)
	cmds := created["commands"].(map[string]any)
	if !strings.Contains(cmds["download_linux_amd64"].(string), wantAdmin+"/_qingzhou/agent/linux-amd64") {
		t.Fatalf("expected download command to use admin origin %q, got %s", wantAdmin, cmds["download_linux_amd64"])
	}

	postCSRF("/api/v1/rules", fmt.Sprintf(
		`{"tunnel_id":%q,"hostname":"rdp.local","protocol":"tcp","public_port":%d,"service_url":"tcp://%s","enabled":true}`,
		tunnelID, publicRDPPort, tcpLn.Addr().String(),
	))

	// Connect agent.
	agCtx, agCancel := context.WithCancel(ctx)
	defer agCancel()
	ag, err := agent.New(agent.Config{
		ServerAddr:        tunnelAddr,
		Token:             token,
		TransportMode:     protocol.TransportQUIC,
		ServerFingerprint: sResp.FP,
		Version:           "0.1.0",
	})
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = ag.Run(agCtx) }()

	// Wait for tunnel online & public TCP port bound.
	directAddr := fmt.Sprintf("127.0.0.1:%d", publicRDPPort)
	waitTCP(t, directAddr)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		r, err := client.Get("http://" + adminAddr + "/api/v1/tunnels/" + tunnelID)
		if err == nil {
			b, _ := io.ReadAll(r.Body)
			_ = r.Body.Close()
			if strings.Contains(string(b), `"status":"online"`) {
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}

	// Connect directly to public_port with NO client-side access tcp proxy!
	conn, err := net.DialTimeout("tcp", directAddr, 3*time.Second)
	if err != nil {
		t.Fatalf("dial direct public port %s: %v", directAddr, err)
	}
	defer conn.Close()
	msg := []byte("RDP-DIRECT-PING-3389")
	if _, err := conn.Write(msg); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, len(msg))
	if _, err := io.ReadFull(conn, buf); err != nil {
		t.Fatalf("read direct echo: %v", err)
	}
	if string(buf) != string(msg) {
		t.Fatalf("direct echo mismatch: got %q want %q", buf, msg)
	}
}
