package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/lab47x/agenticid/internal/managed"
	"github.com/lab47x/agenticid/internal/proc"
)

// Minimum CLI versions. Codex needs permission profiles that extend the
// built-in sandboxes, which the private-files deny list relies on; older
// releases ignore them, so runs refuse those too. Claude Code needs
// --permission-prompts (older releases fail on the flag).
const (
	MinCodexVersion  = "0.133.0"
	MinClaudeVersion = "2.1.259"
)

// Readiness is what checking a provider found. Setup, `agid doctor`, the
// dashboard and the registry all read it, so they agree on "ready".
type Readiness struct {
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	Path     string `json:"path,omitempty"` // the CLI to run; empty if none is usable
	Version  string `json:"version,omitempty"`
	TooOld   bool   `json:"too_old,omitempty"`
	SignedIn bool   `json:"signed_in"` // the CLI's own sign-in, or an API key AgenticID passes it
	// CheckFailed means sign-in could not be checked. A retry or a setup
	// change may be needed, so don't prompt the owner to sign in again.
	CheckFailed bool `json:"check_failed,omitempty"`
	// Settings is the settings folder the CLI runs with, which holds its
	// sign-in for AgenticID.
	Settings string `json:"settings,omitempty"`
	// Managed means runs use SubsRelay's own copy of the CLI.
	Managed bool   `json:"managed,omitempty"`
	Detail  string `json:"detail,omitempty"`
	// Ready means runs can use it: found, new enough, and signed in.
	Ready bool `json:"ready"`
}

// CheckCLI checks a CLI provider by name, signed in to the settings folder
// dir, with no API key. It checks SubsRelay's own copy in the folder
// managed when that is set, otherwise bin, otherwise wherever the CLI is
// installed. Setup uses it while the configuration is still being chosen.
func CheckCLI(ctx context.Context, name, bin, managed, dir string) Readiness {
	switch name {
	case NameClaude:
		return (&Claude{Binary: bin, Managed: managed, SettingsDir: dir}).Check(ctx)
	case NameCodex:
		return (&Codex{Binary: bin, Managed: managed, SettingsDir: dir}).Check(ctx)
	}
	return Readiness{Name: name, Detail: "unknown provider"}
}

// Check finds Claude Code, checks its version and checks its sign-in, under
// the same environment its runs get.
func (c *Claude) Check(ctx context.Context) Readiness {
	r := Readiness{Name: NameClaude, Settings: c.SettingsDir, Managed: c.Managed != ""}
	if r.Path, r.Detail = c.program(); r.Path == "" {
		return r
	}
	env, err := c.env()
	if err != nil {
		r.Detail = err.(*Error).Message
		return r
	}
	if !gate(ctx, &r, env, "Claude Code", MinClaudeVersion, updateHint(c.Managed, "claude update", managed.Claude)) {
		return r
	}
	if c.ExtraEnv["ANTHROPIC_API_KEY"] != "" {
		r.SignedIn, r.Detail = true, "uses an Anthropic API key"
	} else {
		out, _ := runCLI(ctx, r.Path, env, "auth", "status")
		var st struct {
			LoggedIn   bool   `json:"loggedIn"`
			AuthMethod string `json:"authMethod"`
		}
		switch {
		case json.Unmarshal([]byte(out), &st) != nil:
			r.Detail = firstLine(out)
		case st.LoggedIn:
			r.SignedIn, r.Detail = true, "signed in ("+st.AuthMethod+")"
		default:
			r.Detail = "not signed in"
		}
	}
	r.Ready = r.SignedIn
	return r
}

// Check finds Codex, checks its version and checks its sign-in, under the
// same environment its runs get.
func (c *Codex) Check(ctx context.Context) Readiness {
	r := Readiness{Name: NameCodex, Settings: c.SettingsDir, Managed: c.Managed != ""}
	if r.Path, r.Detail = c.program(); r.Path == "" {
		return r
	}
	env, err := c.env()
	if err != nil {
		r.Detail = err.(*Error).Message
		return r
	}
	if !gate(ctx, &r, env, "Codex", MinCodexVersion, updateHint(c.Managed, "codex update", managed.Codex)) {
		return r
	}
	if key, ok := c.ExtraEnv["CODEX_API_KEY"]; ok {
		if strings.TrimSpace(key) == "" {
			r.CheckFailed, r.Detail = true, ErrCodexKey.Error()
			return r
		}
		r.SignedIn, r.Detail = true, "uses an OpenAI API key"
	} else {
		account, _, err := c.probe(ctx, r.Path, env, false)
		if err != nil {
			r.CheckFailed = err != ErrCodexSignIn
			r.Detail = err.Error()
			return r
		}
		r.SignedIn, r.Detail = true, "Logged in using ChatGPT"
		if account == "apiKey" {
			r.Detail = "uses an OpenAI API key"
		}
	}
	r.Ready = r.SignedIn
	return r
}

