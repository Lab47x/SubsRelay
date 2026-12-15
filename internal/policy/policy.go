// Package policy is AgenticID's run policy: the one place that decides which
// folder an agent run may use and what it may do there.
//
// Setup, `agid doctor`, the server and the provider adapters all ask this
// package; none of them works out folder rules on its own. The adapters only
// translate a Grant into command-line flags.
package policy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/config"
)

// Grant is what one agent run may do.
type Grant struct {
	// Folder is the run folder, absolute with symlinks resolved.
	Folder string

	ClaudePermissionMode string
	ClaudeTools          []string
	CodexSandbox         string

	// DenyRead lists AgenticID's private files, including the Agent CLIs'
	// own settings folders with their sign-ins. Codex enforces it through a
	// permissions profile; Claude Code's file tools cannot reach it because a
	// run folder never contains the data folder. See Warnings for the
	// settings that give this up.
	DenyRead []string
	// AllowRead reopens folders inside DenyRead that Codex's own commands
	// need: the helper programs and shell snapshots Codex keeps in its
	// settings folder.
	AllowRead []string

	// Timeout ends the run; zero means no limit.
	Timeout time.Duration
}

// Kind says why a run was refused.
type Kind int

const (
	// Outside: the folder is not inside the profile's folders, or is not
	// an absolute path.
	Outside Kind = iota
	// NotFolder: the folder does not exist or is a file.
	NotFolder
	// HoldsData: the folder is AgenticID's data folder or contains it.
	HoldsData
	// Moved: a resumed session was asked to run in another folder.
	Moved
	// Revoked: a resumed session's folder is no longer allowed by the
	// key's profile.
	Revoked
)

// Denied is a refused run.
type Denied struct {
	Kind    Kind
	Message string
}

func (d *Denied) Error() string { return d.Message }

func deny(k Kind, format string, a ...any) *Denied {
	return &Denied{Kind: k, Message: fmt.Sprintf(format, a...)}
}

// Policy decides what agent runs may touch, for one configuration.
type Policy struct {
	mu      sync.RWMutex // guards cfg.Workspace, which the dashboard can change while runs start
	cfg     *config.Config
	dataDir string // AgenticID's data folder, symlinks resolved
}

// New returns the run policy for cfg, with AgenticID's data folder at
// dataDir (usually config.Home()). The policy reads cfg on every call, so
// later changes to it apply.
func New(cfg *config.Config, dataDir string) *Policy {
	return &Policy{cfg: cfg, dataDir: RealPath(dataDir)}
}

// CheckFolder reports whether dir may be used as a run folder at all: it
// must be absolute (after ~ expansion) and must not be or contain the data
// folder. Setup uses it to check the working folder as it is typed.
func (p *Policy) CheckFolder(dir string) error {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return errors.New("a folder is required")
	}
	exp := ExpandHome(dir)
	if !filepath.IsAbs(exp) {
		return fmt.Errorf("folder %q is not an absolute path; use a full path or one starting with ~/", dir)
	}
	return p.checkData(exp)
}

// Workspace is the working folder: where runs go when a key's profile names
// no folders.
func (p *Policy) Workspace() string {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.cfg.Workspace
}

// SetWorkspace checks dir as CheckFolder does and makes it the working
// folder for runs that start from now on. It returns the folder as stored:
// absolute, with ~ expanded.
func (p *Policy) SetWorkspace(dir string) (string, error) {
	if err := p.CheckFolder(dir); err != nil {
		return "", err
	}
	dir = CleanFolder(dir)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cfg.Workspace = dir
	return dir, nil
}

// CleanFolder is a folder as SubsRelay stores it: ~ expanded, cleaned.
func CleanFolder(dir string) string { return filepath.Clean(ExpandHome(strings.TrimSpace(dir))) }

// CheckConfig checks the workspace and every profile's folders, so a bad
// folder is reported when the server starts or setup saves, not on a run.
func (p *Policy) CheckConfig() error {
	var errs []error
	if err := p.CheckFolder(p.Workspace()); err != nil {
		errs = append(errs, fmt.Errorf("workspace: %w", err))
	}
	for _, name := range sortedNames(p.cfg.Profiles) {
		for _, f := range p.cfg.Profiles[name].Folders {
			if err := p.CheckFolder(f); err != nil {
				errs = append(errs, fmt.Errorf("profile %q: %w", name, err))
			}
		}
	}
	return errors.Join(errs...)
}

