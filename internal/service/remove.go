package service

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// Removing the background service for `agid uninstall` and the dashboard's
// Uninstall. Unlike Uninstall, finding nothing to remove is not an error.

// Installed reports whether SubsRelay is set up to run in the background
// here: its systemd unit, launchd agent or Windows logon task exists.
func Installed() bool {
	switch goos {
	case "linux", "darwin":
		p, err := definitionPath()
		if err != nil {
			return false
		}
		_, err = os.Stat(p)
		return err == nil
	case "windows":
		return runCmd("schtasks", "/Query", "/TN", taskName) == nil
	}
	return false
}

// definitionPath is the systemd unit or launchd agent file.
func definitionPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if goos == "darwin" {
		return filepath.Join(home, "Library", "LaunchAgents", label+".plist"), nil
	}
	return filepath.Join(home, ".config", "systemd", "user", name+".service"), nil
}

// Remove removes the background service and its start at login, if there is
// one. With stop, a SubsRelay it runs is stopped first. Without, that
// SubsRelay keeps running: the dashboard's Uninstall runs inside it, and
// stops it itself once it has answered (on macOS, with Unload).
func Remove(stop bool) error {
	switch goos {
	case "linux":
		unit, err := definitionPath()
		if err != nil {
			return err
		}
		if _, err := os.Stat(unit); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		args := []string{"--user", "disable", name + ".service"}
		if stop {
			args = append(args, "--now")
		}
		// Without a user session (over SSH, say) systemctl can't be reached.
		// The unit can't run then either, so it is removed by hand below.
		serr := runCmd("systemctl", args...)
		wants := filepath.Join(filepath.Dir(unit), "default.target.wants", name+".service")
		if err := removeFile(wants); err != nil {
			return err
		}
		if err := removeFile(unit); err != nil {
			return err
		}
		if serr == nil {
			_ = runCmd("systemctl", "--user", "daemon-reload")
		}
		return nil
	case "darwin":
		p, err := definitionPath()
		if err != nil {
			return err
		}
		if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if stop {
			_ = runCmd("launchctl", "unload", p)
		}
		return removeFile(p)
	case "windows":
		if runCmd("schtasks", "/Query", "/TN", taskName) != nil {
			return nil // no task
		}
		if stop {
			_ = runCmd("schtasks", "/End", "/TN", taskName)
		}
		// Deleting the task doesn't stop the SubsRelay it started.
		return runCmd("schtasks", "/Delete", "/F", "/TN", taskName)
	}
	return nil
}

// Unload stops the background SubsRelay that Remove(false) left running on
// macOS, where launchd would otherwise start it again when it exits. It is
// for that SubsRelay itself, as its last step: launchd stops it, so the call
// may not return. Elsewhere it does nothing.
func Unload() error {
	if goos != "darwin" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	target := fmt.Sprintf("gui/%d/%s", os.Getuid(), label)
	if err := exec.CommandContext(ctx, "launchctl", "bootout", target).Run(); err == nil {
		return nil
	}
	return runCmd("launchctl", "remove", label)
}

// Shortcut is the dashboard shortcut's path, or "" when there is none.
func Shortcut() string {
	p := shortcutPath()
	if p == "" {
		return ""
	}
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}

func removeFile(p string) error {
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
