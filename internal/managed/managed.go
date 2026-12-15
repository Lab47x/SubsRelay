// Package managed installs and updates SubsRelay's own copies of the Agent
// CLIs, Claude Code and Codex, in the data folder. It downloads the official
// builds from each vendor's release server and checks them before use:
// Claude Code's release manifest must carry Anthropic's signature and the
// binary must match its checksum; the Codex package must match the checksum
// in its release record and in the release's checksum list, as Codex's own
// installer checks it.
//
// Each CLI has a folder with one subfolder per installed version and a
// "current" file naming the version runs use:
//
//	cli/claude-code/2.1.332/claude
//	cli/claude-code/current
//	cli/codex/0.171.0/bin/codex
//	cli/codex/current
//
// A new version is unpacked into a staging folder, checked, renamed into
// place, and only then named in "current", so runs never see a half-installed
// copy. The previous version is kept for runs that started on it.
package managed

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp"

	"github.com/lab47x/agenticid/internal/proc"
)

// The CLIs SubsRelay can install, by provider name.
const (
	Claude = "claude-code"
	Codex  = "codex"
)

// Label is the CLI's name for people.
func Label(cli string) string {
	switch cli {
	case Claude:
		return "Claude Code"
	case Codex:
		return "Codex"
	}
	return cli
}

// Known reports whether cli is one SubsRelay can install.
func Known(cli string) bool { return cli == Claude || cli == Codex }