// Warnings lists profiles whose settings give up the protection of
// AgenticID's private files, so `agid doctor` and the server can say so.
func (p *Policy) Warnings() []string {
	var out []string
	for _, name := range sortedNames(p.cfg.Profiles) {
		prof := p.cfg.Profiles[name]
		if mayUse(prof, "claude-code") {
			if t, ok := CommandTool(prof); ok {
				out = append(out, fmt.Sprintf("profile %q lets Claude Code run %s, which can read files outside the run folder, including SubsRelay's private files", name, t))
			}
		}
		if mayUse(prof, "codex") && prof.CodexSandbox == "danger-full-access" {
			out = append(out, fmt.Sprintf("profile %q runs Codex with danger-full-access, so SubsRelay cannot deny it its private files", name))
		}
	}
	return out
}

// maxFolderBytes is the longest folder a client may ask for. Resolving a
// path that does not exist takes time that grows with the square of its
// length, so longer ones are refused before any work is done.
const maxFolderBytes = 4096

// Grant decides what one run may do. folder is the folder the client asked
// for (X-Agid-Cwd), or empty for the profile's first folder. resumed is the
// folder of the session being resumed, or empty for a new session: a resumed
// session keeps its folder, which is checked again against the profile as it
// is now.
func (p *Policy) Grant(prof config.Profile, folder, resumed string) (Grant, error) {
	if len(folder) > maxFolderBytes {
		return Grant{}, deny(Outside, "x-agid-cwd is longer than %d bytes", maxFolderBytes)
	}
	roots := p.roots(prof)
	var dir string
	switch {
	case resumed != "":
		dir = RealPath(resumed)
		if folder != "" && p.resolve(folder) != dir {
			return Grant{}, deny(Moved, "this session runs in %s; leave out x-agid-cwd, or start a new session with `x-agid-new-session: true` to use another folder", dir)
		}
		if !insideAny(dir, roots) {
			return Grant{}, deny(Revoked, "This session's folder %s is no longer allowed by the key's profile; start a new session with `x-agid-new-session: true`.", dir)
		}
		if !isDir(dir) {
			return Grant{}, deny(NotFolder, "this session's folder %s no longer exists; start a new session with `x-agid-new-session: true`", dir)
		}
	case folder == "":
		first := ExpandHome(roots[0])
		if !filepath.IsAbs(first) {
			return Grant{}, deny(Outside, "the profile's folder %q is not an absolute path; fix it in config.toml", roots[0])
		}
		if err := p.checkData(first); err != nil {
			return Grant{}, err
		}
		if err := os.MkdirAll(first, 0o700); err != nil {
			return Grant{}, deny(NotFolder, "cannot create workspace %s: %v", first, err)
		}
		dir = RealPath(first)
	default:
		if !filepath.IsAbs(ExpandHome(folder)) {
			return Grant{}, deny(Outside, "x-agid-cwd %q is not an absolute path", folder)
		}
		dir = p.resolve(folder)
		if !insideAny(dir, roots) {
			return Grant{}, deny(Outside, "x-agid-cwd %q is outside the folders this key's profile allows", folder)
		}
		if !isDir(dir) {
			return Grant{}, deny(NotFolder, "x-agid-cwd %q is not a folder", folder)
		}
	}
	if err := p.checkData(dir); err != nil {
		return Grant{}, err
	}
	mode := prof.ClaudePermissionMode
	if mode == "" {
		mode = "dontAsk"
	}
	sandbox := prof.CodexSandbox
	if sandbox == "" {
		sandbox = "read-only"
	}
	return Grant{
		Folder:               dir,
		ClaudePermissionMode: mode,
		ClaudeTools:          append([]string(nil), prof.ClaudeAllowedTools...),
		CodexSandbox:         sandbox,
		DenyRead:             p.private(),
		AllowRead:            p.codexHelpers(),
		Timeout:              time.Duration(prof.TimeoutSeconds) * time.Second,
	}, nil
}

// private lists what runs may not read: AgenticID's private files, and the
// Agent CLIs' settings folders when config.toml puts them outside the data
// folder.
func (p *Policy) private() []string {
	out := config.PrivatePaths(p.dataDir)
	// settings/ is already on the list; a custom folder anywhere else, even
	// elsewhere in the data folder, is added.
	root := RealPath(config.SettingsRoot(p.dataDir))
	for _, d := range []string{p.cfg.ClaudeSettingsDir(), p.cfg.CodexSettingsDir(), p.cfg.AntigravitySettingsDir()} {
		if d = RealPath(d); !Within(d, root) {
			out = append(out, d)
		}
	}
	return out
}

