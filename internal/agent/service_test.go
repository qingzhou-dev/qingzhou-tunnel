package agent

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
)

func TestServiceConfigValidateAndRunArgs(t *testing.T) {
	if _, err := (ServiceConfig{Token: "qz_1"}).validate(); err == nil {
		t.Fatal("expected error for missing server")
	}
	if _, err := (ServiceConfig{ServerAddr: "127.0.0.1:7844"}).validate(); err == nil {
		t.Fatal("expected error for missing token")
	}
	if _, err := (ServiceConfig{ServerAddr: "127.0.0.1:7844", Token: "qz_1", Name: "bad name!"}).validate(); err == nil {
		t.Fatal("expected error for invalid service name")
	}
	if _, err := (ServiceConfig{ServerAddr: "127.0.0.1:7844", Token: "qz_1", TransportMode: "udp"}).validate(); err == nil {
		t.Fatal("expected error for invalid transport")
	}

	cfg, err := (ServiceConfig{
		ServerAddr:        "tunnel.example.com:7844",
		Token:             "qz_abc",
		TransportMode:     protocol.TransportTLSYamux,
		ServerFingerprint: "deadbeef",
		AllowCIDRs:        []string{"127.0.0.1/32"},
	}).validate()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Name != DefaultServiceName {
		t.Fatalf("expected default service name %q, got %q", DefaultServiceName, cfg.Name)
	}
	want := []string{
		"run",
		"--server", "tunnel.example.com:7844",
		"--token", "qz_abc",
		"--transport", "tls-yamux",
		"--server-fingerprint", "deadbeef",
		"--allow-cidr", "127.0.0.1/32",
	}
	if got := cfg.runArgs(); !slices.Equal(got, want) {
		t.Fatalf("runArgs mismatch:\n got: %v\nwant: %v", got, want)
	}
}

func TestCopyExecutable(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "sub", "qingzhou-agent")
	got, err := copyExecutable(dst)
	if err != nil {
		t.Fatalf("copyExecutable failed: %v", err)
	}
	if got != dst {
		t.Fatalf("expected %q, got %q", dst, got)
	}
	info, err := os.Stat(dst)
	if err != nil {
		t.Fatalf("stat copied binary failed: %v", err)
	}
	if info.Size() == 0 {
		t.Fatal("copied binary is empty")
	}
	// Copying again onto the same path should succeed as a no-op / overwrite cleanly.
	if _, err := copyExecutable(dst); err != nil {
		t.Fatalf("second copyExecutable failed: %v", err)
	}
}
