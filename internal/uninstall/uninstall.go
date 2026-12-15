// Package uninstall removes SubsRelay from a computer, for `agid uninstall`
// and the dashboard's Uninstall. It removes either everything SubsRelay put
// there, or only the program, keeping the data folder (settings, API keys,
// sign-ins, usage) and the account link for a later install to pick up.
//
// It works in two phases, so that the dashboard can take the first while
// SubsRelay still answers and the second once it has stopped:
//
//  1. Detach: stop running in the background and starting at login, remove
//     the dashboard shortcut, unlink the account, and on Windows take the
//     program's folder off the PATH.
//  2. RemoveFiles: the data folder and the program itself. On Windows a
//     running program, and files a program still has open, can't be deleted:
//     a hidden helper deletes them once this program has exited.
package uninstall

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/lab47x/agenticid/internal/config"
)

// Mode is how much is removed.
type Mode string

const (
	// Everything removes the program, the background service, the data
	// folder and the account link.
	Everything Mode = "everything"
	// ProgramOnly removes the program and the background service, and keeps
	// the data folder and the account link.
	ProgramOnly Mode = "program"
)

// ParseMode reads a mode as the dashboard sends it.
func ParseMode(s string) (Mode, error) {
	switch m := Mode(s); m {
	case Everything, ProgramOnly:
		return m, nil
	}
	return "", fmt.Errorf("unknown uninstall mode %q: use %q or %q", s, Everything, ProgramOnly)
}

// Uninstaller is what there is to remove on this computer, and how. The
// command line and the dashboard fill it in; tests replace the hooks.
type Uninstaller struct {
	Program string // this program, as installed
	DataDir string // the data folder
	// DefaultData is set when the data folder is SubsRelay's own default,
	// ~/.agenticid, which is removed whole. A folder chosen with AGID_HOME
	// could hold other things, so only what SubsRelay keeps there is removed,
	// and the folder only once it is empty.
	DefaultData bool
	Workspace   string // the working folder in config.toml, or ""
	GOOS        string

	Service   bool   // SubsRelay is set up to run in the background
	Shortcut  string // the dashboard shortcut, or ""
	Linked    bool   // linked to a SubsRelay account
	PathEntry string // Windows: the program's folder, when it is on the user's PATH

	// RemoveService removes the background service (see service.Remove).
	RemoveService func(stop bool) error
	// RemoveShortcut removes the dashboard shortcut.
	RemoveShortcut func() error
	// Unlink removes this computer from its account; told is false when the
	// account service couldn't be reached.
	Unlink func(ctx context.Context) (told bool, err error)
	// RemovePathEntry takes a folder off the user's PATH (Windows).
	RemovePathEntry func(dir string) error
	// RemoveLater deletes files and then empty folders once process pid has
	// exited (Windows; see scheduleRemoval).
	RemoveLater func(pid int, files, dirs []string) error
}

// Summary says, in words for people, what a mode removes and keeps.
type Summary struct {
	Removes []string `json:"removes"`
	Keeps   []string `json:"keeps"`
}

// Summary describes what Run in mode m does here.
func (u *Uninstaller) Summary(m Mode) Summary {
	var s Summary
	if u.Service {
		s.Removes = append(s.Removes, "SubsRelay running in the background, and starting it when you log in")
	}
	if u.Shortcut != "" {
		where := "your apps"
		if u.GOOS == "windows" {
			where = "the Start menu"
		}
		s.Removes = append(s.Removes, "The \"SubsRelay dashboard\" shortcut in "+where)
	}
	ws, wsInside := u.Workspace, u.workspaceInData()
	if m == Everything {
		if u.Linked {
			s.Removes = append(s.Removes, "This computer's link to your SubsRelay account (it leaves your account's list of computers)")
		}
		if u.dataExists() {
			what := []string{"settings", "API keys", "usage and logs", "the agents' sign-ins for SubsRelay", "SubsRelay's own copies of Claude Code and Codex"}
			if wsInside {
				what = append(what, "the working folder, with any files the agents saved there")
			}
			last := len(what) - 1
			s.Removes = append(s.Removes, "The data folder "+u.DataDir+": "+strings.Join(what[:last], ", ")+" and "+what[last])
		}
		if u.PathEntry != "" && u.binDirEmptyAfter() {
			s.Removes = append(s.Removes, u.PathEntry+" from your PATH (SubsRelay is the only program in it)")
		}
	}
	s.Removes = append(s.Removes, "The agid program and its dashboard, "+u.Program)

	if m == ProgramOnly {
		if u.dataExists() {
			s.Keeps = append(s.Keeps, "The data folder "+u.DataDir+", with your settings, API keys, sign-ins and usage. Install SubsRelay again and it carries on from there")
		}
		if u.Linked {
			s.Keeps = append(s.Keeps, "This computer's link to your SubsRelay account")
		}
	}
	if ws != "" && !wsInside {
		s.Keeps = append(s.Keeps, "Your working folder "+ws)
	}
	s.Keeps = append(s.Keeps, "Your own installs of Claude Code, Codex and other agents, and their own sign-ins")
	return s
}

