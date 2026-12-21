package agentdl

import (
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
)

type Platform struct {
	ID       string `json:"id"`
	Label    string `json:"label"`
	GOOS     string `json:"goos"`
	GOARCH   string `json:"goarch"`
	Filename string `json:"filename"`
}

type PlatformStatus struct {
	Platform
	Available bool   `json:"available"`
	SizeBytes int64  `json:"size_bytes"`
	Path      string `json:"download_path"`
}

var supportedPlatforms = []Platform{
	{ID: "linux-amd64", Label: "Linux (x86_64 / amd64)", GOOS: "linux", GOARCH: "amd64", Filename: "qingzhou-agent-linux-amd64"},
	{ID: "linux-arm64", Label: "Linux (ARM64)", GOOS: "linux", GOARCH: "arm64", Filename: "qingzhou-agent-linux-arm64"},
	{ID: "darwin-arm64", Label: "macOS (Apple Silicon)", GOOS: "darwin", GOARCH: "arm64", Filename: "qingzhou-agent-darwin-arm64"},
	{ID: "darwin-amd64", Label: "macOS (Intel)", GOOS: "darwin", GOARCH: "amd64", Filename: "qingzhou-agent-darwin-amd64"},
	{ID: "windows-amd64.exe", Label: "Windows (x64)", GOOS: "windows", GOARCH: "amd64", Filename: "qingzhou-agent-windows-amd64.exe"},
}

func findPlatform(id string) (Platform, bool) {
	clean := strings.TrimPrefix(strings.TrimSpace(id), "/")
	for _, p := range supportedPlatforms {
		if p.ID == clean {
			return p, true
		}
	}
	return Platform{}, false
}

func resolveBinaryPath(p Platform) (string, int64, bool) {
	candidates := []string{}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates, filepath.Join(exeDir, p.Filename))
	}
	candidates = append(candidates,
		filepath.Join("bin", p.Filename),
		filepath.Join("data", "agents", p.Filename),
	)

	// Fall back to the local host binary name if it matches the server's OS/Arch.
	if p.GOOS == runtime.GOOS && p.GOARCH == runtime.GOARCH {
		hostName := "qingzhou-agent"
		if runtime.GOOS == "windows" {
			hostName += ".exe"
		}
		if exe, err := os.Executable(); err == nil {
			candidates = append(candidates, filepath.Join(filepath.Dir(exe), hostName))
		}
		candidates = append(candidates,
			filepath.Join("bin", hostName),
			"/usr/local/bin/qingzhou-agent",
		)
	}

	for _, c := range candidates {
		if fi, err := os.Stat(c); err == nil && !fi.IsDir() {
			return c, fi.Size(), true
		}
	}
	return "", 0, false
}

// ListStatus returns availability metadata for all supported agent target platforms.
func ListStatus() []PlatformStatus {
	out := make([]PlatformStatus, 0, len(supportedPlatforms))
	for _, p := range supportedPlatforms {
		_, size, ok := resolveBinaryPath(p)
		out = append(out, PlatformStatus{
			Platform:  p,
			Available: ok,
			SizeBytes: size,
			Path:      protocol.AgentDownloadPrefix + p.ID,
		})
	}
	return out
}

// Serve handles GET /_qingzhou/agent/<platform> requests.
func Serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, protocol.AgentDownloadPrefix)
	p, ok := findPlatform(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	filePath, _, found := resolveBinaryPath(p)
	if !found {
		http.Error(w, "agent binary not present on server for "+p.ID, http.StatusNotFound)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="`+p.Filename+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, filePath)
}