// versionRe is what a version must look like before it becomes part of a
// URL or a folder name.
var versionRe = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.]+)?$`)

// Copies is the folder that holds the managed copies, cli/ in the data
// folder.
type Copies struct{ Root string }

// Dir is the folder for one CLI's copies.
func (c Copies) Dir(cli string) string { return filepath.Join(c.Root, cli) }

// Version is the version of cli's copy that runs use, or "" when none is
// installed.
func (c Copies) Version(cli string) string {
	b, err := os.ReadFile(filepath.Join(c.Dir(cli), "current"))
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(string(b))
	if !versionRe.MatchString(v) || !isFile(c.program(cli, v)) {
		return ""
	}
	return v
}

// Program is the program to run for cli's copy, or "" when none is
// installed.
func (c Copies) Program(cli string) string {
	if v := c.Version(cli); v != "" {
		return c.program(cli, v)
	}
	return ""
}

func (c Copies) program(cli, version string) string {
	return filepath.Join(c.Dir(cli), version, programPath(cli, runtime.GOOS))
}

// programPath is where a version's folder keeps the program.
func programPath(cli, goos string) string {
	exe := ""
	if goos == "windows" {
		exe = ".exe"
	}
	if cli == Codex {
		return filepath.Join("bin", "codex"+exe)
	}
	return "claude" + exe
}

// Installer downloads, checks and installs copies. New returns one set up
// for the official release servers; tests point the URLs at fakes.
type Installer struct {
	Copies Copies
	Client *http.Client
	// GOOS and GOARCH pick the build. Musl picks Claude Code's musl build on
	// Linux.
	GOOS, GOARCH string
	Musl         bool

	// ClaudeBase is Claude Code's release server; ClaudeKeys are the keys
	// its manifests must be signed with.
	ClaudeBase string
	ClaudeKeys openpgp.EntityList
	// CodexBase is Codex's release server. CodexGitHubAPI and
	// CodexGitHubDownload are the GitHub releases it falls back to, as
	// Codex's own installer does.
	CodexBase           string
	CodexGitHubAPI      string
	CodexGitHubDownload string

	// Say, if set, gets progress lines for people.
	Say func(format string, args ...any)
}

// Official release servers.
const (
	claudeBase          = "https://downloads.claude.ai/claude-code-releases"
	codexBase           = "https://releases.openai.com/codex"
	codexGitHubAPI      = "https://api.github.com/repos/openai/codex"
	codexGitHubDownload = "https://github.com/openai/codex/releases/download"
)

// New returns an Installer for this machine that installs into root (cli/
// in the data folder).
func New(root string) *Installer {
	goarch := runtime.GOARCH
	if runtime.GOOS == "darwin" && goarch == "amd64" && rosetta() {
		goarch = "arm64" // an Intel build of agid on Apple silicon still gets the native CLIs
	}
	return &Installer{
		Copies:              Copies{Root: root},
		Client:              &http.Client{Transport: http.DefaultTransport},
		GOOS:                runtime.GOOS,
		GOARCH:              goarch,
		Musl:                runtime.GOOS == "linux" && musl(),
		ClaudeBase:          claudeBase,
		ClaudeKeys:          claudeKeys(),
		CodexBase:           codexBase,
		CodexGitHubAPI:      codexGitHubAPI,
		CodexGitHubDownload: codexGitHubDownload,
	}
}

func (in *Installer) say(format string, args ...any) {
	if in.Say != nil {
		in.Say(format, args...)
	}
}

// Latest returns the version Install would install for cli: Claude Code's
// stable channel, or Codex's latest release.
func (in *Installer) Latest(ctx context.Context, cli string) (string, error) {
	switch cli {
	case Claude:
		return in.claudeLatest(ctx)
	case Codex:
		rel, err := in.codexRelease(ctx, "")
		if err != nil {
			return "", err
		}
		return rel.version, nil
	}
	return "", fmt.Errorf("SubsRelay cannot install %q; it installs %s and %s", cli, Claude, Codex)
}

// Install installs version of cli ("" for Latest) and makes it the copy runs
// use. It returns the version now in use.
func (in *Installer) Install(ctx context.Context, cli, version string) (string, error) {
	if !Known(cli) {
		return "", fmt.Errorf("SubsRelay cannot install %q; it installs %s and %s", cli, Claude, Codex)
	}
	if version != "" && !versionRe.MatchString(version) {
		return "", fmt.Errorf("%q is not a version number", version)
	}
	if version == "" {
		v, err := in.Latest(ctx, cli)
		if err != nil {
			return "", err
		}
		version = v
	}
	old := in.Copies.Version(cli)
	if old == version {
		return version, nil
	}
	dir := in.Copies.Dir(cli)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	final := filepath.Join(dir, version)
	if !isFile(filepath.Join(final, programPath(cli, in.GOOS))) {
		stage, err := os.MkdirTemp(dir, ".staging-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(stage)
		switch cli {
		case Claude:
			err = in.fetchClaude(ctx, version, stage)
		case Codex:
			err = in.fetchCodex(ctx, version, stage)
		}
		if err != nil {
			return "", fmt.Errorf("%s %s: %w", Label(cli), version, err)
		}
		if err := in.checkRuns(ctx, filepath.Join(stage, programPath(cli, in.GOOS)), version); err != nil {
			return "", fmt.Errorf("%s %s: %w", Label(cli), version, err)
		}
		// Another install of the same version may have finished meanwhile;
		// its copy passed the same checks.
		if !isFile(filepath.Join(final, programPath(cli, in.GOOS))) {
			_ = os.RemoveAll(final) // an incomplete folder left by hand
			if err := os.Rename(stage, final); err != nil {
				return "", err
			}
		}
	}
	if err := writeAtomic(filepath.Join(dir, "current"), []byte(version+"\n")); err != nil {
		return "", err
	}
	in.prune(cli, version, old)
	return version, nil
}

// Update installs the latest version of cli when a copy is installed and an
// older one is in use. It returns the versions before and after; they are
// equal when there was nothing to do, and both "" when no copy is installed.
func (in *Installer) Update(ctx context.Context, cli string) (from, to string, err error) {
	from = in.Copies.Version(cli)
	if from == "" {
		return "", "", nil
	}
	latest, err := in.Latest(ctx, cli)
	if err != nil {
		return from, from, err
	}
	if !Less(from, latest) {
		return from, from, nil
	}
	to, err = in.Install(ctx, cli, latest)
	if err != nil {
		return from, from, err
	}
	return from, to, nil
}

// Remove deletes cli's copies.
func (in *Installer) Remove(cli string) error {
	if !Known(cli) {
		return fmt.Errorf("unknown CLI %q", cli)
	}
	return os.RemoveAll(in.Copies.Dir(cli))
}

// prune removes versions other than the one in use and the one before it,
// which runs that started earlier may still be using. A folder that cannot
// be removed (a running program on Windows) is left for next time.
func (in *Installer) prune(cli, current, previous string) {
	entries, err := os.ReadDir(in.Copies.Dir(cli))
	if err != nil {
		return
	}
	for _, e := range entries {
		n := e.Name()
		if !e.IsDir() || n == current || n == previous || !versionRe.MatchString(n) {
			continue
		}
		_ = os.RemoveAll(filepath.Join(in.Copies.Dir(cli), n))
	}
}

// checkRuns runs the new program with --version and makes sure it reports
// version, so a build for the wrong machine never becomes current.
func (in *Installer) checkRuns(ctx context.Context, program, version string) error {
	if in.GOOS != runtime.GOOS {
		return nil // a test installing another OS's build
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := proc.Prepare(exec.CommandContext(ctx, program, "--version"))
	// No auto-update and no settings folder of the user's: --version only.
	cmd.Env = append(os.Environ(), "DISABLE_AUTOUPDATER=1", "DISABLE_UPDATES=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("the downloaded program does not run on this machine: %v: %s", err, firstLine(string(out)))
	}
	if got := ParseVersion(string(out)); got != version {
		return fmt.Errorf("the downloaded program reports version %q, not %s", got, version)
	}
	return nil
}

// ParseVersion returns the first dotted number in a --version line, such as
// "0.171.0" from "codex-cli 0.171.0" or "2.1.332" from "2.1.332 (Claude
// Code)".
func ParseVersion(out string) string {
	for _, f := range strings.Fields(firstLine(out)) {
		if f[0] >= '0' && f[0] <= '9' && strings.Contains(f, ".") {
			return f
		}
	}
	return ""
}

// Less compares dotted numeric versions; a pre-release suffix such as
// "-alpha.1" is ignored.
func Less(a, b string) bool {
	pa, pb := versionParts(a), versionParts(b)
	for i := range pa {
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
		out[i], _ = strconv.Atoi(p)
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

func isFile(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.Mode().IsRegular()
}

// writeAtomic replaces path with data in one step.
func writeAtomic(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o644); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// musl reports whether this Linux uses the musl C library (Alpine), which
// needs Claude Code's musl build.
func musl() bool {
	for _, pat := range []string{"/lib/libc.musl-*.so.1", "/lib/ld-musl-*.so.1"} {
		if m, _ := filepath.Glob(pat); len(m) > 0 {
			return true
		}
	}
	return false
}

// rosetta reports whether this Intel program runs under Rosetta on Apple
// silicon.
func rosetta() bool {
	out, err := exec.Command("sysctl", "-n", "sysctl.proc_translated").Output()
	return err == nil && strings.TrimSpace(string(out)) == "1"
}

var errUnsupported = errors.New("no official build for this machine")
