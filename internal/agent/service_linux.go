//go:build linux

package agent

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const linuxDefaultBinPath = "/usr/local/bin/qingzhou-agent"

func systemdUnitPath(name string) string {
	return filepath.Join("/etc/systemd/system", name+".service")
}

func systemdQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, `%`, `%%`)
	if strings.ContainsAny(s, " \t\n\"'") {
		return `"` + s + `"`
	}
	return s
}

func renderSystemdUnit(binPath string, cfg ServiceConfig) string {
	parts := make([]string, 0, 1+len(cfg.runArgs()))
	parts = append(parts, systemdQuote(binPath))
	for _, a := range cfg.runArgs() {
		parts = append(parts, systemdQuote(a))
	}
	return fmt.Sprintf(`[Unit]
Description=Qingzhou Tunnel Agent (%s)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=%s
Restart=always
RestartSec=3
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
`, cfg.Name, strings.Join(parts, " "))
}

// InstallService installs qingzhou-agent as a systemd service and starts it immediately.
func InstallService(cfg ServiceConfig) error {
	cfg, err := cfg.validate()
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return fmt.Errorf("未检测到 systemctl（当前环境不支持 systemd 服务）")
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf("安装 systemd 服务需要 root 权限，请使用 sudo 重新执行")
	}

	binPath, err := copyExecutable(linuxDefaultBinPath)
	if err != nil {
		return err
	}

	unitPath := systemdUnitPath(cfg.Name)
	unitContent := renderSystemdUnit(binPath, cfg)
	if err := os.WriteFile(unitPath, []byte(unitContent), 0o600); err != nil {
		return fmt.Errorf("write unit file %s: %w", unitPath, err)
	}

	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl daemon-reload failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	if out, err := exec.Command("systemctl", "enable", "--now", cfg.Name).CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl enable --now %s failed: %s (%w)", cfg.Name, strings.TrimSpace(string(out)), err)
	}

	fmt.Printf("已安装并启动开机自启服务：%s\n", cfg.Name)
	fmt.Printf("  二进制路径：%s\n", binPath)
	fmt.Printf("  服务文件：  %s\n", unitPath)
	fmt.Printf("  查看状态：  qingzhou-agent status%s\n", nameFlagHint(cfg.Name))
	fmt.Printf("  查看日志：  journalctl -u %s -f\n", cfg.Name)
	return nil
}

// UninstallService stops, disables, and removes the systemd service unit.
func UninstallService(name string, removeBinary bool) error {
	name, err := normalizeServiceName(name)
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return fmt.Errorf("未检测到 systemctl")
	}
	if os.Geteuid() != 0 {
		return fmt.Errorf("卸载 systemd 服务需要 root 权限，请使用 sudo 重新执行")
	}

	unitPath := systemdUnitPath(name)
	if _, err := os.Stat(unitPath); os.IsNotExist(err) {
		return fmt.Errorf("未找到已安装的服务：%s（%s）", name, unitPath)
	}

	_ = exec.Command("systemctl", "disable", "--now", name).Run()
	if err := os.Remove(unitPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove unit file %s: %w", unitPath, err)
	}
	_ = exec.Command("systemctl", "daemon-reload").Run()
	_ = exec.Command("systemctl", "reset-failed", name).Run()

	if removeBinary {
		_ = os.Remove(linuxDefaultBinPath)
	}
	fmt.Printf("已卸载开机自启服务：%s\n", name)
	return nil
}

// ServiceStatus prints the current systemd status for the agent service.
func ServiceStatus(name string) error {
	name, err := normalizeServiceName(name)
	if err != nil {
		return err
	}
	if _, err := exec.LookPath("systemctl"); err != nil {
		return fmt.Errorf("未检测到 systemctl")
	}

	unitPath := systemdUnitPath(name)
	if _, err := os.Stat(unitPath); os.IsNotExist(err) {
		fmt.Printf("服务 %s 未安装（%s 不存在）\n", name, unitPath)
		return nil
	}

	enabledOut, _ := exec.Command("systemctl", "is-enabled", name).Output()
	activeOut, _ := exec.Command("systemctl", "is-active", name).Output()
	fmt.Printf("服务名称：%s\n", name)
	fmt.Printf("服务文件：%s\n", unitPath)
	fmt.Printf("开机自启：%s\n", strings.TrimSpace(string(enabledOut)))
	fmt.Printf("运行状态：%s\n\n", strings.TrimSpace(string(activeOut)))

	cmd := exec.Command("systemctl", "status", "--no-pager", name)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	_ = cmd.Run()
	return nil
}

func nameFlagHint(name string) string {
	if name == DefaultServiceName {
		return ""
	}
	return " --name " + name
}
