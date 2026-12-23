package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/server/access"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/acme"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/api"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/hub"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/inspector"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/proxy"
	"github.com/qingzhou/qingzhou-tunnel/internal/server/webembed"
	"github.com/qingzhou/qingzhou-tunnel/internal/store"
	"github.com/qingzhou/qingzhou-tunnel/internal/transport"
)

type Config struct {
	HTTPAddr         string
	HTTPSAddr        string
	AdminAddr        string
	TunnelAddr       string
	DataDir          string
	DBPath           string
	PanelHost        string
	BaseDomain       string
	PublicEdgeURL    string
	PublicTunnelAddr string
	TLSMode          string // http | self-signed | auto | manual
	TLSCertPath      string
	TLSKeyPath       string
	ACMEEmail        string
	InitialAdmin     string
	InitialPassword  string
	Logger           *slog.Logger
}

type Server struct {
	cfg       Config
	logger    *slog.Logger
	st        *store.Store
	hub       *hub.Hub
	proxy     *proxy.Proxy
	inspector *inspector.Inspector
	api       *api.Server
	acmeMgr   *acme.Manager
	edgeTLS   *tls.Config
	tunnelTLS *tls.Config

	certMu      sync.RWMutex
	tunnelCert  tls.Certificate
	fingerprint string
	certManaged bool
	certPath    string
	keyPath     string
}

func New(cfg Config) (*Server, error) {
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	if cfg.DataDir == "" {
		cfg.DataDir = "./data"
	}
	if cfg.DBPath == "" {
		cfg.DBPath = filepath.Join(cfg.DataDir, "qingzhou.db")
	}
	if cfg.TLSMode == "" {
		cfg.TLSMode = "http"
	}

	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return nil, err
	}
	if key, err := store.LoadOrGenerateSecretKey(filepath.Join(cfg.DataDir, "secret.key")); err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("prepare secret key: %w", err)
	} else {
		st.SetSecretKey(key)
	}
	if strings.TrimSpace(cfg.InitialPassword) != "" {
		user := strings.TrimSpace(cfg.InitialAdmin)
		if user == "" {
			user = "admin"
		}
		if err := st.EnsureAdmin(context.Background(), user, cfg.InitialPassword); err != nil {
			_ = st.Close()
			return nil, fmt.Errorf("ensure admin user: %w", err)
		}
	} else if hasUser, err := st.HasAnyUser(context.Background()); err == nil && !hasUser {
		cfg.Logger.Info("first-run mode enabled: open the dashboard to complete initialization wizard")
	}

	// Persistent TLS certificate for the 7844 dual-stack tunnel port.
	tunnelCertPath := cfg.TLSCertPath
	tunnelKeyPath := cfg.TLSKeyPath
	certManaged := false
	if tunnelCertPath == "" || tunnelKeyPath == "" {
		tunnelCertPath = filepath.Join(cfg.DataDir, "certs", "tunnel.crt")
		tunnelKeyPath = filepath.Join(cfg.DataDir, "certs", "tunnel.key")
		certManaged = true
	}
	tunnelCert, fingerprint, err := transport.LoadOrGenerateSelfSigned(tunnelCertPath, tunnelKeyPath, cfg.PanelHost, cfg.BaseDomain)
	if err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("prepare tunnel tls cert: %w", err)
	}

	ins := inspector.New(st, 500)
	h := hub.New(st, ins, cfg.Logger)
	acc := access.New()
	px := proxy.New(st, h, acc, ins)
	if err := px.Reload(context.Background()); err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("load initial routes: %w", err)
	}

	defaults := store.Settings{
		BaseDomain:       cfg.BaseDomain,
		PanelHost:        cfg.PanelHost,
		PublicEdgeURL:    cfg.PublicEdgeURL,
		PublicTunnelAddr: cfg.PublicTunnelAddr,
		ACMEEmail:        cfg.ACMEEmail,
		TLSMode:          cfg.TLSMode,
	}
	apiSrv := api.New(st, h, px, ins, defaults, fingerprint)

	s := &Server{
		cfg:         cfg,
		logger:      cfg.Logger,
		st:          st,
		hub:         h,
		proxy:       px,
		inspector:   ins,
		api:         apiSrv,
		tunnelCert:  tunnelCert,
		fingerprint: fingerprint,
		certManaged: certManaged,
		certPath:    tunnelCertPath,
		keyPath:     tunnelKeyPath,
	}
	s.tunnelTLS = &tls.Config{
		MinVersion: tls.VersionTLS13,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			s.certMu.RLock()
			defer s.certMu.RUnlock()
			c := s.tunnelCert
			return &c, nil
		},
	}
	s.edgeTLS = s.tunnelTLS
	apiSrv.SetCertController(s.GetFingerprint, s.certManaged, s.RotateTunnelCert)

	if cfg.TLSMode == "auto" {
		s.acmeMgr = acme.New(cfg.DataDir, cfg.ACMEEmail, func(ctx context.Context, host string) (bool, error) {
			if cfg.PanelHost != "" && strings.EqualFold(host, cfg.PanelHost) {
				return true, nil
			}
			if px.MatchHost(host) {
				return true, nil
			}
			return st.HasEnabledHostname(ctx, host)
		})
	} else if cfg.TLSMode == "manual" && cfg.TLSCertPath != "" && cfg.TLSKeyPath != "" {
		cert, err := tls.LoadX509KeyPair(cfg.TLSCertPath, cfg.TLSKeyPath)
		if err != nil {
			_ = st.Close()
			return nil, fmt.Errorf("load edge tls cert: %w", err)
		}
		s.edgeTLS = &tls.Config{
			MinVersion:   tls.VersionTLS13,
			Certificates: []tls.Certificate{cert},
		}
	}

	cfg.Logger.Info("tunnel tls ready", "fingerprint_sha256", fingerprint)
	return s, nil
}

