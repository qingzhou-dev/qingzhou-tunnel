package server_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/agent"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
	"github.com/qingzhou/qingzhou-tunnel/internal/server"
	"github.com/qingzhou/qingzhou-tunnel/internal/transport"
)

func TestTunnelCertHotRotation(t *testing.T) {
	tunnelPort := freePort(t, "tcp")
	tunnelAddr := fmt.Sprintf("127.0.0.1:%d", tunnelPort)

	srv, err := server.New(server.Config{
		HTTPAddr:        fmt.Sprintf("127.0.0.1:%d", freePort(t, "tcp")),
		AdminAddr:       fmt.Sprintf("127.0.0.1:%d", freePort(t, "tcp")),
		TunnelAddr:      tunnelAddr,
		DataDir:         t.TempDir(),
		TLSMode:         "http",
		InitialAdmin:    "admin",
		InitialPassword: "secret-password",
	})
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Run(ctx) }()
	waitTCP(t, tunnelAddr)

	oldFP := srv.GetFingerprint()
	if oldFP == "" {
		t.Fatal("expected non-empty initial fingerprint")
	}

	// Connect with old fingerprint -> succeeds.
	dialWithFP := func(fp string) error {
		dCtx, dCancel := context.WithTimeout(ctx, 2*time.Second)
		defer dCancel()
		sess, err := transport.DialTLSYamux(dCtx, tunnelAddr, transport.ClientTLSConfig("127.0.0.1", false, fp))
		if err != nil {
			return err
		}
		_ = sess.Close()
		return nil
	}

	if err := dialWithFP(oldFP); err != nil {
		t.Fatalf("expected dial with initial fingerprint to succeed: %v", err)
	}

	// Rotate certificate live without restarting server.
	newFP, err := srv.RotateTunnelCert()
	if err != nil {
		t.Fatalf("RotateTunnelCert: %v", err)
	}
	if newFP == "" || newFP == oldFP {
		t.Fatalf("expected distinct new fingerprint, old=%s new=%s", oldFP, newFP)
	}

	// Old fingerprint must now be rejected.
	if err := dialWithFP(oldFP); err == nil {
		t.Fatal("expected dial with stale fingerprint to fail after rotation")
	}

	// New fingerprint must immediately succeed on both TLS+yamux and QUIC.
	if err := dialWithFP(newFP); err != nil {
		t.Fatalf("expected dial with new fingerprint to succeed: %v", err)
	}
	qCtx, qCancel := context.WithTimeout(ctx, 2*time.Second)
	defer qCancel()
	qSess, err := transport.DialQUIC(qCtx, tunnelAddr, transport.ClientTLSConfig("127.0.0.1", false, newFP))
	if err != nil {
		t.Fatalf("expected QUIC dial with new fingerprint to succeed: %v", err)
	}
	_ = qSess.Close()

	// Verify unused import guard not needed.
	_ = protocol.TransportAuto
	_ = agent.Config{}
}
