// Package setup is the interactive first-run wizard and the checks behind
// `agid doctor`: finding, installing and signing in to each provider.
package setup

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lab47x/agenticid/internal/provider"
)

// Status is what detection found for one CLI.
type Status struct {
	Name     string // claude-code | codex
	Path     string // empty if not installed
	Version  string
	SignedIn bool
	Detail   string // e.g. auth method, or why sign-in failed
}

// FindBinary looks on PATH and in each installer's default folder. On
// Windows it returns only native .exe files: npm's .cmd and .bat launchers run
// through cmd.exe, which AgenticID refuses (see provider.CheckLauncher). For
// Codex installed with npm it finds the native codex.exe inside the package.
func FindBinary(name string) string {
	if p, err := exec.LookPath(name); err == nil && provider.CheckLauncher(p, runtime.GOOS) == nil {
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
	ext := ""
	if runtime.GOOS == "windows" {
		ext = ".exe"
	}
	for _, d := range dirs {
		if p := filepath.Join(d, name+ext); isFile(p) {
			return p
		}
	}
	if runtime.GOOS == "windows" && name == "codex" {
		for _, d := range append(pathDirs(), filepath.Join(os.Getenv("APPDATA"), "npm")) {
			if p := npmNativeCodex(d, runtime.GOARCH); p != "" {
				return p
			}
		}
	}
	return ""
}

// npmNativeCodex finds the native codex.exe that a global `npm install -g
// @openai/codex` puts under npmDir (the folder holding the codex.cmd shim).
func npmNativeCodex(npmDir, goarch string) string {
	pkg, triple := "codex-win32-x64", "x86_64-pc-windows-msvc"
	if goarch == "arm64" {
		pkg, triple = "codex-win32-arm64", "aarch64-pc-windows-msvc"
	}
	codexPkg := filepath.Join(npmDir, "node_modules", "@openai", "codex")
	for _, vendor := range []string{
		filepath.Join(codexPkg, "node_modules", "@openai", pkg, "vendor"),
		filepath.Join(npmDir, "node_modules", "@openai", pkg, "vendor"),
		filepath.Join(codexPkg, "vendor"),
	} {
		if p := filepath.Join(vendor, triple, "bin", "codex.exe"); isFile(p) {
			return p
		}
		if p := filepath.Join(vendor, triple, "codex", "codex.exe"); isFile(p) {
			return p
		}
	}
	return ""
}

// windowsShim returns an npm .cmd or .bat launcher for name, if that is all
// there is, so setup can explain why it is not used.
func windowsShim(name string) string {
	if runtime.GOOS != "windows" {
		return ""
	}
	for _, d := range append(pathDirs(), filepath.Join(os.Getenv("APPDATA"), "npm")) {
		for _, e := range []string{".cmd", ".bat"} {
			if p := filepath.Join(d, name+e); isFile(p) {
				return p
			}
		}
	}
	return ""
}

func pathDirs() []string { return filepath.SplitList(os.Getenv("PATH")) }

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// usable resolves a configured or found binary and refuses batch launchers.
// It returns the path to run, or "" and the reason.
func usable(bin, name string) (string, string) {
	if bin == "" {
		bin = FindBinary(name)
		if bin == "" {
			if shim := windowsShim(name); shim != "" {
				return "", fmt.Sprintf("only the npm launcher %s was found; AgenticID needs the native %s.exe (install it with the official installer, or set `binary` in config.toml)", shim, name)
			}
			return "", "not installed"
		}
	}
	if err := provider.CheckLauncher(bin, runtime.GOOS); err != nil {
		return "", err.(*provider.Error).Message
	}
	return bin, ""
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
	s := Status{Name: "claude-code"}
	if s.Path, s.Detail = usable(bin, "claude"); s.Path == "" {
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
	s := Status{Name: "codex"}
	if s.Path, s.Detail = usable(bin, "codex"); s.Path == "" {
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
