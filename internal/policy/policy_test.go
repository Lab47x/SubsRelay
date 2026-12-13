package policy

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
)

// layout is a home folder holding AgenticID's data folder, its default
// workspace, and two project folders.
type layout struct {
	home, data, workspace, projA, projB string
}

func newLayout(t *testing.T) layout {
	t.Helper()
	home := RealPath(t.TempDir())
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	l := layout{home: home, data: filepath.Join(home, ".agenticid"), projA: filepath.Join(home, "a"), projB: filepath.Join(home, "b")}
	l.workspace = filepath.Join(l.data, "workspace")
	for _, d := range []string{l.data, l.projA, l.projB} {
		os.MkdirAll(d, 0o700)
	}
	return l
}

func (l layout) policy(folders ...string) (*Policy, config.Profile) {
	cfg := config.Default()
	cfg.Workspace = l.workspace
	prof := cfg.Profiles["readonly"]
	prof.Folders = folders
	cfg.Profiles["readonly"] = prof
	return New(cfg, l.data), prof
}

func kindOf(err error) (Kind, bool) {
	var d *Denied
	if errors.As(err, &d) {
		return d.Kind, true
	}
	return 0, false
}

// TestGrantLongFolder checks that a very long x-agid-cwd is refused at
// once, for new and resumed sessions, without echoing it back.
func TestGrantLongFolder(t *testing.T) {
	l := newLayout(t)
	p, prof := l.policy(l.projA)
	long := "/" + strings.Repeat("a/", 1<<19)
	for _, resumed := range []string{"", l.projA} {
		start := time.Now()
		_, err := p.Grant(prof, long, resumed)
		if k, ok := kindOf(err); !ok || k != Outside || len(err.Error()) > 100 {
			t.Fatalf("resumed %q: %v, want a short Outside denial", resumed, err)
		}
		if d := time.Since(start); d > time.Second {
			t.Fatalf("resumed %q: took %v", resumed, d)
		}
	}
	if _, err := p.Grant(prof, l.projA+"/"+strings.Repeat("x", 100), ""); err == nil {
		t.Fatal("a missing folder under the limit was allowed")
	} else if k, _ := kindOf(err); k == Outside && strings.Contains(err.Error(), "longer than") {
		t.Fatalf("a short folder hit the length limit: %v", err)
	}
}

// TestGrant is the run policy's table: which folder a run gets, and why one
// is refused, for new and resumed sessions.
func TestGrant(t *testing.T) {
	l := newLayout(t)
	link := filepath.Join(t.TempDir(), "link-to-home")
	symlinks := os.Symlink(l.home, link) == nil
	file := filepath.Join(l.projA, "notes.txt")
	os.WriteFile(file, []byte("x"), 0o600)
	os.MkdirAll(filepath.Join(l.projA, "sub"), 0o700)

	cases := []struct {
		name    string
		folders []string
		folder  string // X-Agid-Cwd
		resumed string // the session's folder
		want    string // granted folder, or ""
		kind    Kind   // refusal kind when want is ""
	}{
		{name: "default workspace inside the data folder", want: l.workspace},
		{name: "first profile folder", folders: []string{l.projA, l.projB}, want: l.projA},
		{name: "requested subfolder", folders: []string{l.projA}, folder: filepath.Join(l.projA, "sub"), want: filepath.Join(l.projA, "sub")},
		{name: "second root", folders: []string{l.projA, l.projB}, folder: l.projB, want: l.projB},
		{name: "~ expands", folders: []string{"~/a"}, folder: "~/a/sub", want: filepath.Join(l.projA, "sub")},
		{name: "escape with ..", folders: []string{l.projA}, folder: filepath.Join(l.projA, ".."), kind: Outside},
		{name: "relative folder", folders: []string{l.projA}, folder: "a", kind: Outside},
		{name: "a file", folders: []string{l.projA}, folder: file, kind: NotFolder},
		{name: "missing folder", folders: []string{l.projA}, folder: filepath.Join(l.projA, "nope"), kind: NotFolder},
		{name: "home holds the data folder", folders: []string{l.home}, kind: HoldsData},
		{name: "~ holds the data folder", folders: []string{"~"}, kind: HoldsData},
		{name: "asked for home", folders: []string{l.home}, folder: l.home, kind: HoldsData},
		{name: "the data folder itself", folders: []string{l.data}, folder: l.data, kind: HoldsData},
		{name: "resume keeps its folder", folders: []string{l.projA, l.projB}, resumed: l.projB, want: l.projB},
		{name: "resume, same folder asked", folders: []string{l.projA}, resumed: l.projA, folder: l.projA, want: l.projA},
		{name: "resume, other folder asked", folders: []string{l.projA, l.projB}, resumed: l.projA, folder: l.projB, kind: Moved},
		{name: "resume after the profile narrowed", folders: []string{l.projB}, resumed: l.projA, kind: Revoked},
		{name: "resume after the folder was removed", folders: []string{l.projA}, resumed: filepath.Join(l.projA, "gone"), kind: NotFolder},
	}
	if symlinks {
		cases = append(cases, struct {
			name    string
			folders []string
			folder  string
			resumed string
			want    string
			kind    Kind
		}{name: "symlink to home", folders: []string{link}, kind: HoldsData})
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			pol, prof := l.policy(c.folders...)
			g, err := pol.Grant(prof, c.folder, c.resumed)
			if c.want != "" {
				if err != nil || g.Folder != RealPath(c.want) {
					t.Fatalf("Grant = %q, %v; want %q", g.Folder, err, c.want)
				}
				return
			}
			if k, ok := kindOf(err); !ok || k != c.kind {
				t.Fatalf("Grant = %q, %v; want refusal kind %d", g.Folder, err, c.kind)
			}
		})
	}
}

