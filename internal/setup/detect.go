// Package setup is the interactive first-run wizard and the checks behind
// `agid doctor`: finding, installing and signing in to each provider.
package setup

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Status is what detection found for one CLI.
type Status struct {
	Name     string // claude-code | codex
	Path     string // empty if not installed
	Version  string
	SignedIn bool
	Detail   string // e.g. auth method, or why sign-in failed
}

// FindBinary looks on PATH and in each installer's default folder.
func FindBinary(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	var dirs []string
	switch runtime.GOOS {
	case "windows":
		dirs = []string{
			filepath.Join(home, ".local", "bin"),
			filepath.Join(os.Getenv("APPDATA"), "npm"),
			filepath.Join(os.Getenv("LOCALAPPDATA"), "Microsoft", "WinGet", "Links"),
		}
	default:
		dirs = []string{filepath.Join(home, ".local", "bin"), filepath.Join(home, ".claude", "local"),
			filepath.Join(home, ".codex", "bin"), "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}
	}
	exts := []string{""}
	if runtime.GOOS == "windows" {
		exts = []string{".exe", ".cmd", ".bat"}
	}
	for _, d := range dirs {
		for _, e := range exts {
			p := filepath.Join(d, name+e)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

func run(ctx context.Context, timeout time.Duration, bin string, args ...string) (string, int) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, bin, args...).CombinedOutput()
	code := 0
	if err != nil {
		code = -1
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
	}
	return strings.TrimSpace(string(out)), code
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// DetectClaude finds Claude Code and checks its sign-in.
func DetectClaude(ctx context.Context, bin string) Status {
	s := Status{Name: "claude-code", Path: bin}
	if s.Path == "" {
		s.Path = FindBinary("claude")
	}
	if s.Path == "" {
		s.Detail = "not installed"
		return s
	}
	v, _ := run(ctx, 20*time.Second, s.Path, "--version")
	s.Version = strings.TrimSuffix(firstLine(v), " (Claude Code)")
	out, _ := run(ctx, 20*time.Second, s.Path, "auth", "status")
	var st struct {
		LoggedIn   bool   `json:"loggedIn"`
		AuthMethod string `json:"authMethod"`
	}
	if json.Unmarshal([]byte(out), &st) == nil {
		s.SignedIn = st.LoggedIn
		if st.LoggedIn {
			s.Detail = "signed in (" + st.AuthMethod + ")"
		} else {
			s.Detail = "not signed in"
		}
	} else {
		s.Detail = firstLine(out)
	}
	return s
}

// DetectCodex finds Codex and checks its sign-in.
func DetectCodex(ctx context.Context, bin string) Status {
	s := Status{Name: "codex", Path: bin}
	if s.Path == "" {
		s.Path = FindBinary("codex")
	}
	if s.Path == "" {
		s.Detail = "not installed"
		return s
	}
	v, _ := run(ctx, 20*time.Second, s.Path, "--version")
	s.Version = strings.TrimPrefix(firstLine(v), "codex-cli ")
	out, code := run(ctx, 20*time.Second, s.Path, "login", "status")
	s.SignedIn = code == 0
	s.Detail = firstLine(out)
	if s.Detail == "" {
		if s.SignedIn {
			s.Detail = "signed in"
		} else {
			s.Detail = "not signed in"
		}
	}
	return s
}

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
