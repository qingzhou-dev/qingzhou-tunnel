package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/qingzhou/qingzhou-tunnel/internal/buildinfo"
	"github.com/qingzhou/qingzhou-tunnel/internal/server"
)

func main() {
	var cfg server.Config
	flag.StringVar(&cfg.HTTPAddr, "http-addr", envOrAllowEmpty("QZ_HTTP_ADDR", ":8000"), "Edge HTTP listen address (empty to disable)")
	flag.StringVar(&cfg.HTTPSAddr, "https-addr", envOrAllowEmpty("QZ_HTTPS_ADDR", ""), "Edge HTTPS listen address (e.g. :443)")
	flag.StringVar(&cfg.AdminAddr, "admin-addr", envOrAllowEmpty("QZ_ADMIN_ADDR", ":8080"), "Admin dashboard & API listen address")
	flag.StringVar(&cfg.TunnelAddr, "tunnel-addr", envOr("QZ_TUNNEL_ADDR", ":7844"), "Dual-stack tunnel listen address (QUIC/UDP + TLS-yamux/TCP)")
	flag.StringVar(&cfg.DataDir, "data-dir", envOr("QZ_DATA_DIR", "./data"), "Directory for SQLite DB, certs, and ACME storage")
	flag.StringVar(&cfg.DBPath, "db", envOr("QZ_DB_PATH", ""), "SQLite database path (defaults to <data-dir>/qingzhou.db)")
	flag.StringVar(&cfg.PanelHost, "panel-host", envOr("QZ_PANEL_HOST", ""), "Optional hostname routed to admin dashboard on edge port")
	flag.StringVar(&cfg.BaseDomain, "base-domain", envOr("QZ_BASE_DOMAIN", ""), "Base domain shown in dashboard hints")
	flag.StringVar(&cfg.PublicEdgeURL, "public-edge-url", envOr("QZ_PUBLIC_EDGE_URL", "http://127.0.0.1:8000"), "Public Edge HTTP(S) URL for TCP/SSH access commands")
	flag.StringVar(&cfg.PublicTunnelAddr, "public-tunnel-addr", envOr("QZ_PUBLIC_TUNNEL_ADDR", "127.0.0.1:7844"), "Public tunnel endpoint host:port shown in agent commands")
	flag.StringVar(&cfg.TLSMode, "tls-mode", envOr("QZ_TLS_MODE", "http"), "Edge TLS mode: http | self-signed | auto | manual")
	flag.StringVar(&cfg.TLSCertPath, "tls-cert", envOr("QZ_TLS_CERT", ""), "TLS certificate path (manual mode or tunnel cert)")
	flag.StringVar(&cfg.TLSKeyPath, "tls-key", envOr("QZ_TLS_KEY", ""), "TLS private key path (manual mode or tunnel cert)")
	flag.StringVar(&cfg.ACMEEmail, "acme-email", envOr("QZ_ACME_EMAIL", ""), "Email address for ACME / Let's Encrypt")
	flag.StringVar(&cfg.InitialAdmin, "admin-user", envOr("QZ_ADMIN_USER", ""), "Optional headless bootstrap admin username (leave empty for web setup wizard)")
	flag.StringVar(&cfg.InitialPassword, "admin-password", envOr("QZ_ADMIN_PASSWORD", ""), "Optional headless bootstrap admin password (leave empty for web setup wizard)")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	cfg.Logger = logger

	logger.Info("starting qingzhou-server", "version", buildinfo.Normalize(buildinfo.Version), "commit", buildinfo.Commit)
	srv, err := server.New(cfg)
	if err != nil {
		logger.Error("failed to initialize server", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := srv.Run(ctx); err != nil {
		logger.Error("server exited with error", "err", err)
		os.Exit(1)
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envOrAllowEmpty(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}