// updateHint is the command that updates a CLI: SubsRelay's for its own
// copy, the CLI's own otherwise.
func updateHint(managedRoot, own, cli string) string {
	if managedRoot != "" {
		return "agid cli update " + cli
	}
	return own
}

// gate reads the CLI's version into r and refuses one older than min.
func gate(ctx context.Context, r *Readiness, env []string, label, min, update string) bool {
	r.Version = cliVersion(ctx, r.Path, env)
	if r.Version != "" && versionLess(r.Version, min) {
		r.TooOld = true
		r.Detail = fmt.Sprintf("%s %s is too old: SubsRelay needs %s or later; run `%s`", label, r.Version, min, update)
		return false
	}
	return true
}

// resolveCLI returns the program to run for a CLI: SubsRelay's own copy
// when managedRoot is set, else bin if set (looked up on PATH when it has no
// folder), otherwise the first native install FindBinary finds. Windows batch
// launchers are refused. On failure it returns "" and the reason.
func resolveCLI(bin, name, managedRoot string) (path, reason string) {
	if managedRoot != "" {
		cli := map[string]string{"claude": managed.Claude, "codex": managed.Codex}[name]
		if p := (managed.Copies{Root: managedRoot}).Program(cli); p != "" {
			return p, ""
		}
		return "", "SubsRelay's own copy is not installed (`agid cli install " + cli + "` installs it)"
	}
	if bin == "" {
		if p := FindBinary(name); p != "" {
			return p, ""
		}
		if shim := windowsShim(name); shim != "" {
			return "", fmt.Sprintf("only the npm launcher %s was found; SubsRelay needs the native %s.exe (`agid cli install %s` installs SubsRelay's own copy; or install it with the official installer, or set `binary` in config.toml)", shim, name, map[string]string{"claude": managed.Claude, "codex": managed.Codex}[name])
		}
		return "", "not installed"
	}
	p, err := exec.LookPath(bin)
	if err != nil {
		return "", fmt.Sprintf("%s not found", bin)
	}
	if err := CheckLauncher(p, runtime.GOOS); err != nil {
		return "", err.(*Error).Message
	}
	return p, ""
}

// runCLI runs a short CLI command and returns its trimmed output and exit
// code (-1 when it could not run).
func runCLI(ctx context.Context, path string, env []string, args ...string) (string, int) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := proc.Prepare(exec.CommandContext(ctx, path, args...))
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := proc.Run(cmd) // with whatever the CLI leaves running
	code := 0
	if err != nil {
		code = -1
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
	}
	return strings.TrimSpace(out.String()), code
}

// cliVersion runs `<cli> --version` and returns the version, or "".
func cliVersion(ctx context.Context, path string, env []string) string {
	out, code := runCLI(ctx, path, env, "--version")
	if code != 0 {
		return ""
	}
	return parseVersion(out)
}

// parseVersion returns the first dotted number in a --version line, such as
// "0.175.0" from "codex-cli 0.175.0" or "2.1.300" from "2.1.300 (Claude
// Code)".
func parseVersion(out string) string {
	// Codex can print a PATH warning before the actual version line.
	for line := range strings.SplitSeq(out, "\n") {
		if strings.HasPrefix(line, "codex-cli ") {
			out = line
			break
		}
	}
	for _, f := range strings.Fields(firstLine(out)) {
		if f[0] >= '0' && f[0] <= '9' && strings.Contains(f, ".") {
			return f
		}
	}
	return ""
}

// versionLess compares dotted numeric versions; a pre-release suffix such as
// "-alpha.1" is ignored.
func versionLess(a, b string) bool {
	pa, pb := versionParts(a), versionParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] != pb[i] {
			return pa[i] < pb[i]
		}
	}
	return false
}

func versionParts(v string) [3]int {
	var out [3]int
	v, _, _ = strings.Cut(v, "-")
	for i, p := range strings.SplitN(v, ".", 3) {
		n, _ := strconv.Atoi(p)
		out[i] = n
	}
	return out
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[:i])
	}
	return s
}