// workspaceInData reports whether the working folder is inside the data
// folder, as it is by default, so that removing everything removes it. A
// working folder that is a folder chosen with AGID_HOME itself is not: only
// SubsRelay's own files go from there, so the user's files in it stay.
func (u *Uninstaller) workspaceInData() bool {
	if u.Workspace == "" || !within(u.Workspace, u.DataDir) {
		return false
	}
	return u.DefaultData || filepath.Clean(u.Workspace) != filepath.Clean(u.DataDir)
}

func (u *Uninstaller) dataExists() bool {
	fi, err := os.Stat(u.DataDir)
	return err == nil && fi.IsDir()
}

// Step is one thing Run did, or tried to.
type Step struct {
	What string `json:"what"`
	Err  string `json:"error,omitempty"`
	// Later is set for a step that finishes once this program has exited.
	Later bool `json:"later,omitempty"`
}

// Report is what Run did.
type Report struct {
	Steps []Step `json:"steps"`
}

// Failed reports whether any step failed.
func (r Report) Failed() bool {
	return slices.ContainsFunc(r.Steps, func(s Step) bool { return s.Err != "" })
}

func (r *Report) add(what string, err error) {
	s := Step{What: what}
	if err != nil {
		s.Err = err.Error()
	}
	r.Steps = append(r.Steps, s)
}

// Detach is the first phase: SubsRelay stops running in the background (or,
// with keepRunning, only stops starting at login, for the dashboard's
// SubsRelay, which stops itself afterwards), its shortcut goes, and with
// Everything, the account link and the PATH entry go too.
func (u *Uninstaller) Detach(ctx context.Context, m Mode, keepRunning bool) Report {
	var r Report
	if u.Service && u.RemoveService != nil {
		what := "Stopped SubsRelay running in the background, and starting it at login"
		if keepRunning {
			what = "Stopped SubsRelay starting at login"
		}
		r.add(what, u.RemoveService(!keepRunning))
	}
	if u.Shortcut != "" && u.RemoveShortcut != nil {
		r.add("Removed the dashboard shortcut", u.RemoveShortcut())
	}
	if m != Everything {
		return r
	}
	if u.Linked && u.Unlink != nil {
		told, err := u.Unlink(ctx)
		switch {
		case err != nil:
			r.add("Unlinked this computer from your SubsRelay account", err)
		case !told:
			r.add("Unlinked this computer here, but SubsRelay couldn't be reached: remove it in the portal too", nil)
		default:
			r.add("Unlinked this computer from your SubsRelay account", nil)
		}
	}
	if u.PathEntry != "" && u.binDirEmptyAfter() && u.RemovePathEntry != nil {
		r.add("Took "+u.PathEntry+" off your PATH", u.RemovePathEntry(u.PathEntry))
	}
	return r
}

// RemoveFiles is the second phase: with Everything the data folder, then the
// program and the copies earlier Windows updates moved aside. pid is this
// program's process: what it holds open (on Windows, the program itself) is
// deleted once it has exited.
func (u *Uninstaller) RemoveFiles(m Mode, pid int) Report {
	var r Report
	var laterFiles, laterDirs []string
	if m == Everything && u.dataExists() {
		files, dirs, err := u.removeData()
		laterFiles, laterDirs = append(laterFiles, files...), append(laterDirs, dirs...)
		r.add("Deleted the data folder "+u.DataDir, err)
	}
	// The program, and earlier updates' leftovers on Windows.
	progs := []string{u.Program}
	old, _ := filepath.Glob(u.Program + ".old-*")
	progs = append(progs, old...)
	var progErr error
	programLater := false
	for _, p := range progs {
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			if u.GOOS == "windows" && u.RemoveLater != nil {
				// Running, like this program, or in use: deleted once it stops.
				laterFiles = append(laterFiles, p)
				programLater = programLater || p == u.Program
				continue
			}
			progErr = errors.Join(progErr, permissionHint(p, err))
		}
	}
	if m == Everything && u.PathEntry != "" && u.binDirEmptyAfter() {
		laterDirs = append(laterDirs, u.PathEntry)
	}
	if u.RemoveLater != nil && (len(laterFiles) > 0 || len(laterDirs) > 0) {
		if err := u.RemoveLater(pid, laterFiles, laterDirs); err != nil {
			r.add("Couldn't start deleting what is still in use: "+strings.Join(append(laterFiles, laterDirs...), ", "), err)
			return r
		}
	}
	if programLater {
		r.Steps = append(r.Steps, Step{What: "The agid program, " + u.Program + ", is deleted as soon as it stops", Later: true})
	} else {
		r.add("Deleted the agid program, "+u.Program, progErr)
	}
	// Anything else that waits: files the data folder still had open.
	others := len(laterFiles)
	if programLater {
		others--
	}
	for _, d := range laterDirs {
		if d != u.PathEntry {
			others++
		}
	}
	if others > 0 {
		r.Steps = append(r.Steps, Step{What: "Files still in use are deleted as soon as SubsRelay stops", Later: true})
	}
	return r
}

