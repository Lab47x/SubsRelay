// Package setup is the interactive first-run wizard: installing, signing in
// to and checking each provider, and saving the configuration. Whether a
// CLI is ready is decided by provider.CheckCLI, the same check runs use.
package setup

import (
	"net"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"strings"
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

// SSHTunnel is the command that, run on the person's own computer, makes
// SubsRelay's loopback address on this one reachable there, when this
// terminal is an SSH session and SubsRelay listens on loopback. Otherwise "".
// The local port must be SubsRelay's own: its Host check wants that port.
func SSHTunnel(listen string) string {
	host, port, err := net.SplitHostPort(listen)
	if err != nil || !(host == "127.0.0.1" || host == "localhost" || host == "::1") {
		return ""
	}
	return sshTunnel(os.Getenv("SSH_CONNECTION"), currentUser(), port)
}

func sshTunnel(conn, who, port string) string {
	// SSH_CONNECTION is "client-ip client-port server-ip server-port".
	f := strings.Fields(conn)
	if len(f) != 4 {
		return ""
	}
	cmd := "ssh -L " + port + ":127.0.0.1:" + port
	if f[3] != "22" {
		cmd += " -p " + f[3]
	}
	target := f[2]
	if who != "" {
		target = who + "@" + target
	}
	return cmd + " " + target
}

func currentUser() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}
	name := u.Username
	if i := strings.LastIndex(name, `\`); i >= 0 {
		name = name[i+1:] // DOMAIN\name on Windows
	}
	return name
}
