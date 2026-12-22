package agent

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/qingzhou/qingzhou-tunnel/internal/buildinfo"
	"github.com/qingzhou/qingzhou-tunnel/internal/protocol"
)

type UpgradeConfig struct {
	EdgeURL  string
	Force    bool
	Insecure bool
}

type manifestPlatform struct {
	ID        string `json:"id"`
	GOOS      string `json:"goos"`
	GOARCH    string `json:"goarch"`
	Available bool   `json:"available"`
	SizeBytes int64  `json:"size_bytes"`
	SHA256    string `json:"sha256"`
	Path      string `json:"download_path"`
}

type versionManifest struct {
	Version   string             `json:"version"`
	Commit    string             `json:"commit"`
	BuildTime string             `json:"build_time"`
	Platforms []manifestPlatform `json:"platforms"`
}

// RunUpgrade checks the server's agent version manifest and atomically replaces
// the running executable after SHA-256 verification.
func RunUpgrade(ctx context.Context, cfg UpgradeConfig) error {
	base := strings.TrimRight(strings.TrimSpace(cfg.EdgeURL), "/")
	if base == "" {
		return fmt.Errorf("--edge is required (e.g. https://tunnel.example.com)")
	}
	client := &http.Client{
		Timeout: 60 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{
				InsecureSkipVerify: cfg.Insecure,
			},
		},
	}

	manifestURL := base + protocol.AgentDownloadPrefix + "version"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("fetch version manifest: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("version manifest returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	var m versionManifest
	if err := json.Unmarshal(body, &m); err != nil {
		return fmt.Errorf("parse version manifest: %w", err)
	}

	cur := buildinfo.Normalize(buildinfo.Version)
	latest := buildinfo.Normalize(m.Version)
	if !cfg.Force && !buildinfo.IsOutdated(cur, latest) {
		fmt.Printf("已是最新版本：v%s（服务端：v%s）\n", cur, latest)
		return nil
	}

	var target *manifestPlatform
	for i := range m.Platforms {
		p := &m.Platforms[i]
		if p.GOOS == runtime.GOOS && p.GOARCH == runtime.GOARCH {
			target = p
			break
		}
	}
	if target == nil || !target.Available {
		return fmt.Errorf("服务端未提供 %s/%s 的升级包", runtime.GOOS, runtime.GOARCH)
	}

	dlURL := base + target.Path
	fmt.Printf("正在从 %s 下载 v%s（当前 v%s）...\n", dlURL, latest, cur)
	dreq, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
	if err != nil {
		return err
	}
	dresp, err := client.Do(dreq)
	if err != nil {
		return fmt.Errorf("download binary: %w", err)
	}
	defer dresp.Body.Close()
	if dresp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned HTTP %d", dresp.StatusCode)
	}

	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("locate current executable: %w", err)
	}
	exePath, _ = filepath.EvalSymlinks(exePath)

	tmpFile, err := os.CreateTemp(filepath.Dir(exePath), ".qingzhou-agent-upgrade-*")
	if err != nil {
		return fmt.Errorf("create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmpFile, h), dresp.Body); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("write temp file: %w", err)
	}
	if err := tmpFile.Close(); err != nil {
		return err
	}

	gotSum := hex.EncodeToString(h.Sum(nil))
	wantSum := strings.ToLower(strings.TrimSpace(target.SHA256))
	if wantSum != "" && gotSum != wantSum {
		return fmt.Errorf("SHA-256 校验失败：got %s, want %s", gotSum, wantSum)
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return fmt.Errorf("chmod temp file: %w", err)
	}

	if runtime.GOOS == "windows" {
		oldPath := exePath + ".old"
		_ = os.Remove(oldPath)
		if err := os.Rename(exePath, oldPath); err != nil {
			return fmt.Errorf("backup existing executable: %w", err)
		}
	}
	if err := os.Rename(tmpPath, exePath); err != nil {
		return fmt.Errorf("replace executable: %w", err)
	}

	fmt.Printf("升级完成：v%s -> v%s（SHA-256 已校验），请重启运行中的客户端以生效。\n", cur, latest)
	return nil
}
