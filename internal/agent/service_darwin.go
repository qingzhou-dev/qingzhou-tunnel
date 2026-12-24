//go:build darwin

package agent

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

func launchdLabel(name string) string {
	if name == DefaultServiceName {
		return "dev.qingzhou.agent"
	}
	return "dev.qingzhou.agent." + name
}

func launchdPaths(name string) (plistPath, binPath, logPath, domain string, err error) {
	label := launchdLabel(name)
	if os.Geteuid() == 0 {
		return filepath.Join("/Library/LaunchDaemons", label+".plist"),
			"/usr/local/bin/qingzhou-agent",
			filepath.Join("/var/log", name+".log"),
			"system",
			nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", "", "", "", fmt.Errorf("resolve home directory: %w", err)
	}
	return filepath.Join(home, "Library/LaunchAgents", label+".plist"),
		filepath.Join(home, ".local/bin/qingzhou-agent"),
		filepath.Join(home, "Library/Logs", name+".log"),
		"gui/" + strconv.Itoa(os.Getuid()),
		nil
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func renderLaunchdPlist(label, binPath, logPath string, cfg ServiceConfig) string {
	var argsBuf strings.Builder
	fmt.Fprintf(&argsBuf, "\t\t<string>%s</string>\n", xmlEscape(binPath))
	for _, a := range cfg.runArgs() {
		fmt.Fprintf(&argsBuf, "\t\t<string>%s</string>\n", xmlEscape(a))
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>%s</string>
	<key>ProgramArguments</key>
	<array>
%s	</array>
	<key>RunAtLoad</key>
	<true/>
	<key>KeepAlive</key>
	<true/>
	<key>StandardOutPath</key>
	<string>%s</string>
	<key>StandardErrorPath</key>
	<string>%s</string>
</dict>
</plist>
`, xmlEscape(label), argsBuf.String(), xmlEscape(logPath), xmlEscape(logPath))
}

// InstallService registers qingzhou-agent with launchd and starts it immediately.
// Without sudo it installs a per-user LaunchAgent (auto-starts on login);
// with sudo it installs a system LaunchDaemon (auto-starts on boot).
func InstallService(cfg ServiceConfig) error {
	cfg, err := cfg.validate()
	if err != nil {
		return err
	}
	plistPath, targetBin, logPath, domain, err := launchdPaths(cfg.Name)
	if err != nil {
		return err
	}

	binPath, err := copyExecutable(targetBin)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(plistPath), 0o755); err != nil {
		return fmt.Errorf("create launchd directory: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return fmt.Errorf("create log directory: %w", err)
	}

	label := launchdLabel(cfg.Name)
	plistContent := renderLaunchdPlist(label, binPath, logPath, cfg)
	if err := os.WriteFile(plistPath, []byte(plistContent), 0o600); err != nil {
		return fmt.Errorf("write plist %s: %w", plistPath, err)
	}

	// Best-effort unload existing service before reloading.
	_ = exec.Command("launchctl", "bootout", domain+"/"+label).Run()
	if out, err := exec.Command("launchctl", "bootstrap", domain, plistPath).CombinedOutput(); err != nil {
		// Fallback for older macOS launchctl behavior.
		if lout, lerr := exec.Command("launchctl", "load", "-w", plistPath).CombinedOutput(); lerr != nil {
			return fmt.Errorf("launchctl bootstrap failed: %s; load failed: %s (%w)",
				strings.TrimSpace(string(out)), strings.TrimSpace(string(lout)), lerr)
		}
	}

	mode := "当前用户登录后自启（LaunchAgent）"
	if os.Geteuid() == 0 {
		mode = "系统开机自启（LaunchDaemon）"
	}
	fmt.Printf("已安装并启动服务：%s（%s）\n", label, mode)
	fmt.Printf("  二进制路径：%s\n", binPath)
	fmt.Printf("  配置文件：  %s\n", plistPath)
	fmt.Printf("  日志文件：  %s\n", logPath)
	fmt.Printf("  查看状态：  %s status%s\n", binPath, nameFlagHint(cfg.Name))
	return nil
}

// UninstallService stops and removes the launchd service plist.
func UninstallService(name string, removeBinary bool) error {
	name, err := normalizeServiceName(name)
	if err != nil {
		return err
	}
	plistPath, targetBin, _, domain, err := launchdPaths(name)
	if err != nil {
		return err
	}
	if _, err := os.Stat(plistPath); os.IsNotExist(err) {
		return fmt.Errorf("未找到已安装的服务：%s（%s）", launchdLabel(name), plistPath)
	}

	label := launchdLabel(name)
	_ = exec.Command("launchctl", "bootout", domain+"/"+label).Run()
	_ = exec.Command("launchctl", "unload", "-w", plistPath).Run()
	if err := os.Remove(plistPath); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove plist %s: %w", plistPath, err)
	}
	if removeBinary {
		_ = os.Remove(targetBin)
	}
	fmt.Printf("已卸载服务：%s\n", label)
	return nil
}

// ServiceStatus prints the current launchd state for the agent service.
func ServiceStatus(name string) error {
	name, err := normalizeServiceName(name)
	if err != nil {
		return err
	}
	plistPath, _, logPath, domain, err := launchdPaths(name)
	if err != nil {
		return err
	}
	label := launchdLabel(name)
	mode := "当前用户 LaunchAgent"
	if os.Geteuid() == 0 {
		mode = "系统 LaunchDaemon"
	}
	if _, err := os.Stat(plistPath); os.IsNotExist(err) {
		// If non-root, also check whether a system-wide LaunchDaemon was installed with sudo.
		if os.Geteuid() != 0 {
			sysPlist := filepath.Join("/Library/LaunchDaemons", label+".plist")
			if _, serr := os.Stat(sysPlist); serr == nil {
				plistPath = sysPlist
				logPath = filepath.Join("/var/log", name+".log")
				domain = "system"
				mode = "系统 LaunchDaemon"
			} else {
				fmt.Printf("服务 %s 未安装（%s 不存在）\n", label, plistPath)
				return nil
			}
		} else {
			fmt.Printf("服务 %s 未安装（%s 不存在）\n", label, plistPath)
			return nil
		}
	}

	fmt.Printf("服务标识：%s（%s）\n", label, mode)
	fmt.Printf("配置文件：%s\n", plistPath)
	fmt.Printf("日志文件：%s\n", logPath)

	out, err := exec.Command("launchctl", "print", domain+"/"+label).CombinedOutput()
	if err != nil {
		// Fallback check
		lout, lerr := exec.Command("launchctl", "list", label).CombinedOutput()
		if lerr != nil {
			fmt.Printf("运行状态：未加载或已停止\n")
			return nil
		}
		fmt.Printf("运行状态：已加载\n%s\n", strings.TrimSpace(string(lout)))
		return nil
	}

	for _, line := range strings.Split(string(out), "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "state =") || strings.HasPrefix(t, "pid =") || strings.HasPrefix(t, "last exit code =") {
			fmt.Printf("  %s\n", t)
		}
	}
	return nil
}

func nameFlagHint(name string) string {
	if name == DefaultServiceName {
		return ""
	}
	return " --name " + name
}
