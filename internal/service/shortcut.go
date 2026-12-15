package service

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// The dashboard shortcut: an entry in the Windows Start menu, or in the
// Linux desktop's app list, that opens the dashboard in the browser. It is
// an address, not a program, so opening it starts no console window.
// macOS gets none yet.

// shortcutPath is where the shortcut goes on this system, or "" for none.
func shortcutPath() string {
	switch goos {
	case "windows":
		if d := os.Getenv("APPDATA"); d != "" {
			return filepath.Join(d, "Microsoft", "Windows", "Start Menu", "Programs", "SubsRelay dashboard.url")
		}
	case "linux":
		if home, err := os.UserHomeDir(); err == nil {
			data := os.Getenv("XDG_DATA_HOME")
			if data == "" {
				data = filepath.Join(home, ".local", "share")
			}
			return filepath.Join(data, "applications", "subsrelay-dashboard.desktop")
		}
	}
	return ""
}

// shortcut is the shortcut file's content for this system.
func shortcut(url string) string {
	if goos == "windows" {
		return "[InternetShortcut]\r\nURL=" + url + "\r\n"
	}
	return fmt.Sprintf(`[Desktop Entry]
Type=Application
Version=1.0
Name=SubsRelay dashboard
Comment=Open the SubsRelay dashboard in your browser
Exec=xdg-open %s
Terminal=false
Categories=Network;Development;
`, url)
}

// AddShortcut adds or updates the dashboard shortcut, which opens url. It
// returns where it put it, or "" on a system that gets none.
func AddShortcut(url string) (string, error) {
	p := shortcutPath()
	if p == "" {
		return "", nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	return p, os.WriteFile(p, []byte(shortcut(url)), 0o644)
}

// RemoveShortcut removes the dashboard shortcut, if there is one.
func RemoveShortcut() error {
	p := shortcutPath()
	if p == "" {
		return nil
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
