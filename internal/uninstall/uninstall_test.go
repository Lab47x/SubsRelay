package uninstall

import (
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

// fixture is a data folder and an installed program in a temporary home.
type fixture struct {
	home, data, bin, prog string
	calls                 []string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	f := &fixture{home: home, data: filepath.Join(home, ".agenticid"), bin: filepath.Join(home, ".local", "bin")}
	f.prog = filepath.Join(f.bin, "agid")
	for _, p := range []string{"config.toml", "secret", "state.db", "settings/claude-code/.credentials.json", "cli/codex/current",
		"account/machine.json", "logs/agid.log", "workspace/notes.txt", "update.json"} {
		write(t, filepath.Join(f.data, p))
	}
	write(t, f.prog)
	return f
}

func write(t *testing.T, p string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

func (f *fixture) uninstaller() *Uninstaller {
	return &Uninstaller{Program: f.prog, DataDir: f.data, DefaultData: true, Workspace: filepath.Join(f.data, "workspace"), GOOS: "linux",
		Service: true, Shortcut: filepath.Join(f.home, "shortcut"), Linked: true,
		RemoveService: func(stop bool) error {
			f.calls = append(f.calls, map[bool]string{true: "service stop", false: "service keep running"}[stop])
			return nil
		},
		RemoveShortcut: func() error { f.calls = append(f.calls, "shortcut"); return nil },
		Unlink: func(context.Context) (bool, error) {
			f.calls = append(f.calls, "unlink")
			return true, nil
		},
	}
}

func TestEverything(t *testing.T) {
	f := newFixture(t)
	u := f.uninstaller()
	r := u.Detach(context.Background(), Everything, false)
	if want := []string{"service stop", "shortcut", "unlink"}; !slices.Equal(f.calls, want) {
		t.Fatalf("Detach called %v, want %v", f.calls, want)
	}
	r2 := u.RemoveFiles(Everything, os.Getpid())
	if r.Failed() || r2.Failed() {
		t.Fatalf("failed: %+v %+v", r, r2)
	}
	if exists(f.data) || exists(f.prog) {
		t.Fatal("data folder or program still there")
	}
	if !exists(f.bin) {
		t.Fatal("removed the program's folder, which other programs use outside Windows")
	}
}

func TestProgramOnly(t *testing.T) {
	f := newFixture(t)
	u := f.uninstaller()
	u.Detach(context.Background(), ProgramOnly, false)
	if want := []string{"service stop", "shortcut"}; !slices.Equal(f.calls, want) {
		t.Fatalf("Detach called %v, want %v (no unlink)", f.calls, want)
	}
	if r := u.RemoveFiles(ProgramOnly, os.Getpid()); r.Failed() {
		t.Fatalf("failed: %+v", r)
	}
	if exists(f.prog) {
		t.Fatal("program still there")
	}
	for _, p := range []string{"config.toml", "state.db", "settings/claude-code/.credentials.json", "account/machine.json", "workspace/notes.txt"} {
		if !exists(filepath.Join(f.data, p)) {
			t.Fatalf("removed %s, which the program-only uninstall keeps", p)
		}
	}
}

// TestDashboardKeepsRunning checks the dashboard's Detach, which runs inside
// the background SubsRelay: it must not stop that SubsRelay.
func TestDashboardKeepsRunning(t *testing.T) {
	f := newFixture(t)
	u := f.uninstaller()
	r := u.Detach(context.Background(), Everything, true)
	if f.calls[0] != "service keep running" || !strings.Contains(r.Steps[0].What, "starting at login") {
		t.Fatalf("calls %v, steps %+v", f.calls, r.Steps)
	}
}

// TestUnlinkOffline goes on when the account service can't be reached, and
// says to remove the computer in the portal.
func TestUnlinkOffline(t *testing.T) {
	f := newFixture(t)
	u := f.uninstaller()
	u.Unlink = func(context.Context) (bool, error) { return false, nil }
	r := u.Detach(context.Background(), Everything, false)
	if r.Failed() || !slices.ContainsFunc(r.Steps, func(s Step) bool { return strings.Contains(s.What, "portal") }) {
		t.Fatalf("steps %+v", r.Steps)
	}
	u.Unlink = func(context.Context) (bool, error) { return false, errors.New("boom") }
	if r := u.Detach(context.Background(), Everything, false); !r.Failed() {
		t.Fatalf("an unlink error isn't reported: %+v", r.Steps)
	}
}

// TestChosenDataFolder: a data folder set with AGID_HOME may hold other
// things. Only SubsRelay's files go, and the folder stays while others remain.
func TestChosenDataFolder(t *testing.T) {
	f := newFixture(t)
	mine := filepath.Join(f.data, "my-notes.txt")
	write(t, mine)
	u := f.uninstaller()
	u.DefaultData = false
	r := u.RemoveFiles(Everything, os.Getpid())
	if !exists(mine) {
		t.Fatal("deleted a file SubsRelay didn't make")
	}
	for _, p := range []string{"config.toml", "secret", "state.db", "settings", "cli", "account", "logs", "workspace", "update.json"} {
		if exists(filepath.Join(f.data, p)) {
			t.Fatalf("%s still there", p)
		}
	}
	if !r.Failed() || !strings.Contains(r.Steps[0].Err, "other files") {
		t.Fatalf("doesn't say why the folder stays: %+v", r.Steps)
	}
	os.Remove(mine)
	write(t, filepath.Join(f.data, "config.toml"))
	if r := u.RemoveFiles(Everything, os.Getpid()); r.Failed() || exists(f.data) {
		t.Fatalf("an emptied folder stays: %+v", r.Steps)
	}
}

// TestWorkspaceIsChosenDataFolder keeps the user's files when the working
// folder is the folder chosen with AGID_HOME: only SubsRelay's files go.
func TestWorkspaceIsChosenDataFolder(t *testing.T) {
	f := newFixture(t)
	mine := filepath.Join(f.data, "my-notes.txt")
	write(t, mine)
	u := f.uninstaller()
	u.DefaultData = false
	u.Workspace = f.data + string(filepath.Separator)
	s := u.Summary(Everything)
	if !slices.ContainsFunc(s.Keeps, func(k string) bool { return strings.Contains(k, "working folder "+u.Workspace) }) ||
		slices.ContainsFunc(s.Removes, func(k string) bool { return strings.Contains(k, "the working folder") }) {
		t.Fatalf("summary says the working folder goes: %+v", s)
	}
	r := u.RemoveFiles(Everything, os.Getpid())
	if !exists(mine) {
		t.Fatal("deleted a file SubsRelay didn't make")
	}
	if exists(filepath.Join(f.data, "config.toml")) {
		t.Fatal("SubsRelay's own files stayed")
	}
	if !r.Failed() || !strings.Contains(r.Steps[0].Err, "other files") {
		t.Fatalf("doesn't say why the folder stays: %+v", r.Steps)
	}

	// In the default data folder, which is SubsRelay's, it all goes and the
	// summary says so.
	write(t, filepath.Join(f.data, "config.toml"))
	u.DefaultData = true
	if s := u.Summary(Everything); !slices.ContainsFunc(s.Removes, func(k string) bool { return strings.Contains(k, "the working folder") }) {
		t.Fatalf("summary doesn't say the working folder goes: %+v", s)
	}
	if r := u.RemoveFiles(Everything, os.Getpid()); r.Failed() || exists(f.data) {
		t.Fatalf("default data folder stays: %+v", r.Steps)
	}
}

// TestWorkspaceOutside keeps a working folder outside the data folder: it is
// the user's own.
func TestWorkspaceOutside(t *testing.T) {
	f := newFixture(t)
	ws := filepath.Join(f.home, "projects")
	write(t, filepath.Join(ws, "main.go"))
	u := f.uninstaller()
	u.Workspace = ws
	u.RemoveFiles(Everything, os.Getpid())
	if !exists(filepath.Join(ws, "main.go")) {
		t.Fatal("deleted the user's working folder")
	}
	s := u.Summary(Everything)
	if !slices.ContainsFunc(s.Keeps, func(k string) bool { return strings.Contains(k, ws) }) {
		t.Fatalf("summary doesn't say the working folder stays: %+v", s)
	}
}

// TestRefusesHome won't delete a data folder that holds the home folder.
func TestRefusesHome(t *testing.T) {
	f := newFixture(t)
	u := f.uninstaller()
	for _, dir := range []string{f.home, filepath.Dir(f.home), "/"} {
		u.DataDir = dir
		files, dirs, err := u.removeData()
		if err == nil || len(files)+len(dirs) > 0 {
			t.Fatalf("%s: removeData = %v %v %v", dir, files, dirs, err)
		}
	}
	if !exists(f.prog) || !exists(filepath.Join(f.data, "config.toml")) {
		t.Fatal("deleted files anyway")
	}
}

// TestWindowsLater hands a program that is running, and files in use, to
// the helper that deletes them after SubsRelay exits, together with the
// program's folder when nothing else is in it.
func TestWindowsLater(t *testing.T) {
	f := newFixture(t)
	u := f.uninstaller()
	u.GOOS = "windows"
	u.PathEntry = f.bin
	write(t, f.prog+".old-1234abcd")
	// A file in use can't be deleted on Windows; here a folder that can't be
	// written stands in for one.
	locked := filepath.Join(f.data, "logs")
	if err := os.Chmod(locked, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(locked, 0o700)
	if os.Geteuid() == 0 {
		t.Skip("root can delete anything, so nothing stays in use")
	}
	var gotFiles, gotDirs []string
	u.RemoveLater = func(pid int, files, dirs []string) error {
		gotFiles, gotDirs = files, dirs
		return nil
	}
	// The running program, too, stands in: make its folder read-only.
	if err := os.Chmod(f.bin, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(f.bin, 0o700)
	// Windows ignores a folder's read-only mode, so there the files are held
	// open instead, as a running program and its log are.
	for _, p := range []string{f.prog, f.prog + ".old-1234abcd", filepath.Join(locked, "agid.log")} {
		hold(t, p)
	}
	r := u.RemoveFiles(Everything, 42)
	if r.Failed() {
		t.Fatalf("failed: %+v", r.Steps)
	}
	if !slices.Contains(gotFiles, f.prog) || !slices.Contains(gotFiles, f.prog+".old-1234abcd") ||
		!slices.Contains(gotFiles, filepath.Join(locked, "agid.log")) {
		t.Fatalf("later files %v", gotFiles)
	}
	if want := []string{locked, f.data, f.bin}; !slices.Equal(gotDirs, want) {
		t.Fatalf("later folders %v, want %v (deepest first)", gotDirs, want)
	}
	if !slices.ContainsFunc(r.Steps, func(s Step) bool { return s.Later && strings.Contains(s.What, "agid program") }) {
		t.Fatalf("steps %+v", r.Steps)
	}
}

func TestBinDirEmptyAfter(t *testing.T) {
	f := newFixture(t)
	u := f.uninstaller()
	u.GOOS, u.PathEntry = "windows", f.bin
	if !u.binDirEmptyAfter() {
		t.Fatal("only agid in it")
	}
	if s := u.Summary(Everything); !slices.ContainsFunc(s.Removes, func(r string) bool { return strings.Contains(r, "PATH") }) {
		t.Fatalf("summary: %+v", s)
	}
	write(t, filepath.Join(f.bin, "claude.exe"))
	if u.binDirEmptyAfter() {
		t.Fatal("claude.exe is in it too")
	}
}

func TestSummary(t *testing.T) {
	f := newFixture(t)
	u := f.uninstaller()
	all, prog := u.Summary(Everything), u.Summary(ProgramOnly)
	has := func(list []string, s string) bool {
		return slices.ContainsFunc(list, func(l string) bool { return strings.Contains(l, s) })
	}
	if !has(all.Removes, f.data) || !has(all.Removes, "account") || !has(all.Removes, "working folder") || !has(all.Removes, f.prog) {
		t.Fatalf("everything: %+v", all)
	}
	if has(prog.Removes, f.data) || has(prog.Removes, "account") || !has(prog.Keeps, f.data) || !has(prog.Keeps, "account") || !has(prog.Removes, f.prog) {
		t.Fatalf("program only: %+v", prog)
	}
}

func TestParseMode(t *testing.T) {
	for _, s := range []string{"everything", "program"} {
		if m, err := ParseMode(s); err != nil || string(m) != s {
			t.Fatalf("%s: %v %v", s, m, err)
		}
	}
	if _, err := ParseMode("all"); err == nil {
		t.Fatal("accepted an unknown mode")
	}
}

func TestWithoutDir(t *testing.T) {
	expand := func(s string) string { return strings.ReplaceAll(s, "%USERPROFILE%", `C:\Users\Abu`) }
	path := `C:\Windows;%USERPROFILE%\.local\bin\;C:\Tools;c:\users\abu\.LOCAL\bin`
	got, changed := withoutDir(path, `C:\Users\Abu\.local\bin`, expand)
	if !changed || got != `C:\Windows;C:\Tools` {
		t.Fatalf("got %q %v", got, changed)
	}
	if _, changed := withoutDir(`C:\Windows;C:\Tools`, `C:\Users\Abu\.local\bin`, expand); changed {
		t.Fatal("changed a PATH without the folder")
	}
}

func TestLaterScript(t *testing.T) {
	s := laterScript(4242, []string{`C:\Users\O'Neil\.local\bin\agid.exe`}, []string{`C:\Users\O'Neil\.agenticid`})
	for _, want := range []string{"Wait-Process -Id 4242", `@('C:\Users\O''Neil\.local\bin\agid.exe')`, `@('C:\Users\O''Neil\.agenticid')`} {
		if !strings.Contains(s, want) {
			t.Fatalf("script lacks %q:\n%s", want, s)
		}
	}
	// PowerShell takes ' ‘ ’ ‚ ‛ all as single quotes: each is doubled, so no
	// path can end its string and add a command.
	for _, q := range []string{"'", "\u2018", "\u2019", "\u201A", "\u201B"} {
		p := `C:\Users\a` + q + `b'; Remove-Item -Recurse C:\ #`
		s := laterScript(1, []string{p}, nil)
		want := "@('" + `C:\Users\a` + q + q + `b''; Remove-Item -Recurse C:\ #` + "')"
		if !strings.Contains(s, want) {
			t.Fatalf("quote %q: script lacks %s:\n%s", q, want, s)
		}
		if got := psUnquote(t, s, "$files = "); got != p {
			t.Fatalf("quote %q: PowerShell would read %q, want %q", q, got, p)
		}
	}
	if strings.Contains(laterScript(1, nil, nil), "-Recurse") {
		t.Fatal("the helper must not delete folders with what they hold")
	}
	b, err := base64.StdEncoding.DecodeString(encodedCommand("é;"))
	if err != nil || len(b) != 4 {
		t.Fatalf("%v % x", err, b)
	}
	u := []uint16{binary.LittleEndian.Uint16(b), binary.LittleEndian.Uint16(b[2:])}
	if string(utf16.Decode(u)) != "é;" {
		t.Fatalf("decoded %q", string(utf16.Decode(u)))
	}
}

// psUnquote reads the first single-quoted string after prefix in script as
// PowerShell's tokenizer does: any of its five single quotes ends the
// string, unless another follows, which stands for one.
func psUnquote(t *testing.T, script, prefix string) string {
	t.Helper()
	isQuote := func(r rune) bool { return strings.ContainsRune("'\u2018\u2019\u201A\u201B", r) }
	i := strings.Index(script, prefix)
	if i < 0 {
		t.Fatalf("no %q in script", prefix)
	}
	rs := []rune(script[i+len(prefix):])
	for len(rs) > 0 && !isQuote(rs[0]) {
		rs = rs[1:]
	}
	var out []rune
	for j := 1; j < len(rs); j++ {
		if isQuote(rs[j]) {
			if j+1 < len(rs) && isQuote(rs[j+1]) {
				j++
				out = append(out, rs[j])
				continue
			}
			return string(out)
		}
		out = append(out, rs[j])
	}
	t.Fatal("unterminated string")
	return ""
}
