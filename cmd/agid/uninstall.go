package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/lab47x/agenticid/internal/account"
	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/service"
	"github.com/lab47x/agenticid/internal/setup"
	"github.com/lab47x/agenticid/internal/uninstall"
)

// dockerUninstall is what removes SubsRelay in Docker, where the container is
// the install.
const dockerUninstall = "SubsRelay runs in Docker here: remove it on the host with `docker compose down`, and add -v to delete its data too"

// cancelUninstall is the uninstall menu's Cancel. It must not be "": huh
// scrolls a Select's list so that the option whose value matches the field's
// zero value is the top row, so a "" Cancel at the end hid the other options
// until a key was pressed.
const cancelUninstall = "cancel"

// uninstallMenu asks what to remove, with the cursor on whatever *choice
// holds (Cancel when it is cancelUninstall).
func uninstallMenu(choice *string) *huh.Select[string] {
	return huh.NewSelect[string]().Title("Uninstall SubsRelay").
		Description("Remove all of SubsRelay, or only the program, keeping your settings, keys and data for a later install.").
		Options(
			huh.NewOption("Remove everything", string(uninstall.Everything)),
			huh.NewOption("Remove the program only, keep my settings, keys and data", string(uninstall.ProgramOnly)),
			huh.NewOption("Cancel", cancelUninstall),
		).Value(choice)
}

// newUninstaller finds what there is to remove on this computer. acct is the
// account link to use; nil opens it.
func newUninstaller(acct *account.Account) (*uninstall.Uninstaller, error) {
	prog, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if p, err := filepath.EvalSymlinks(prog); err == nil {
		prog = p
	}
	home, _ := os.UserHomeDir()
	u := &uninstall.Uninstaller{
		Program: prog, DataDir: config.Home(), GOOS: runtime.GOOS,
		// The background service sets AGID_HOME to the folder it runs with,
		// so the default folder is recognised by its path.
		DefaultData:   home != "" && filepath.Clean(config.Home()) == filepath.Join(home, ".agenticid"),
		Service:       service.Installed(),
		Shortcut:      service.Shortcut(),
		RemoveService: service.Remove, RemoveShortcut: service.RemoveShortcut,
		RemoveLater: uninstall.RemoveLater, RemovePathEntry: uninstall.RemovePathEntry,
	}
	if config.Exists() {
		if cfg, err := config.Load(); err == nil && cfg.Workspace != "" {
			u.Workspace = filepath.Clean(config.ExpandHome(cfg.Workspace))
		}
	}
	if acct == nil {
		acct, _ = openAccount()
	}
	if acct != nil && acct.Status().Linked {
		u.Linked = true
		u.Unlink = func(ctx context.Context) (bool, error) {
			ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			return acct.Unlink(ctx)
		}
	}
	if dir := filepath.Dir(prog); uninstall.OnPath(dir) {
		u.PathEntry = dir
	}
	return u, nil
}

// uninstallCmd is `agid uninstall`: remove SubsRelay from this computer, all
// of it, or only the program, keeping the data folder for a later install.
func uninstallCmd(ctx context.Context, args []string) error {
	_, err := runUninstall(ctx, args)
	return err
}

