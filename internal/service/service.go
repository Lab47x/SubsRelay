// Package service installs AgenticID as a background service that runs as
// the current user, so the Claude Code and Codex sign-ins in that user's
// profile are visible to it.
//
//	Linux:   systemd user unit (~/.config/systemd/user/agenticid.service) + linger
//	macOS:   launchd agent (~/Library/LaunchAgents/dev.agenticid.plist)
//	Windows: scheduled task that starts at logon
package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/lab47x/agenticid/internal/config"
)

const name = "agenticid"

func exe() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

func runCmd(name string, args ...string) error {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// Install writes and starts the service.
func Install() error {
	bin, err := exe()
	if err != nil {
		return err
	}
	home, _ := os.UserHomeDir()
	agidHome := config.Home()
	switch runtime.GOOS {
	case "linux":
		dir := filepath.Join(home, ".config", "systemd", "user")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		unit := fmt.Sprintf(`[Unit]
Description=SubsRelay API gateway for Claude Code, Codex, Antigravity, ChatGPT, local models and OpenRouter
After=network-online.target

[Service]
ExecStart=%s serve
Environment=AGID_HOME=%s
Environment=PATH=%s
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`, bin, agidHome, servicePath(home))
		if err := os.WriteFile(filepath.Join(dir, name+".service"), []byte(unit), 0o644); err != nil {
			return err
		}
		if err := runCmd("systemctl", "--user", "daemon-reload"); err != nil {
			return err
		}
		if err := runCmd("systemctl", "--user", "enable", "--now", name+".service"); err != nil {
			return err
		}
		// Keep running after logout on servers. Not fatal if it fails.
		if u := os.Getenv("USER"); u != "" {
			_ = runCmd("loginctl", "enable-linger", u)
		}
		return nil
	case "darwin":
		dir := filepath.Join(home, "Library", "LaunchAgents")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		logDir := filepath.Join(agidHome, "logs")
		_ = os.MkdirAll(logDir, 0o700)
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>dev.agenticid</string>
  <key>ProgramArguments</key><array><string>%s</string><string>serve</string></array>
  <key>EnvironmentVariables</key><dict>
    <key>AGID_HOME</key><string>%s</string>
    <key>PATH</key><string>%s</string>
  </dict>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
  <key>StandardOutPath</key><string>%s</string>
  <key>StandardErrorPath</key><string>%s</string>
</dict>
</plist>
`, bin, agidHome, servicePath(home), filepath.Join(logDir, "agid.log"), filepath.Join(logDir, "agid.log"))
		p := filepath.Join(dir, "dev.agenticid.plist")
		_ = exec.Command("launchctl", "unload", p).Run()
		if err := os.WriteFile(p, []byte(plist), 0o644); err != nil {
			return err
		}
		return runCmd("launchctl", "load", "-w", p)
	case "windows":
		// A logon task runs in the user's session, where Claude and Codex
		// keep their sign-ins. A SYSTEM service would not see them.
		tr := fmt.Sprintf(`"%s" serve`, bin)
		if err := runCmd("schtasks", "/Create", "/F", "/SC", "ONLOGON", "/RL", "LIMITED", "/TN", "AgenticID", "/TR", tr); err != nil {
			return err
		}
		return runCmd("schtasks", "/Run", "/TN", "AgenticID")
	}
	return fmt.Errorf("background service is not supported on %s; run `agid serve` instead", runtime.GOOS)
}

// Uninstall stops and removes the service.
func Uninstall() error {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "linux":
		_ = runCmd("systemctl", "--user", "disable", "--now", name+".service")
		return os.Remove(filepath.Join(home, ".config", "systemd", "user", name+".service"))
	case "darwin":
		p := filepath.Join(home, "Library", "LaunchAgents", "dev.agenticid.plist")
		_ = exec.Command("launchctl", "unload", p).Run()
		return os.Remove(p)
	case "windows":
		_ = runCmd("schtasks", "/End", "/TN", "AgenticID")
		return runCmd("schtasks", "/Delete", "/F", "/TN", "AgenticID")
	}
	return fmt.Errorf("not supported on %s", runtime.GOOS)
}

// Status prints the OS's view of the service.
func Status() (string, error) {
	var out []byte
	var err error
	switch runtime.GOOS {
	case "linux":
		out, err = exec.Command("systemctl", "--user", "status", "--no-pager", name+".service").CombinedOutput()
	case "darwin":
		out, err = exec.Command("launchctl", "list", "dev.agenticid").CombinedOutput()
	case "windows":
		out, err = exec.Command("schtasks", "/Query", "/TN", "AgenticID").CombinedOutput()
	default:
		return "", fmt.Errorf("not supported on %s", runtime.GOOS)
	}
	return strings.TrimSpace(string(out)), err
}

// servicePath gives the service a PATH that includes where the Claude and
// Codex installers put their binaries.
func servicePath(home string) string {
	parts := []string{filepath.Join(home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin"}
	if p := os.Getenv("PATH"); p != "" {
		parts = append(parts, p)
	}
	return strings.Join(parts, string(os.PathListSeparator))
}