// TestGrantCarriesProfile checks the grant's tools, sandbox, time limit and
// deny list, and the defaults for an empty profile.
func TestGrantCarriesProfile(t *testing.T) {
	l := newLayout(t)
	pol, prof := l.policy()
	g, err := pol.Grant(prof, "", "")
	if err != nil {
		t.Fatal(err)
	}
	if g.ClaudePermissionMode != "dontAsk" || g.CodexSandbox != "read-only" || g.Timeout != 600*time.Second ||
		!slices.Equal(g.ClaudeTools, prof.ClaudeAllowedTools) {
		t.Fatalf("grant = %+v", g)
	}
	want := config.PrivatePaths(RealPath(l.data))
	if !slices.Equal(g.DenyRead, want) {
		t.Fatalf("DenyRead = %v, want %v", g.DenyRead, want)
	}
	// Only the private files are denied, never a folder holding the run
	// folder: Codex will not start read-only runs inside a denied folder.
	for _, d := range g.DenyRead {
		if Within(g.Folder, d) {
			t.Errorf("deny entry %s covers the run folder %s", d, g.Folder)
		}
	}
	empty, err := pol.Grant(config.Profile{}, "", "")
	if err != nil || empty.ClaudePermissionMode != "dontAsk" || empty.CodexSandbox != "read-only" || len(empty.ClaudeTools) != 0 || empty.Timeout != 0 {
		t.Fatalf("empty profile grant = %+v, %v", empty, err)
	}
}

// TestCheckConfig checks that setup and the server refuse a configuration
// with a folder no run could use, before any run.
func TestCheckConfig(t *testing.T) {
	l := newLayout(t)
	pol, _ := l.policy(l.projA)
	if err := pol.CheckConfig(); err != nil {
		t.Fatalf("good config: %v", err)
	}
	for _, bad := range [][]string{{"~"}, {l.home}, {"projects"}, {l.projA, l.data}} {
		pol, _ := l.policy(bad...)
		err := pol.CheckConfig()
		if err == nil || !strings.Contains(err.Error(), `profile "readonly"`) {
			t.Errorf("folders %q: %v, want a refusal naming the profile", bad, err)
		}
	}
	pol, _ = l.policy()
	pol.cfg.Workspace = l.home
	if err := pol.CheckConfig(); err == nil || !strings.Contains(err.Error(), "workspace") {
		t.Errorf("workspace = home: %v, want a refusal", err)
	}
	if err := pol.CheckFolder("~/a"); err != nil {
		t.Errorf("CheckFolder(~/a) = %v", err)
	}
}

func TestWarnings(t *testing.T) {
	l := newLayout(t)
	pol, _ := l.policy()
	if w := pol.Warnings(); len(w) != 0 {
		t.Fatalf("built-in profiles: %v, want none", w)
	}
	pol.cfg.Profiles["shell"] = config.Profile{Models: []string{"claude-code/*"}, ClaudeAllowedTools: []string{"Read", "Bash(git:*)"}, CodexSandbox: "danger-full-access"}
	pol.cfg.Profiles["full"] = config.Profile{Models: []string{"*"}, CodexSandbox: "danger-full-access"}
	pol.cfg.Profiles["chat"] = config.Profile{Models: []string{"openrouter/*"}, ClaudeAllowedTools: []string{"Bash"}}
	w := strings.Join(pol.Warnings(), "\n")
	if !strings.Contains(w, `profile "shell" lets Claude Code run Bash(git:*)`) || !strings.Contains(w, `profile "full" runs Codex with danger-full-access`) {
		t.Fatalf("warnings:\n%s", w)
	}
	if strings.Contains(w, `"chat"`) || strings.Contains(w, `profile "shell" runs Codex`) {
		t.Fatalf("warned about a provider the profile cannot use:\n%s", w)
	}
}

func TestCommandTool(t *testing.T) {
	for tools, want := range map[string]string{
		"Read,Grep,Glob,WebSearch,WebFetch": "",
		"Read, Bash(git:*)":                 "Bash(git:*)",
		"PowerShell":                        "PowerShell",
		"BashOutput":                        "",
	} {
		var list []string
		for _, t := range strings.Split(tools, ",") {
			list = append(list, strings.TrimSpace(t))
		}
		got, ok := CommandTool(config.Profile{ClaudeAllowedTools: list})
		if got != want || ok != (want != "") {
			t.Errorf("CommandTool(%s) = %q, %v; want %q", tools, got, ok, want)
		}
	}
	for name, prof := range config.DefaultProfiles() {
		if t2, ok := CommandTool(prof); ok {
			t.Errorf("built-in profile %q has command tool %s", name, t2)
		}
	}
}