// runUninstall is `agid uninstall`, and the menu's Uninstall. It reports
// whether SubsRelay was removed, rather than left as it was.
func runUninstall(ctx context.Context, args []string) (bool, error) {
	fs := flag.NewFlagSet("uninstall", flag.ExitOnError)
	all := fs.Bool("all", false, "remove everything: the program, running in the background, the data folder (settings, API keys, sign-ins, usage) and the account link")
	keep := fs.Bool("keep-data", false, "remove only the program and running in the background; keep the data folder and the account link")
	yes := fs.Bool("yes", false, "don't ask before removing")
	fs.Parse(args)
	if serviceInstaller() == nil {
		return false, errors.New(dockerUninstall)
	}
	if *all && *keep {
		return false, errors.New("choose one: --all or --keep-data")
	}
	u, err := newUninstaller(nil)
	if err != nil {
		return false, err
	}
	var mode uninstall.Mode
	switch {
	case *all:
		mode = uninstall.Everything
	case *keep:
		mode = uninstall.ProgramOnly
	case *yes:
		return false, errors.New("say what to remove: `agid uninstall --all` for everything, or `agid uninstall --keep-data` for the program only")
	default:
		choice := cancelUninstall
		if err := setup.Prompt(uninstallMenu(&choice)); err != nil {
			return false, err
		}
		if choice == cancelUninstall || choice == "" {
			fmt.Println("Nothing was removed.")
			return false, nil
		}
		mode = uninstall.Mode(choice)
	}

	printSummary(u.Summary(mode))
	if !*yes {
		ok := false
		title := map[uninstall.Mode]string{uninstall.Everything: "Remove everything? This can't be undone.",
			uninstall.ProgramOnly: "Remove the program?"}[mode]
		if err := setup.Prompt(huh.NewConfirm().Title(title).Affirmative("Remove").Negative("Cancel").Value(&ok)); err != nil {
			return false, err
		}
		if !ok {
			fmt.Println("Nothing was removed.")
			return false, nil
		}
	}

	report := u.Detach(ctx, mode, false)
	printSteps(report)
	// A background SubsRelay takes a moment to stop; with none, one that
	// answers runs in another window.
	wait := time.Duration(0)
	if u.Service {
		wait = 10 * time.Second
	}
	if stop, err := waitStopped(ctx, wait, *yes); err != nil || stop {
		if stop {
			fmt.Println("Stopped here. SubsRelay no longer runs in the background; run `agid uninstall` again once it has stopped.")
		}
		return false, err
	}
	files := u.RemoveFiles(mode, os.Getpid())
	printSteps(files)
	fmt.Println()
	if report.Failed() || files.Failed() {
		return true, errors.New("some of SubsRelay couldn't be removed; see above")
	}
	if mode == uninstall.ProgramOnly {
		fmt.Printf("✓ SubsRelay is uninstalled. Your settings, keys and data are still in %s: install SubsRelay again from subsrelay.com to carry on where you left off.\n", u.DataDir)
	} else {
		fmt.Println("✓ SubsRelay is uninstalled, with everything it kept on this computer.")
	}
	return true, nil
}

func printSummary(s uninstall.Summary) {
	fmt.Println("This removes:")
	for _, r := range s.Removes {
		fmt.Println("  • " + r)
	}
	if len(s.Keeps) > 0 {
		fmt.Println("It keeps:")
		for _, k := range s.Keeps {
			fmt.Println("  • " + k)
		}
	}
	fmt.Println()
}

func printSteps(r uninstall.Report) {
	for _, s := range r.Steps {
		switch {
		case s.Err != "":
			fmt.Printf("  ✗ %s: %s\n", s.What, s.Err)
		case s.Later:
			fmt.Printf("  … %s\n", s.What)
		default:
			fmt.Printf("  ✓ %s\n", s.What)
		}
	}
}

// waitStopped waits up to wait for SubsRelay to stop answering once the
// background service is gone. One that still answers runs in another window,
// where it holds its files and, on Windows, its program. It reports whether
// to stop here.
func waitStopped(ctx context.Context, wait time.Duration, yes bool) (bool, error) {
	cfg := config.Default()
	if config.Exists() {
		if c, err := config.Load(); err == nil {
			cfg = c
		}
	}
	gone := func(d time.Duration) bool {
		for end := time.Now().Add(d); ; time.Sleep(300 * time.Millisecond) {
			if !setup.Running(ctx, cfg) {
				return true
			}
			if time.Now().After(end) || ctx.Err() != nil {
				return false
			}
		}
	}
	if gone(wait) {
		return false, nil
	}
	msg := fmt.Sprintf("SubsRelay is still running at %s, in another window.", setup.BaseURL(cfg))
	if yes {
		fmt.Println("  ! " + msg + " Stop it there (Ctrl+C).")
		return false, nil
	}
	for {
		choice := ""
		err := setup.Prompt(huh.NewSelect[string]().Title(msg).
			Description("Stop it there (press Ctrl+C in that window), then carry on here.").
			Options(
				huh.NewOption("I've stopped it: carry on", "check"),
				huh.NewOption("Carry on anyway", "go"),
				huh.NewOption("Stop here", "stop"),
			).Value(&choice))
		if err != nil {
			return false, err
		}
		switch choice {
		case "go":
			return false, nil
		case "stop":
			return true, nil
		}
		if gone(5 * time.Second) {
			return false, nil
		}
	}
}

// finishUninstall ends the dashboard's Uninstall once the server has
// stopped and closed its files: it deletes them, and on macOS has launchd
// let go of this SubsRelay, which it would otherwise start again.
func finishUninstall(u *uninstall.Uninstaller, m uninstall.Mode) {
	fmt.Fprintln(os.Stderr, "Uninstalling SubsRelay, as asked in the dashboard.")
	r := u.RemoveFiles(m, os.Getpid())
	for _, s := range r.Steps {
		if s.Err != "" {
			fmt.Fprintf(os.Stderr, "  ✗ %s: %s\n", s.What, s.Err)
		} else {
			fmt.Fprintf(os.Stderr, "  ✓ %s\n", s.What)
		}
	}
	_ = service.Unload()
}