// FindBinary looks on PATH and in each installer's default folder. On
// Windows it returns only native .exe files: npm's .cmd and .bat launchers run
// through cmd.exe, which AgenticID refuses (see CheckLauncher). For Claude
// Code and Codex installed with npm it finds the native .exe inside the
// package.
func FindBinary(name string) string {
	if p, err := exec.LookPath(name); err == nil && CheckLauncher(p, runtime.GOOS) == nil {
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
			filepath.Join(home, ".codex", "bin"),
			filepath.Join(home, ".npm-global", "bin"),
			filepath.Join(home, ".bun", "bin"),
			filepath.Join(home, ".volta", "bin"),
			filepath.Join(home, ".local", "share", "pnpm"),
			filepath.Join(home, "Library", "pnpm"), "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin"}
	}
	if prefix := os.Getenv("NPM_CONFIG_PREFIX"); filepath.IsAbs(prefix) {
		if runtime.GOOS == "windows" {
			dirs = append(dirs, prefix)
		} else {
			dirs = append(dirs, filepath.Join(prefix, "bin"))
		}
	}
	for _, key := range []string{"PNPM_HOME", "NVM_BIN"} {
		if dir := os.Getenv(key); filepath.IsAbs(dir) {
			dirs = append(dirs, dir)
		}
	}
	ext := ""
	if runtime.GOOS == "windows" {
		dirs = pathDirs(append(dirs, filepath.Join(home, ".bun", "bin"), filepath.Join(os.Getenv("LOCALAPPDATA"), "Volta", "bin"))...)
		ext = ".exe"
	}
	for _, d := range dirs {
		if !filepath.IsAbs(d) {
			continue
		}
		if p, err := exec.LookPath(filepath.Join(d, name+ext)); err == nil && CheckLauncher(p, runtime.GOOS) == nil {
			return p
		}
		if native := npmNative[name]; runtime.GOOS == "windows" && native != nil {
			if p := native(d, runtime.GOARCH); p != "" {
				return p
			}
		}
	}
	return ""
}

// npmNative finds, for a CLI installed with npm on Windows, the native program
// inside the package, given the folder that holds npm's launcher.
var npmNative = map[string]func(npmDir, goarch string) string{"codex": npmNativeCodex, "claude": npmNativeClaude}

// npmNativeClaude finds the native claude.exe that a global `npm install -g
// @anthropic-ai/claude-code` puts under npmDir (the folder holding the
// claude.cmd shim). The package's postinstall copies it from the platform
// package over bin/claude.exe; where install scripts did not run, that file
// is a text placeholder, so it counts only as a Windows program, and the
// platform package's own copy is used.
func npmNativeClaude(npmDir, goarch string) string {
	pkg := "claude-code-win32-x64"
	if goarch == "arm64" {
		pkg = "claude-code-win32-arm64"
	}
	modules := filepath.Join(npmDir, "node_modules", "@anthropic-ai")
	for _, p := range []string{
		filepath.Join(modules, "claude-code", "bin", "claude.exe"),
		filepath.Join(modules, pkg, "claude.exe"),
		filepath.Join(modules, "claude-code", "node_modules", "@anthropic-ai", pkg, "claude.exe"),
	} {
		if isWindowsProgram(p) {
			return p
		}
	}
	return ""
}

// isWindowsProgram reports whether p is a file that starts like a Windows
// program (the "MZ" of a PE file).
func isWindowsProgram(p string) bool {
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	var head [2]byte
	_, err = io.ReadFull(f, head[:])
	return err == nil && string(head[:]) == "MZ"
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
// there is, so the check can explain why it is not used.
func windowsShim(name string) string {
	if runtime.GOOS != "windows" {
		return ""
	}
	for _, d := range pathDirs(filepath.Join(os.Getenv("APPDATA"), "npm")) {
		for _, e := range []string{".cmd", ".bat"} {
			if p := filepath.Join(d, name+e); isFile(p) {
				return p
			}
		}
	}
	return ""
}

// pathDirs is the folders in PATH, then extra, keeping only absolute ones: an
// empty or relative entry ("", ".") would look in the current folder, where a
// downloaded project could plant a program. exec.LookPath skips them too.
func pathDirs(extra ...string) []string {
	var out []string
	for _, d := range append(filepath.SplitList(os.Getenv("PATH")), extra...) {
		if filepath.IsAbs(d) {
			out = append(out, d)
		}
	}
	return out
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