// permissionHint adds how to remove a program SubsRelay may not delete,
// such as one installed to /usr/local/bin with sudo.
func permissionHint(p string, err error) error {
	if errors.Is(err, fs.ErrPermission) && runtime.GOOS != "windows" {
		return fmt.Errorf("%w. Remove it with: sudo rm %s", err, p)
	}
	return err
}

// keptInData are what SubsRelay keeps in its data folder: removed one by one
// when the folder was chosen with AGID_HOME.
func keptInData(dir string) []string {
	out := config.PrivatePaths(dir)
	for _, n := range []string{"cli", "workspace", "update.json", "update.json.tmp"} {
		out = append(out, filepath.Join(dir, n))
	}
	return out
}

// removeData deletes the data folder, or, for a folder chosen with
// AGID_HOME, what SubsRelay keeps in it and then the folder if that leaves
// it empty. It returns what couldn't be deleted yet because it is in use
// (on Windows, where open files can't be deleted), deepest first.
func (u *Uninstaller) removeData() (files, dirs []string, err error) {
	dir := filepath.Clean(u.DataDir)
	if err := safeToRemove(dir); err != nil {
		return nil, nil, err
	}
	targets := []string{dir}
	if !u.DefaultData {
		targets = keptInData(dir)
		if u.workspaceInData() {
			targets = append(targets, filepath.Clean(u.Workspace))
		}
	}
	var errs error
	for _, t := range targets {
		if rerr := os.RemoveAll(t); rerr != nil {
			if u.GOOS != "windows" || u.RemoveLater == nil {
				errs = errors.Join(errs, rerr)
				continue
			}
			f, d := remaining(t)
			files, dirs = append(files, f...), append(dirs, d...)
		}
	}
	if !u.DefaultData {
		if rerr := os.Remove(dir); rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			if entries, _ := os.ReadDir(dir); len(entries) > 0 && len(files) == 0 && len(dirs) == 0 {
				errs = errors.Join(errs, fmt.Errorf("kept %s: it holds other files besides SubsRelay's", dir))
			}
		}
		if len(files) > 0 || len(dirs) > 0 {
			dirs = append(dirs, dir)
		}
	}
	return files, dirs, errs
}

// remaining lists what is left under root after a failed RemoveAll: the
// files, and the folders deepest first. Links are listed as files, so
// nothing they point to is touched.
func remaining(root string) (files, dirs []string) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			dirs = append(dirs, p)
		} else {
			files = append(files, p)
		}
		return nil
	})
	slices.Reverse(dirs)
	return files, dirs
}

// safeToRemove refuses to delete a folder whose loss would reach past
// SubsRelay: a drive or file system root, the home folder or a folder that
// holds it, such as an AGID_HOME set by mistake.
func safeToRemove(dir string) error {
	if !filepath.IsAbs(dir) || dir == filepath.Dir(dir) {
		return fmt.Errorf("won't delete %s: it isn't a SubsRelay data folder", dir)
	}
	if home, err := os.UserHomeDir(); err == nil && within(home, dir) {
		return fmt.Errorf("won't delete %s: it holds your home folder. Delete SubsRelay's files in it by hand", dir)
	}
	return nil
}

// within reports whether path is dir or inside it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(filepath.Clean(dir), filepath.Clean(path))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// binDirEmptyAfter reports whether the program's folder holds nothing but
// SubsRelay's own files, so that it can go too (Windows only, where the
// installer made it and put it on the PATH).
func (u *Uninstaller) binDirEmptyAfter() bool {
	if u.GOOS != "windows" || u.PathEntry == "" {
		return false
	}
	entries, err := os.ReadDir(u.PathEntry)
	if err != nil {
		return false
	}
	prog := filepath.Base(u.Program)
	for _, e := range entries {
		n := e.Name()
		if !strings.EqualFold(n, prog) && !strings.HasPrefix(strings.ToLower(n), strings.ToLower(prog)+".old-") &&
			!strings.HasPrefix(n, ".agid-update-") {
			return false
		}
	}
	return true
}
