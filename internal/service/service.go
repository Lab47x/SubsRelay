// Package service installs AgenticID as a background service that runs as
// the current user, so the Claude Code and Codex sign-ins in that user's
// profile are visible to it.
//
//	Linux:   systemd user unit (~/.config/systemd/user/agenticid.service) + linger
//	macOS:   launchd agent (~/Library/LaunchAgents/dev.agenticid.plist)
//	Windows: scheduled task that starts at the user's own logon (no admin rights needed)
package service

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/proc"
)

const (
	name     = "agenticid"
	taskName = "AgenticID" // the Windows scheduled task
	label    = "dev.agenticid"
)

func exe() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(p)
}

// runCmd runs a command and returns its output with any error; tests
// replace it. In the background on Windows (the dashboard's start at login
// and Uninstall), the command opens no console window.
var runCmd = func(name string, args ...string) error {
	out, err := proc.Prepare(exec.Command(name, args...)).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s %s: %v: %s", name, strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

// goos is the system SubsRelay runs on.
var goos = runtime.GOOS

// Install writes the service, has it start at login, and starts it, or
// restarts it when it runs, so it uses the saved settings.
func Install() error {
	bin, err := exe()
	if err != nil {
		return err
	}
	switch goos {
	case "linux":
		if err := writeUnit(bin); err != nil {
			return err
		}
		if err := runCmd("systemctl", "--user", "daemon-reload"); err != nil {
			return err
		}
		if err := runCmd("systemctl", "--user", "enable", name+".service"); err != nil {
			return err
		}
		// restart, not start: a running SubsRelay picks up the settings setup just saved.
		if err := runCmd("systemctl", "--user", "restart", name+".service"); err != nil {
			return err
		}
		// Keep running after logout on servers. Not fatal if it fails.
		if u := os.Getenv("USER"); u != "" {
			_ = runCmd("loginctl", "enable-linger", u)
		}
		return nil
	case "darwin":
		p, err := plistPath()
		if err != nil {
			return err
		}
		_ = exec.Command("launchctl", "unload", p).Run()
		if err := writePlist(bin); err != nil {
			return err
		}
		return runCmd("launchctl", "load", "-w", p)
	case "windows":
		// A logon task runs in the user's session, where Claude and Codex
		// keep their sign-ins. A SYSTEM service would not see them.
		if err := registerTask(bin); err != nil {
			return err
		}
		// End a running copy first, so the new one has the settings setup just saved.
		_ = runCmd("schtasks", "/End", "/TN", taskName)
		return runCmd("schtasks", "/Run", "/TN", taskName)
	}
	return fmt.Errorf("background service is not supported on %s; run `agid serve` instead", goos)
}

// writeUnit writes the systemd user unit.
func writeUnit(bin string) error {
	home, _ := os.UserHomeDir()
	dir := filepath.Join(home, ".config", "systemd", "user")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := filepath.Abs(config.Home())
	if err != nil {
		return err
	}
	quote := func(s string) string { return strconv.Quote(strings.ReplaceAll(s, "%", "%%")) }
	unit := fmt.Sprintf(`[Unit]
Description=SubsRelay API gateway for Claude Code, Codex, Antigravity, ChatGPT, local models and OpenRouter
After=network-online.target

[Service]
ExecStart=%s serve
Environment=%s
Environment=%s
Restart=on-failure
RestartSec=5

[Install]
WantedBy=default.target
`, quote(strings.ReplaceAll(bin, "$", "$$")), quote("AGID_HOME="+data), quote("PATH="+servicePath(home)))
	return os.WriteFile(filepath.Join(dir, name+".service"), []byte(unit), 0o644)
}

func plistPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "Library", "LaunchAgents", label+".plist"), nil
}

// writePlist writes the launchd agent.
func writePlist(bin string) error {
	home, _ := os.UserHomeDir()
	p, err := plistPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	agidHome, err := filepath.Abs(config.Home())
	if err != nil {
		return err
	}
	logDir := filepath.Join(agidHome, "logs")
	logPath := xmlText(filepath.Join(logDir, "agid.log"))
	_ = os.MkdirAll(logDir, 0o700)
	plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>%s</string>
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
`, label, xmlText(bin), xmlText(agidHome), xmlText(servicePath(home)), logPath, logPath)
	return os.WriteFile(p, []byte(plist), 0o644)
}

// Restart restarts the background SubsRelay, so it runs the program now at
// its path, as after an update. It reports false, and does nothing, when
// there is no background service to restart.
func Restart() (bool, error) {
	home, _ := os.UserHomeDir()
	switch goos {
	case "linux":
		if _, err := os.Stat(filepath.Join(home, ".config", "systemd", "user", name+".service")); err != nil {
			return false, nil
		}
		return true, runCmd("systemctl", "--user", "restart", name+".service")
	case "darwin":
		if _, err := os.Stat(filepath.Join(home, "Library", "LaunchAgents", label+".plist")); err != nil {
			return false, nil
		}
		return true, runCmd("launchctl", "kickstart", "-k", fmt.Sprintf("gui/%d/%s", os.Getuid(), label))
	case "windows":
		if runCmd("schtasks", "/Query", "/TN", taskName) != nil {
			return false, nil // no task
		}
		// A disabled task (start at login turned off) won't run: allow it for
		// this one start. Only when it is known to be off: if its XML can't be
		// read, switching it back off afterwards could turn off a task that
		// was on, so it is only ended and run.
		if on, err := taskEnabled(); err == nil && !on {
			if err := runCmd("schtasks", "/Change", "/TN", taskName, "/ENABLE"); err != nil {
				return true, err
			}
			defer runCmd("schtasks", "/Change", "/TN", taskName, "/DISABLE")
		}
		_ = runCmd("schtasks", "/End", "/TN", taskName)
		return true, runCmd("schtasks", "/Run", "/TN", taskName)
	}
	return false, nil
}

// Uninstall stops and removes the service.
func Uninstall() error {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "linux":
		_ = runCmd("systemctl", "--user", "disable", "--now", name+".service")
		return os.Remove(filepath.Join(home, ".config", "systemd", "user", name+".service"))
	case "darwin":
		p := filepath.Join(home, "Library", "LaunchAgents", label+".plist")
		_ = exec.Command("launchctl", "unload", p).Run()
		return os.Remove(p)
	case "windows":
		_ = runCmd("schtasks", "/End", "/TN", taskName)
		return runCmd("schtasks", "/Delete", "/F", "/TN", taskName)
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
		out, err = exec.Command("launchctl", "list", label).CombinedOutput()
	case "windows":
		out, err = exec.Command("schtasks", "/Query", "/TN", taskName).CombinedOutput()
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
