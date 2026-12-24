//go:build windows

package agent

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

func windowsDefaultBinPath() string {
	base := os.Getenv("ProgramData")
	if base == "" {
		base = `C:\ProgramData`
	}
	return filepath.Join(base, "qingzhou-agent", "qingzhou-agent.exe")
}

func xmlEscape(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func quoteWinArg(s string) string {
	if s == "" || !strings.ContainsAny(s, " \t\"") {
		return s
	}
	return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
}

func renderWindowsTaskXML(binPath string, cfg ServiceConfig) string {
	quoted := make([]string, 0, len(cfg.runArgs()))
	for _, a := range cfg.runArgs() {
		quoted = append(quoted, quoteWinArg(a))
	}
	return fmt.Sprintf(`<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.4" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Qingzhou Tunnel Agent (%s)</Description>
  </RegistrationInfo>
  <Triggers>
    <BootTrigger>
      <Enabled>true</Enabled>
    </BootTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">
      <UserId>S-1-5-18</UserId>
      <RunLevel>HighestAvailable</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <StartWhenAvailable>true</StartWhenAvailable>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Enabled>true</Enabled>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>999</Count>
    </RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>%s</Command>
      <Arguments>%s</Arguments>
    </Exec>
  </Actions>
</Task>
`, xmlEscape(cfg.Name), xmlEscape(binPath), xmlEscape(strings.Join(quoted, " ")))
}

// InstallService registers qingzhou-agent as a Windows boot-time Scheduled Task
// running under SYSTEM with automatic restart on failure, and starts it immediately.
func InstallService(cfg ServiceConfig) error {
	cfg, err := cfg.validate()
	if err != nil {
		return err
	}

	targetBin := windowsDefaultBinPath()
	binPath, err := copyExecutable(targetBin)
	if err != nil {
		return fmt.Errorf("安装失败（请确认以管理员身份运行 PowerShell）: %w", err)
	}

	xmlPath := filepath.Join(filepath.Dir(binPath), cfg.Name+".task.xml")
	if err := os.WriteFile(xmlPath, encodeUTF16LE(renderWindowsTaskXML(binPath, cfg)), 0o600); err != nil {
		return fmt.Errorf("write task xml: %w", err)
	}
	defer os.Remove(xmlPath)

	if out, err := exec.Command("schtasks", "/Create", "/F", "/TN", cfg.Name, "/XML", xmlPath).CombinedOutput(); err != nil {
		return fmt.Errorf("注册开机自启任务失败（请以管理员身份运行）: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	if out, err := exec.Command("schtasks", "/Run", "/TN", cfg.Name).CombinedOutput(); err != nil {
		return fmt.Errorf("启动任务失败: %s (%w)", strings.TrimSpace(string(out)), err)
	}

	fmt.Printf("已安装并启动开机自启任务：%s\n", cfg.Name)
	fmt.Printf("  二进制路径：%s\n", binPath)
	fmt.Printf("  查看状态：  \"%s\" status%s\n", binPath, nameFlagHint(cfg.Name))
	return nil
}

// UninstallService stops and removes the Windows Scheduled Task.
func UninstallService(name string, removeBinary bool) error {
	name, err := normalizeServiceName(name)
	if err != nil {
		return err
	}
	_ = exec.Command("schtasks", "/End", "/TN", name).Run()
	if out, err := exec.Command("schtasks", "/Delete", "/F", "/TN", name).CombinedOutput(); err != nil {
		return fmt.Errorf("卸载任务 %s 失败（请确认已安装并以管理员身份运行）: %s (%w)", name, strings.TrimSpace(string(out)), err)
	}
	if removeBinary {
		_ = os.Remove(windowsDefaultBinPath())
	}
	fmt.Printf("已卸载开机自启任务：%s\n", name)
	return nil
}

// ServiceStatus displays the Windows Scheduled Task status.
func ServiceStatus(name string) error {
	name, err := normalizeServiceName(name)
	if err != nil {
		return err
	}
	cmd := exec.Command("schtasks", "/Query", "/TN", name, "/V", "/FO", "LIST")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		fmt.Printf("未找到开机自启任务：%s\n", name)
	}
	return nil
}

func nameFlagHint(name string) string {
	if name == DefaultServiceName {
		return ""
	}
	return " --name " + name
}

func encodeUTF16LE(s string) []byte {
	words := utf16.Encode([]rune(s))
	out := make([]byte, 2+len(words)*2)
	out[0], out[1] = 0xFF, 0xFE // UTF-16LE BOM for schtasks /XML
	for i, w := range words {
		out[2+i*2] = byte(w)
		out[2+i*2+1] = byte(w >> 8)
	}
	return out
}