// codexHelpers are the folders in Codex's settings folder that its sandboxed
// commands read: the helper programs Codex links there and its skills.
// Everything else there, such as auth.json, the history of other Runs and
// shell snapshots (which can hold the run's environment; runs turn them
// off), stays denied.
func (p *Policy) codexHelpers() []string {
	dir := RealPath(p.cfg.CodexSettingsDir())
	return []string{filepath.Join(dir, "tmp"), filepath.Join(dir, "skills")}
}

// AllowsModel reports whether a profile may use a model id. Profile entries
// may end in "*" as a prefix match; "*" alone allows every model.
func AllowsModel(prof config.Profile, id string) bool {
	for _, pat := range prof.Models {
		if pat == "*" || pat == id {
			return true
		}
		if pre, ok := strings.CutSuffix(pat, "*"); ok && strings.HasPrefix(id, pre) {
			return true
		}
	}
	return false
}

// roots are the folders a profile's runs may use: its own, or the workspace.
func (p *Policy) roots(prof config.Profile) []string {
	if len(prof.Folders) > 0 {
		return prof.Folders
	}
	return []string{p.Workspace()}
}

func (p *Policy) resolve(folder string) string { return RealPath(ExpandHome(folder)) }

func (p *Policy) checkData(dir string) error {
	real := RealPath(dir)
	if p.dataDir != "" && Within(p.dataDir, real) {
		return deny(HoldsData, "folder %s contains SubsRelay's data folder %s, which holds its secrets; use a folder that does not contain it", dir, p.dataDir)
	}
	for _, priv := range p.private() {
		if Within(real, RealPath(priv)) || Within(RealPath(priv), real) {
			return deny(HoldsData, "folder %s is or holds %s, where SubsRelay keeps secrets or sign-ins; use another folder", dir, priv)
		}
	}
	// SubsRelay's copies of the CLIs are not secret, so runs may read them,
	// but a run that could write there could replace the program every
	// later Run starts.
	if p.dataDir != "" {
		cli := RealPath(config.CLIRoot(p.dataDir))
		if Within(real, cli) || Within(cli, real) {
			return deny(HoldsData, "folder %s is or holds %s, where SubsRelay keeps the programs every Run starts; use another folder", dir, cli)
		}
	}
	return nil
}

func insideAny(dir string, roots []string) bool {
	for _, r := range roots {
		exp := ExpandHome(r)
		if filepath.IsAbs(exp) && Within(dir, RealPath(exp)) {
			return true
		}
	}
	return false
}

// mayUse reports whether some model of a provider could match the profile.
func mayUse(prof config.Profile, provider string) bool {
	for _, pat := range prof.Models {
		pre, wild := strings.CutSuffix(pat, "*")
		if pat == provider || strings.HasPrefix(pat, provider+"/") || (wild && strings.HasPrefix(provider, pre)) {
			return true
		}
	}
	return false
}

// CommandTool returns the first Claude Code tool in the profile that runs
// commands, such as "Bash" or "Bash(git:*)". A command can read files
// outside the run folder, so a profile with one is not kept off the disk.
func CommandTool(prof config.Profile) (string, bool) {
	for _, t := range prof.ClaudeAllowedTools {
		if isCommandTool(t) {
			return t, true
		}
	}
	return "", false
}

// isCommandTool reports whether a Claude Code tool name, such as "Bash" or
// "Bash(git:*)", runs commands.
func isCommandTool(tool string) bool {
	base, _, _ := strings.Cut(strings.TrimSpace(tool), "(")
	switch base {
	case "Bash", "PowerShell":
		return true
	}
	return false
}

func sortedNames(m map[string]config.Profile) []string {
	out := make([]string, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

func isDir(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

// ExpandHome replaces a leading ~ (alone, or followed by a path separator)
// with the user's home folder. Other paths are returned unchanged.
func ExpandHome(p string) string { return config.ExpandHome(p) }

// RealPath returns p made absolute, with symlinks resolved. When p does not
// exist yet, its nearest existing parent is resolved and the rest kept, so a
// folder and the folders it will hold compare correctly.
func RealPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	rest := ""
	for {
		if real, err := filepath.EvalSymlinks(p); err == nil {
			return filepath.Join(real, rest)
		}
		parent := filepath.Dir(p)
		if parent == p {
			return filepath.Join(p, rest)
		}
		rest = filepath.Join(filepath.Base(p), rest)
		p = parent
	}
}

// Within reports whether path is dir or lies inside it.
func Within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
