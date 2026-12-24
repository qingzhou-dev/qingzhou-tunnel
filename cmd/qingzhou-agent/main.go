package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/qingzhou/qingzhou-tunnel/internal/agent"
	"github.com/qingzhou/qingzhou-tunnel/internal/buildinfo"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	switch os.Args[1] {
	case "run":
		fs := flag.NewFlagSet("run", flag.ExitOnError)
		serverAddr := fs.String("server", os.Getenv("QZ_SERVER"), "Tunnel server address host:port (e.g. tunnel.example.com:7844)")
		token := fs.String("token", os.Getenv("QZ_TOKEN"), "Tunnel token generated from the dashboard")
		mode := fs.String("transport", "auto", "Transport mode: auto (QUIC with TLS-yamux fallback) | quic | tls-yamux")
		insecure := fs.Bool("insecure", false, "Skip TLS verification (dev only; prefer --server-fingerprint)")
		fingerprint := fs.String("server-fingerprint", os.Getenv("QZ_SERVER_FINGERPRINT"), "Pinned SHA-256 certificate fingerprint")
		allowCIDR := fs.String("allow-cidr", "", "Comma-separated allowlist CIDRs for local target dialing")
		denyCIDR := fs.String("deny-cidr", "", "Comma-separated extra denylist CIDRs")
		_ = fs.Parse(os.Args[2:])

		ag, err := agent.New(agent.Config{
			ServerAddr:        *serverAddr,
			Token:             *token,
			TransportMode:     protocol.TransportMode(*mode),
			Insecure:          *insecure,
			ServerFingerprint: *fingerprint,
			Version:           buildinfo.Normalize(buildinfo.Version),
			AllowCIDRs:        splitCSV(*allowCIDR),
			DenyCIDRs:         splitCSV(*denyCIDR),
			Logger:            logger,
		})
		if err != nil {
			logger.Error("invalid agent configuration", "err", err)
			os.Exit(1)
		}
		if err := ag.Run(ctx); err != nil {
			logger.Error("agent stopped with error", "err", err)
			os.Exit(1)
		}

	case "access":
		if len(os.Args) < 3 || os.Args[2] != "tcp" {
			fmt.Fprintln(os.Stderr, "Usage: qingzhou-agent access tcp --edge <url> --hostname <host> [--listen 127.0.0.1:2222 | --stdio]")
			os.Exit(1)
		}
		fs := flag.NewFlagSet("access tcp", flag.ExitOnError)
		edge := fs.String("edge", os.Getenv("QZ_EDGE"), "Public edge URL (e.g. https://edge.example.com)")
		hostname := fs.String("hostname", "", "TCP/SSH hostname configured in Qingzhou Tunnel")
		listen := fs.String("listen", "127.0.0.1:2222", "Local listen address host:port")
		stdio := fs.Bool("stdio", false, "Bridge stdin/stdout instead of listening (for ssh ProxyCommand)")
		apiKey := fs.String("api-key", os.Getenv("QZ_API_KEY"), "Optional API key if the route uses API Key access policy")
		basicUser := fs.String("basic-user", "", "Optional Basic Auth username")
		basicPass := fs.String("basic-pass", "", "Optional Basic Auth password")
		insecure := fs.Bool("insecure", false, "Skip TLS verification on edge HTTPS/WSS endpoint")
		_ = fs.Parse(os.Args[3:])

		err := agent.RunAccessTCP(ctx, agent.AccessTCPConfig{
			EdgeURL:   *edge,
			Hostname:  *hostname,
			Listen:    *listen,
			Stdio:     *stdio,
			APIKey:    *apiKey,
			BasicUser: *basicUser,
			BasicPass: *basicPass,
			Insecure:  *insecure,
			Logger:    logger,
		})
		if err != nil {
			logger.Error("access tcp failed", "err", err)
			os.Exit(1)
		}

	case "upgrade":
		fs := flag.NewFlagSet("upgrade", flag.ExitOnError)
		edge := fs.String("edge", os.Getenv("QZ_EDGE"), "Public edge URL (e.g. https://tunnel.example.com)")
		force := fs.Bool("force", false, "Reinstall even if already on the latest version")
		insecure := fs.Bool("insecure", false, "Skip TLS verification on edge HTTPS endpoint")
		_ = fs.Parse(os.Args[2:])

		if err := agent.RunUpgrade(ctx, agent.UpgradeConfig{
			EdgeURL:  *edge,
			Force:    *force,
			Insecure: *insecure,
		}); err != nil {
			logger.Error("agent upgrade failed", "err", err)
			os.Exit(1)
		}

	case "install":
		fs := flag.NewFlagSet("install", flag.ExitOnError)
		name := fs.String("name", agent.DefaultServiceName, "Service name (default: qingzhou-agent)")
		serverAddr := fs.String("server", os.Getenv("QZ_SERVER"), "Tunnel server address host:port (e.g. tunnel.example.com:7844)")
		token := fs.String("token", os.Getenv("QZ_TOKEN"), "Tunnel token generated from the dashboard")
		mode := fs.String("transport", "auto", "Transport mode: auto (QUIC with TLS-yamux fallback) | quic | tls-yamux")
		insecure := fs.Bool("insecure", false, "Skip TLS verification (dev only; prefer --server-fingerprint)")
		fingerprint := fs.String("server-fingerprint", os.Getenv("QZ_SERVER_FINGERPRINT"), "Pinned SHA-256 certificate fingerprint")
		allowCIDR := fs.String("allow-cidr", "", "Comma-separated allowlist CIDRs for local target dialing")
		denyCIDR := fs.String("deny-cidr", "", "Comma-separated extra denylist CIDRs")
		_ = fs.Parse(os.Args[2:])

		if err := agent.InstallService(agent.ServiceConfig{
			Name:              *name,
			ServerAddr:        *serverAddr,
			Token:             *token,
			TransportMode:     protocol.TransportMode(*mode),
			Insecure:          *insecure,
			ServerFingerprint: *fingerprint,
			AllowCIDRs:        splitCSV(*allowCIDR),
			DenyCIDRs:         splitCSV(*denyCIDR),
		}); err != nil {
			logger.Error("install service failed", "err", err)
			os.Exit(1)
		}

	case "uninstall":
		fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
		name := fs.String("name", agent.DefaultServiceName, "Service name (default: qingzhou-agent)")
		removeBin := fs.Bool("remove-binary", false, "Also remove the installed agent binary")
		_ = fs.Parse(os.Args[2:])

		if err := agent.UninstallService(*name, *removeBin); err != nil {
			logger.Error("uninstall service failed", "err", err)
			os.Exit(1)
		}

	case "status":
		fs := flag.NewFlagSet("status", flag.ExitOnError)
		name := fs.String("name", agent.DefaultServiceName, "Service name (default: qingzhou-agent)")
		_ = fs.Parse(os.Args[2:])

		if err := agent.ServiceStatus(*name); err != nil {
			logger.Error("query service status failed", "err", err)
			os.Exit(1)
		}

	case "version", "-v", "--version":
		fmt.Printf("%s\n", buildinfo.FormatBanner("qingzhou-agent"))

	default:
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, `Qingzhou Tunnel Agent (轻舟隧道客户端)

Usage:
  qingzhou-agent install --server <host:port> --token <token> [--name <svc>] [--transport auto|quic|tls-yamux] [--server-fingerprint <sha256>]
  qingzhou-agent status [--name <svc>]
  qingzhou-agent uninstall [--name <svc>] [--remove-binary]
  qingzhou-agent run --server <host:port> --token <token> [--transport auto|quic|tls-yamux] [--server-fingerprint <sha256>]
  qingzhou-agent access tcp --edge <url> --hostname <host> [--listen 127.0.0.1:2222 | --stdio]
  qingzhou-agent upgrade --edge <url> [--force] [--insecure]
  qingzhou-agent version`)
}

func splitCSV(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.Split(s, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if t := strings.TrimSpace(p); t != "" {
			out = append(out, t)
		}
	}
	return out
}
