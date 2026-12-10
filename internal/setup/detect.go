// Package setup is the interactive first-run wizard: installing, signing in
// to and checking each provider, and saving the configuration. Whether a
// CLI is ready is decided by provider.CheckCLI, the same check runs use.
package setup

import (
	"os"
	"os/exec"
	"runtime"
)

// Headless guesses whether a browser can be opened on this machine.
func Headless() bool {
	if os.Getenv("AGID_HEADLESS") == "1" || os.Getenv("SSH_CONNECTION") != "" || os.Getenv("SSH_TTY") != "" {
		return true
	}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return true
	}
	if runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return true
	}
	return false
}

// OpenBrowser tries to open url; it reports whether a browser was launched.
func OpenBrowser(url string) bool {
	if Headless() {
		return false
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	return cmd.Start() == nil
}
