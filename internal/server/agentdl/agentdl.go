package agentdl

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/buildinfo"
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
	SHA256    string `json:"sha256,omitempty"`
	Path      string `json:"download_path"`
}

type Manifest struct {
	Version   string           `json:"version"`
	Commit    string           `json:"commit"`
	BuildTime string           `json:"build_time,omitempty"`
	Platforms []PlatformStatus `json:"platforms"`
}

var supportedPlatforms = []Platform{
	{ID: "linux-amd64", Label: "Linux (x86_64 / amd64)", GOOS: "linux", GOARCH: "amd64", Filename: "qingzhou-agent-linux-amd64"},
	{ID: "linux-arm64", Label: "Linux (ARM64)", GOOS: "linux", GOARCH: "arm64", Filename: "qingzhou-agent-linux-arm64"},
	{ID: "darwin-arm64", Label: "macOS (Apple Silicon)", GOOS: "darwin", GOARCH: "arm64", Filename: "qingzhou-agent-darwin-arm64"},
	{ID: "darwin-amd64", Label: "macOS (Intel)", GOOS: "darwin", GOARCH: "amd64", Filename: "qingzhou-agent-darwin-amd64"},
	{ID: "windows-amd64.exe", Label: "Windows (x64)", GOOS: "windows", GOARCH: "amd64", Filename: "qingzhou-agent-windows-amd64.exe"},
}

type cachedHash struct {
	size    int64
	modTime time.Time
	sum     string
}

var (
	hashMu    sync.Mutex
	hashCache = make(map[string]cachedHash)
)

func fileSHA256(path string, size int64, modTime time.Time) string {
	hashMu.Lock()
	if c, ok := hashCache[path]; ok && c.size == size && c.modTime.Equal(modTime) {
		hashMu.Unlock()
		return c.sum
	}
	hashMu.Unlock()

	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return ""
	}
	sum := hex.EncodeToString(h.Sum(nil))

	hashMu.Lock()
	hashCache[path] = cachedHash{size: size, modTime: modTime, sum: sum}
	hashMu.Unlock()
	return sum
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

func resolveBinaryPath(p Platform) (string, os.FileInfo, bool) {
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
			return c, fi, true
		}
	}
	return "", nil, false
}

// ListStatus returns availability and SHA-256 metadata for all supported agent target platforms.
func ListStatus() []PlatformStatus {
	out := make([]PlatformStatus, 0, len(supportedPlatforms))
	for _, p := range supportedPlatforms {
		filePath, fi, ok := resolveBinaryPath(p)
		st := PlatformStatus{
			Platform:  p,
			Available: ok,
			Path:      protocol.AgentDownloadPrefix + p.ID,
		}
		if ok && fi != nil {
			st.SizeBytes = fi.Size()
			st.SHA256 = fileSHA256(filePath, fi.Size(), fi.ModTime())
		}
		out = append(out, st)
	}
	return out
}

// CurrentManifest describes the server's advertised agent version and binaries.
func CurrentManifest() Manifest {
	info := buildinfo.Current()
	return Manifest{
		Version:   info.Version,
		Commit:    info.Commit,
		BuildTime: info.BuildTime,
		Platforms: ListStatus(),
	}
}

// Serve handles GET /_qingzhou/agent/version and GET /_qingzhou/agent/<platform> requests.
func Serve(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, protocol.AgentDownloadPrefix)
	id = strings.TrimPrefix(strings.TrimSpace(id), "/")
	if id == "version" || id == "manifest.json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		b, err := json.Marshal(CurrentManifest())
		if err != nil {
			http.Error(w, "failed to encode manifest", http.StatusInternalServerError)
			return
		}
		_, _ = w.Write(b)
		return
	}

	p, ok := findPlatform(id)
	if !ok {
		http.NotFound(w, r)
		return
	}
	filePath, fi, found := resolveBinaryPath(p)
	if !found {
		http.Error(w, "agent binary not present on server for "+p.ID, http.StatusNotFound)
		return
	}
	if sum := fileSHA256(filePath, fi.Size(), fi.ModTime()); sum != "" {
		w.Header().Set("X-Checksum-SHA256", sum)
	}
	w.Header().Set("X-Agent-Version", buildinfo.Normalize(buildinfo.Version))
	w.Header().Set("Content-Disposition", `attachment; filename="`+p.Filename+`"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeFile(w, r, filePath)
}