// GetFingerprint returns the active SHA-256 fingerprint of the tunnel TLS certificate.
func (s *Server) GetFingerprint() string {
	s.certMu.RLock()
	defer s.certMu.RUnlock()
	return s.fingerprint
}

// RotateTunnelCert generates a fresh auto-managed self-signed tunnel certificate,
// persists it to disk, and hot-swaps it for new QUIC/TLS-yamux handshakes.
func (s *Server) RotateTunnelCert() (string, error) {
	if !s.certManaged {
		return "", errors.New("externally configured TLS certificate cannot be rotated from dashboard")
	}
	cert, fp, err := transport.RegenerateSelfSigned(s.certPath, s.keyPath, s.cfg.PanelHost, s.cfg.BaseDomain)
	if err != nil {
		return "", err
	}
	s.certMu.Lock()
	s.tunnelCert = cert
	s.fingerprint = fp
	s.certMu.Unlock()
	s.logger.Info("tunnel tls certificate rotated", "fingerprint_sha256", fp)
	return fp, nil
}

func (s *Server) Run(ctx context.Context) error {
	defer func() { _ = s.st.Close() }()

	// Build Admin Dashboard + API mux.
	adminMux := http.NewServeMux()
	s.api.Register(adminMux)
	adminMux.Handle("/", webembed.Handler())

	// Build Edge mux: routes panelHost (when configured) to adminMux, everything else to proxy.
	edgeHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.PanelHost != "" && strings.EqualFold(stripPort(r.Host), s.cfg.PanelHost) {
			adminMux.ServeHTTP(w, r)
			return
		}
		s.proxy.ServeHTTP(w, r)
	})

	var httpServers []*http.Server
	var tunnelListeners []transport.Listener
	errCh := make(chan error, 6)
	var wg sync.WaitGroup

	// Background metrics flusher.
	wg.Add(1)
	go func() {
		defer wg.Done()
		s.inspector.StartFlusher(ctx, 10*time.Second)
	}()

	// Dual-stack Tunnel listeners: QUIC (UDP) + TLS+yamux (TCP) on the same port.
	quicLn, err := transport.ListenQUIC(s.cfg.TunnelAddr, s.tunnelTLS)
	if err != nil {
		return err
	}
	yamuxLn, err := transport.ListenTLSYamux(s.cfg.TunnelAddr, s.tunnelTLS)
	if err != nil {
		_ = quicLn.Close()
		return err
	}
	tunnelListeners = append(tunnelListeners, quicLn, yamuxLn)
	s.logger.Info("tunnel dual-stack listening", "addr", s.cfg.TunnelAddr, "protocols", "quic/udp + tls-yamux/tcp")

	for _, ln := range tunnelListeners {
		wg.Add(1)
		go func(l transport.Listener) {
			defer wg.Done()
			for {
				sess, err := l.Accept(ctx)
				if err != nil {
					if ctx.Err() != nil {
						return
					}
					s.logger.Warn("accept tunnel session failed", "mode", l.Mode(), "err", err)
					continue
				}
				go s.hub.HandleSession(ctx, sess)
			}
		}(ln)
	}

	// Admin standalone listener (e.g. :8080 or 127.0.0.1:8080).
	if s.cfg.AdminAddr != "" {
		srv := &http.Server{
			Addr:              s.cfg.AdminAddr,
			Handler:           adminMux,
			ReadHeaderTimeout: 10 * time.Second,
		}
		httpServers = append(httpServers, srv)
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.logger.Info("admin dashboard listening", "addr", s.cfg.AdminAddr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("admin server: %w", err)
			}
		}()
	}

	// Edge HTTP listener.
	if s.cfg.HTTPAddr != "" {
		h := http.Handler(edgeHandler)
		if s.acmeMgr != nil {
			h = s.acmeMgr.HTTPChallengeHandler(edgeHandler)
		}
		srv := &http.Server{
			Addr:              s.cfg.HTTPAddr,
			Handler:           h,
			ReadHeaderTimeout: 15 * time.Second,
		}
		httpServers = append(httpServers, srv)
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.logger.Info("edge http listening", "addr", s.cfg.HTTPAddr)
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("edge http server: %w", err)
			}
		}()
	}

	// Edge HTTPS listener (auto ACME / manual / self-signed).
	if s.cfg.HTTPSAddr != "" && s.cfg.TLSMode != "http" {
		tlsCfg := s.edgeTLS
		if s.acmeMgr != nil {
			tlsCfg = s.acmeMgr.TLSConfig()
		}
		srv := &http.Server{
			Addr:              s.cfg.HTTPSAddr,
			Handler:           edgeHandler,
			TLSConfig:         tlsCfg,
			ReadHeaderTimeout: 15 * time.Second,
		}
		httpServers = append(httpServers, srv)
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.logger.Info("edge https listening", "addr", s.cfg.HTTPSAddr, "tls_mode", s.cfg.TLSMode)
			if err := srv.ListenAndServeTLS("", ""); err != nil && !errors.Is(err, http.ErrServerClosed) {
				errCh <- fmt.Errorf("edge https server: %w", err)
			}
		}()
	}

	select {
	case <-ctx.Done():
		s.logger.Info("shutting down qingzhou-server")
	case err := <-errCh:
		s.logger.Error("fatal server error", "err", err)
		return err
	}

	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, srv := range httpServers {
		_ = srv.Shutdown(shutCtx)
	}
	for _, ln := range tunnelListeners {
		_ = ln.Close()
	}
	s.proxy.Close()
	wg.Wait()
	return nil
}

func stripPort(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}
