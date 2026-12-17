package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"text/tabwriter"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/managed"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/setup"
)

// cliCmd manages SubsRelay's own copies of Claude Code and Codex, which it
// installs from the official release servers into cli/ in the data folder.
func cliCmd(ctx context.Context, args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	cfg := setup.InitialConfig()
	if config.Exists() {
		var err error
		if cfg, err = config.Load(); err != nil {
			return err
		}
	}
	in := managed.New(config.CLIRoot(config.Home()))
	in.Say = func(format string, args ...any) { fmt.Printf(format+"\n", args...) }
	switch sub {
	case "list":
		return listCLIs(ctx, cfg)
	case "install":
		fs := flag.NewFlagSet("cli install", flag.ExitOnError)
		ver := fs.String("version", "", "install this version instead of the latest")
		name, rest := "", args
		if len(rest) > 0 && rest[0] != "" && rest[0][0] != '-' {
			name, rest = rest[0], rest[1:]
		}
		fs.Parse(rest)
		if !managed.Known(name) || fs.NArg() > 0 {
			return errors.New("usage: agid cli install claude-code|codex [--version X]")
		}
		v, err := in.Install(ctx, name, *ver)
		if err != nil {
			return err
		}
		fmt.Printf("SubsRelay's own copy of %s %s is installed in %s\n", managed.Label(name), v, in.Copies.Dir(name))
		if !config.Exists() {
			fmt.Println("Run `agid setup` to sign it in and turn it on.")
			return nil
		}
		setManaged(cfg, name, true)
		if err := cfg.Save(); err != nil {
			return err
		}
		fmt.Println("Runs use it from now on.", restartNote)
		if st := checkCLI(ctx, cfg, name); st.Path != "" && !st.SignedIn {
			fmt.Printf("It is not signed in for SubsRelay yet: run `agid login %s`.\n", name)
		}
		return nil
	case "update":
		names := []string{managed.Claude, managed.Codex}
		if len(args) == 1 && managed.Known(args[0]) {
			names = args
		} else if len(args) > 0 {
			return errors.New("usage: agid cli update [claude-code|codex]")
		}
		var failed error
		for _, name := range names {
			from, to, err := in.Update(ctx, name)
			switch {
			case err != nil:
				failed = errors.Join(failed, err)
			case from == "":
				fmt.Printf("%s: SubsRelay has no copy of its own (`agid cli install %s` installs one)\n", managed.Label(name), name)
			case from == to:
				fmt.Printf("%s %s is up to date\n", managed.Label(name), from)
			default:
				fmt.Printf("%s updated from %s to %s; new runs use it\n", managed.Label(name), from, to)
			}
		}
		return failed
	case "remove":
		if len(args) != 1 || !managed.Known(args[0]) {
			return errors.New("usage: agid cli remove claude-code|codex")
		}
		name := args[0]
		if config.Exists() {
			setManaged(cfg, name, false)
			if err := cfg.Save(); err != nil {
				return err
			}
		}
		if err := in.Remove(name); err != nil {
			return err
		}
		fmt.Printf("Removed SubsRelay's own copy of %s.\n", managed.Label(name))
		if st := checkCLI(ctx, cfg, name); st.Path != "" {
			fmt.Printf("Runs now use %s.\n", st.Path)
		} else {
			fmt.Printf("No other %s was found; `agid setup` can install one.\n", managed.Label(name))
		}
		fmt.Println(restartNote)
		return nil
	}
	return fmt.Errorf("unknown subcommand %q: use list, install, update or remove", sub)
}

func listCLIs(ctx context.Context, cfg *config.Config) error {
	copies := managed.Copies{Root: config.CLIRoot(config.Home())}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "CLI\tRUNS USE\tVERSION\tSUBSRELAY'S COPY")
	for _, name := range []string{managed.Claude, managed.Codex} {
		st := checkCLI(ctx, cfg, name)
		uses := st.Path
		switch {
		case st.Managed && st.Path != "":
			uses = "SubsRelay's copy"
		case st.Path == "":
			uses = "nothing: " + st.Detail
		}
		own := copies.Version(name)
		if own == "" {
			own = "none"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", name, uses, st.Version, own)
	}
	tw.Flush()
	if cfg.CLIUpdates == "off" {
		fmt.Println("SubsRelay's copies are updated only by `agid cli update` (cli_updates = \"off\").")
	} else {
		fmt.Println("SubsRelay's copies are updated daily while the server runs.")
	}
	return nil
}

// checkCLI checks a CLI the way runs will use it.
func checkCLI(ctx context.Context, cfg *config.Config, name string) provider.Readiness {
	if name == managed.Codex {
		return provider.CheckCLI(ctx, provider.NameCodex, cfg.Codex.Binary, cfg.CodexManaged(), cfg.CodexSettingsDir())
	}
	return provider.CheckCLI(ctx, provider.NameClaude, cfg.Claude.Binary, cfg.ClaudeManaged(), cfg.ClaudeSettingsDir())
}

// setManaged switches a CLI to SubsRelay's own copy, or back to the
// Owner's install.
func setManaged(cfg *config.Config, name string, on bool) {
	if name == managed.Codex {
		cfg.Codex.Managed, cfg.Codex.Binary = on, ""
	} else {
		cfg.Claude.Managed, cfg.Claude.Binary = on, ""
	}
}

// cliUpdateEvery is how often the server checks for new CLI releases.
const cliUpdateEvery = 24 * time.Hour

// keepCLIsUpdated updates SubsRelay's own copies of the enabled CLIs a
// minute after the server starts and then daily, unless cli_updates is
// "off". Runs in progress keep the version they started with.
func keepCLIsUpdated(ctx context.Context, log *slog.Logger, cfg *config.Config) {
	if cfg.CLIUpdates == "off" {
		return
	}
	var names []string
	if cfg.Claude.Enabled && cfg.Claude.Managed {
		names = append(names, managed.Claude)
	}
	if cfg.Codex.Enabled && cfg.Codex.Managed {
		names = append(names, managed.Codex)
	}
	if len(names) == 0 {
		return
	}
	in := managed.New(config.CLIRoot(config.Home()))
	wait := time.Minute
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		wait = cliUpdateEvery
		for _, name := range names {
			from, to, err := in.Update(ctx, name)
			switch {
			case err != nil:
				log.Warn("could not update SubsRelay's copy of a CLI; will try again tomorrow", "cli", name, "err", err)
			case from != to:
				log.Info("updated SubsRelay's copy of a CLI", "cli", name, "from", from, "to", to)
			}
		}
	}
}
