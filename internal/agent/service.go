package agent

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
)

const DefaultServiceName = "qingzhou-agent"

// ServiceConfig describes the configuration persisted when registering
// qingzhou-agent as an auto-starting OS service.
type ServiceConfig struct {
	Name              string
	ServerAddr        string
	Token             string
	TransportMode     protocol.TransportMode
	Insecure          bool
	ServerFingerprint string
	AllowCIDRs        []string
	DenyCIDRs         []string
}

var serviceNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

func normalizeServiceName(name string) (string, error) {
	n := strings.TrimSpace(name)
	if n == "" {
		n = DefaultServiceName
	}
	if !serviceNameRe.MatchString(n) {
		return "", fmt.Errorf("invalid service name %q (allowed: letters, digits, ., _, -)", name)
	}
	return n, nil
}

func (c ServiceConfig) validate() (ServiceConfig, error) {
	var err error
	c.Name, err = normalizeServiceName(c.Name)
	if err != nil {
		return c, err
	}
	c.ServerAddr = strings.TrimSpace(c.ServerAddr)
	c.Token = strings.TrimSpace(c.Token)
	if c.ServerAddr == "" {
		return c, fmt.Errorf("--server is required (e.g. tunnel.example.com:7844)")
	}
	if c.Token == "" {
		return c, fmt.Errorf("--token is required")
	}
	if c.TransportMode == "" {
		c.TransportMode = protocol.TransportAuto
	}
	switch c.TransportMode {
	case protocol.TransportAuto, protocol.TransportQUIC, protocol.TransportTLSYamux:
	default:
		return c, fmt.Errorf("invalid --transport %q (expected auto, quic, or tls-yamux)", c.TransportMode)
	}
	return c, nil
}

func (c ServiceConfig) runArgs() []string {
	args := []string{
		"run",
		"--server", c.ServerAddr,
		"--token", c.Token,
	}
	if c.TransportMode != "" && c.TransportMode != protocol.TransportAuto {
		args = append(args, "--transport", string(c.TransportMode))
	}
	if fp := strings.TrimSpace(c.ServerFingerprint); fp != "" {
		args = append(args, "--server-fingerprint", fp)
	}
	if c.Insecure {
		args = append(args, "--insecure")
	}
	if len(c.AllowCIDRs) > 0 {
		args = append(args, "--allow-cidr", strings.Join(c.AllowCIDRs, ","))
	}
	if len(c.DenyCIDRs) > 0 {
		args = append(args, "--deny-cidr", strings.Join(c.DenyCIDRs, ","))
	}
	return args
}

// copyExecutable copies the currently running binary to dstPath atomically
// unless src and dst already resolve to the same file.
func copyExecutable(dstPath string) (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("locate current executable: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	dstClean := filepath.Clean(dstPath)
	if sameFile(exePath, dstClean) {
		return dstClean, nil
	}

	if err := os.MkdirAll(filepath.Dir(dstClean), 0o755); err != nil {
		return "", fmt.Errorf("create target directory %s: %w", filepath.Dir(dstClean), err)
	}

	src, err := os.Open(exePath)
	if err != nil {
		return "", fmt.Errorf("open executable %s: %w", exePath, err)
	}
	defer src.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dstClean), ".qingzhou-agent-*")
	if err != nil {
		return "", fmt.Errorf("create temp file in %s: %w", filepath.Dir(dstClean), err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("copy executable: %w", err)
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("chmod executable: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("flush executable: %w", err)
	}
	if err := os.Rename(tmpPath, dstClean); err != nil {
		return "", fmt.Errorf("install executable to %s: %w", dstClean, err)
	}
	cleanup = false
	return dstClean, nil
}

func sameFile(a, b string) bool {
	if filepath.Clean(a) == filepath.Clean(b) {
		return true
	}
	ia, errA := os.Stat(a)
	ib, errB := os.Stat(b)
	if errA != nil || errB != nil {
		return false
	}
	return os.SameFile(ia, ib)
}