func TestAllowsModel(t *testing.T) {
	p := config.Profile{Models: []string{"openrouter/*", "claude-code/sonnet"}}
	for id, want := range map[string]bool{"openrouter/x/y": true, "claude-code/sonnet": true, "claude-code": false, "codex": false} {
		if AllowsModel(p, id) != want {
			t.Errorf("AllowsModel(%q) = %v", id, !want)
		}
	}
	if !AllowsModel(config.Profile{Models: []string{"*"}}, "codex/o3") {
		t.Error("* should allow everything")
	}
}

// TestGrantSettingsFolders checks that runs may not read the Agent CLIs'
// settings folders, which hold their sign-ins, apart from the helper
// folders Codex's own commands need, and that no run folder may be one.
func TestGrantSettingsFolders(t *testing.T) {
	l := newLayout(t)
	pol, prof := l.policy()
	g, err := pol.Grant(prof, "", "")
	if err != nil {
		t.Fatal(err)
	}
	settings := filepath.Join(RealPath(l.data), "settings")
	if !slices.Contains(g.DenyRead, settings) {
		t.Errorf("DenyRead %v misses %s", g.DenyRead, settings)
	}
	codex := filepath.Join(settings, "codex")
	for _, d := range []string{"tmp", "skills"} {
		if !slices.Contains(g.AllowRead, filepath.Join(codex, d)) {
			t.Errorf("AllowRead %v misses %s", g.AllowRead, d)
		}
	}
	for _, d := range g.AllowRead {
		if strings.HasSuffix(d, "auth.json") || strings.HasSuffix(d, "shell_snapshots") || d == codex {
			t.Errorf("AllowRead reopens the sign-in or the shell snapshots: %s", d)
		}
	}

	// A settings folder outside the data folder is denied too.
	cfg := config.Default()
	cfg.Workspace = l.workspace
	cfg.Claude.SettingsDir = "~/.claude-agid"
	cfg.Antigravity.SettingsDir = "~/.agy-agid"
	out := New(cfg, l.data)
	g, err = out.Grant(cfg.Profiles["readonly"], "", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{".claude-agid", ".agy-agid"} {
		if !slices.Contains(g.DenyRead, filepath.Join(l.home, d)) {
			t.Errorf("DenyRead %v misses the custom settings folder %s", g.DenyRead, d)
		}
	}

	// So is one elsewhere in the data folder, outside settings/.
	cfg.Codex.SettingsDir = filepath.Join(l.data, "codex-home")
	in := New(cfg, l.data)
	g, err = in.Grant(cfg.Profiles["readonly"], "", "")
	if err != nil {
		t.Fatal(err)
	}
	inData := filepath.Join(RealPath(l.data), "codex-home")
	if !slices.Contains(g.DenyRead, inData) {
		t.Errorf("DenyRead %v misses a settings folder in the data folder outside settings/", g.DenyRead)
	}
	os.MkdirAll(inData, 0o700)
	pol, prof = l.policy(inData)
	pol.cfg.Codex.SettingsDir = inData
	if _, err := pol.Grant(prof, inData, ""); err == nil {
		t.Errorf("run folder %s was allowed", inData)
	} else if k, _ := kindOf(err); k != HoldsData {
		t.Errorf("run folder %s: %v", inData, err)
	}

	// No run folder may be a settings folder, sit inside one, or hold one.
	os.MkdirAll(filepath.Join(settings, "codex"), 0o700)
	os.MkdirAll(filepath.Join(l.home, ".claude-agid", "projects"), 0o700)
	for _, folder := range []string{settings, filepath.Join(settings, "codex"), filepath.Join(l.home, ".claude-agid", "projects")} {
		pol, prof := l.policy(folder)
		pol.cfg.Claude.SettingsDir = "~/.claude-agid"
		if _, err := pol.Grant(prof, folder, ""); err == nil {
			t.Errorf("run folder %s was allowed", folder)
		} else if k, _ := kindOf(err); k != HoldsData {
			t.Errorf("run folder %s: %v", folder, err)
		}
	}
}

// TestRunFolderNotInCLICopies checks that no run folder may be, sit in or
// hold cli/, where SubsRelay's copies of the CLIs live, while the default
// workspace stays allowed.
func TestRunFolderNotInCLICopies(t *testing.T) {
	l := newLayout(t)
	cli := filepath.Join(l.data, "cli")
	version := filepath.Join(cli, "codex", "0.180.0")
	os.MkdirAll(version, 0o700)
	for _, folder := range []string{cli, version} {
		pol, prof := l.policy(folder)
		if _, err := pol.Grant(prof, folder, ""); err == nil {
			t.Errorf("run folder %s was allowed", folder)
		} else if k, _ := kindOf(err); k != HoldsData {
			t.Errorf("run folder %s: %v", folder, err)
		}
	}
	pol, prof := l.policy()
	if _, err := pol.Grant(prof, "", ""); err != nil {
		t.Errorf("the default workspace was refused: %v", err)
	}
}
