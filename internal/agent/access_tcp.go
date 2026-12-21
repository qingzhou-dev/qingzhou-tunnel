package agent

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/transport"
)

type AccessTCPConfig struct {
	EdgeURL   string
	Hostname  string
	Listen    string
	Stdio     bool
	APIKey    string
	BasicUser string
	BasicPass string
	Insecure  bool
	Logger    *slog.Logger
}

// RunAccessTCP proxies a local TCP listener (or stdin/stdout for ssh ProxyCommand)
// through the server's WebSocket TCP/SSH tunnel endpoint.
func RunAccessTCP(ctx context.Context, cfg AccessTCPConfig) error {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	wsURL, headers, err := buildAccessWSURL(cfg)
	if err != nil {
		return err
	}

	httpClient := &http.Client{
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: cfg.Insecure,
			},
		},
	}

	dialTunnel := func(lifeCtx context.Context) (net.Conn, error) {
		dialCtx, cancel := context.WithTimeout(lifeCtx, 15*time.Second)
		defer cancel()
		c, resp, err := websocket.Dial(dialCtx, wsURL, &websocket.DialOptions{
			HTTPClient: httpClient,
			HTTPHeader: headers,
		})
		if err != nil {
			if resp != nil {
				return nil, fmt.Errorf("websocket dial failed (HTTP %d): %w", resp.StatusCode, err)
			}
			return nil, fmt.Errorf("websocket dial failed: %w", err)
		}
		return websocket.NetConn(lifeCtx, c, websocket.MessageBinary), nil
	}

	// Stdio mode integrates directly with OpenSSH ProxyCommand:
	// ssh -o ProxyCommand="qingzhou-agent access tcp --edge ... --hostname ... --stdio" user@host
	if cfg.Stdio {
		remote, err := dialTunnel(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = remote.Close() }()
		transport.Pipe(stdioConn{}, remote)
		return nil
	}

	if cfg.Listen == "" {
		cfg.Listen = "127.0.0.1:2222"
	}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen %s: %w", cfg.Listen, err)
	}
	defer func() { _ = ln.Close() }()
	cfg.Logger.Info("local TCP/SSH proxy listening", "listen", ln.Addr(), "hostname", cfg.Hostname, "edge", cfg.EdgeURL)

	go func() {
		<-ctx.Done()
		_ = ln.Close()
	}()

	for {
		client, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go func(c net.Conn) {
			defer func() { _ = c.Close() }()
			remote, err := dialTunnel(ctx)
			if err != nil {
				cfg.Logger.Warn("failed to open TCP tunnel", "hostname", cfg.Hostname, "err", err)
				return
			}
			transport.Pipe(c, remote)
		}(client)
	}
}

func buildAccessWSURL(cfg AccessTCPConfig) (string, http.Header, error) {
	if strings.TrimSpace(cfg.EdgeURL) == "" || strings.TrimSpace(cfg.Hostname) == "" {
		return "", nil, fmt.Errorf("--edge and --hostname are required")
	}
	u, err := url.Parse(strings.TrimRight(cfg.EdgeURL, "/"))
	if err != nil {
		return "", nil, fmt.Errorf("invalid --edge url: %w", err)
	}
	switch u.Scheme {
	case "https", "wss":
		u.Scheme = "wss"
	case "http", "ws":
		u.Scheme = "ws"
	default:
		u.Scheme = "wss"
	}
	u.Path = protocol.TCPEndpointPath
	q := u.Query()
	q.Set("hostname", cfg.Hostname)
	u.RawQuery = q.Encode()

	h := make(http.Header)
	h.Set("X-Qingzhou-Host", cfg.Hostname)
	if cfg.APIKey != "" {
		h.Set("X-API-Key", cfg.APIKey)
	} else if cfg.BasicUser != "" {
		cred := base64.StdEncoding.EncodeToString([]byte(cfg.BasicUser + ":" + cfg.BasicPass))
		h.Set("Authorization", "Basic "+cred)
	}
	return u.String(), h, nil
}

type stdioConn struct{}

func (stdioConn) Read(p []byte) (int, error)  { return os.Stdin.Read(p) }
func (stdioConn) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
func (stdioConn) Close() error                { _ = os.Stdin.Close(); return io.EOF }
func (stdioConn) CloseWrite() error           { return os.Stdout.Close() }
