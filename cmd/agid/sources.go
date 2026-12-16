package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/setup"
)

const restartNote = "Restart the server (`agid serve`, or the service) for the change to take effect."

// sourcesCmd manages Local model sources: model servers such as Ollama or
// LM Studio whose models are offered as <name>/<model>.
func sourcesCmd(ctx context.Context, args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	sec, err := config.LoadSecrets()
	if err != nil {
		return err
	}
	switch sub {
	case "list":
		return listSources(ctx, cfg, sec)
	case "add":
		fs := flag.NewFlagSet("sources add", flag.ExitOnError)
		models := fs.String("models", "", "comma-separated models to offer; empty offers all the server lists")
		keyStdin := fs.Bool("key-stdin", false, "read an API key for the server from standard input")
		noCheck := fs.Bool("no-check", false, "save even if the server does not answer now")
		name, url, rest := "", "", args
		if len(rest) >= 2 && !strings.HasPrefix(rest[0], "-") {
			name, url, rest = rest[0], rest[1], rest[2:]
		}
		fs.Parse(rest)
		if name == "" || fs.NArg() > 0 {
			return errors.New("usage: agid sources add <name> <url> [--models a,b] [--key-stdin] [--no-check]")
		}
		src := config.LocalSource{Name: name, BaseURL: strings.TrimRight(url, "/"), Models: splitComma(*models)}
		key := ""
		if *keyStdin {
			line, err := bufio.NewReader(os.Stdin).ReadString('\n')
			if err != nil && line == "" {
				return fmt.Errorf("reading the key: %w", err)
			}
			key = strings.TrimSpace(line)
		}
		return addSource(ctx, cfg, sec, src, key, !*noCheck)
	case "remove":
		if len(args) != 1 {
			return errors.New("usage: agid sources remove <name>")
		}
		if cfg.Source(args[0]) == nil {
			return fmt.Errorf("no local model source is named %q", args[0])
		}
		var keep []config.LocalSource
		for _, s := range cfg.Local {
			if s.Name != args[0] {
				keep = append(keep, s)
			}
		}
		cfg.Local = keep
		delete(sec.SourceKeys, args[0])
		if err := cfg.Save(); err != nil {
			return err
		}
		if err := sec.Save(); err != nil {
			return err
		}
		fmt.Println("Removed", args[0]+".", restartNote)
		return nil
	case "find":
		fs := flag.NewFlagSet("sources find", flag.ExitOnError)
		yes := fs.Bool("yes", false, "add every server found without asking")
		fs.Parse(args)
		return findSources(ctx, cfg, sec, *yes)
	}
	return fmt.Errorf("unknown sources command %q", sub)
}

func listSources(ctx context.Context, cfg *config.Config, sec *config.Secrets) error {
	if len(cfg.Local) == 0 {
		fmt.Println("No local model sources. Run `agid sources find` to look for Ollama and LM Studio, or `agid sources add <name> <url>`.")
		return nil
	}
	reg := provider.NewRegistry(cfg, sec)
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tURL\tMODELS\tSTATUS")
	for _, s := range cfg.Local {
		st := reg.Local(s.Name).Check(ctx)
		models := "all the server lists"
		if len(s.Models) > 0 {
			models = strings.Join(s.Models, ", ")
		}
		status := "✓ " + st.Detail
		if !st.Ready {
			status = "✗ " + st.Detail
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", s.Name, s.BaseURL, models, status)
	}
	return tw.Flush()
}

// addSource checks and saves a new source; check asks the server for its
// models first.
func addSource(ctx context.Context, cfg *config.Config, sec *config.Secrets, src config.LocalSource, key string, check bool) error {
	if cfg.Source(src.Name) != nil {
		return fmt.Errorf("a local model source is already named %q; remove it first or pick another name", src.Name)
	}
	cfg.Local = append(cfg.Local, src)
	if err := cfg.CheckSource(src); err != nil {
		return err
	}
	if check {
		ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		list, err := (&provider.Local{Name: src.Name, BaseURL: src.BaseURL, Key: key}).ListModels(ctx)
		if err != nil {
			return fmt.Errorf("%v. Check the URL (it usually ends in /v1), or add --no-check to save it anyway", err)
		}
		for _, m := range src.Models {
			if !contains(list, m) {
				return fmt.Errorf("the server does not list %q (it lists: %s)", m, strings.Join(list, ", "))
			}
		}
		fmt.Printf("%s answers with %d models.\n", src.BaseURL, len(list))
	}
	if key != "" {
		if sec.SourceKeys == nil {
			sec.SourceKeys = map[string]string{}
		}
		sec.SourceKeys[src.Name] = key
	}
	if err := cfg.Save(); err != nil {
		return err
	}
	if err := sec.Save(); err != nil {
		return err
	}
	fmt.Printf("Added %s: its models are %s/<model>. %s\n", src.Name, src.Name, restartNote)
	return nil
}

func findSources(ctx context.Context, cfg *config.Config, sec *config.Secrets, yes bool) error {
	found := provider.FindSources(ctx)
	if len(found) == 0 {
		fmt.Println("Found neither Ollama (port 11434) nor LM Studio (port 1234) running on this machine.")
		fmt.Println("Start one, or add any OpenAI-compatible server with `agid sources add <name> <url>`.")
		return nil
	}
	for _, f := range found {
		if existing := sourceAt(cfg, f.BaseURL); existing != "" {
			fmt.Printf("%s at %s is already added as %s.\n", f.Kind, f.BaseURL, existing)
			continue
		}
		fmt.Printf("Found %s at %s with %d models.\n", f.Kind, f.BaseURL, len(f.Models))
		if cfg.Source(f.Name) != nil {
			fmt.Printf("  The name %q is taken; add it with `agid sources add <name> %s`.\n", f.Name, f.BaseURL)
			continue
		}
		add := yes
		if !yes {
			add = true
			if err := setup.Prompt(huh.NewConfirm().Title(fmt.Sprintf("Offer its models as %s/<model>?", f.Name)).Value(&add)); err != nil {
				return err
			}
		}
		if add {
			if err := addSource(ctx, cfg, sec, config.LocalSource{Name: f.Name, BaseURL: f.BaseURL}, "", false); err != nil {
				return err
			}
		}
	}
	return nil
}

func sourceAt(cfg *config.Config, url string) string {
	for _, s := range cfg.Local {
		if strings.TrimRight(s.BaseURL, "/") == strings.TrimRight(url, "/") {
			return s.Name
		}
	}
	return ""
}

func splitComma(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
