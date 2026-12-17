// Command agid is AgenticID: a local API gateway that lets your own programs
// use your Claude Code, Codex and OpenRouter accounts through one
// OpenAI-compatible API, with API keys and a usage dashboard.
package main

import (
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/lab47x/agenticid/internal/chatgpt"
	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/policy"
	"github.com/lab47x/agenticid/internal/proc"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/server"
	"github.com/lab47x/agenticid/internal/service"
	"github.com/lab47x/agenticid/internal/setup"
	"github.com/lab47x/agenticid/internal/store"
	"github.com/lab47x/agenticid/internal/uninstall"
	"github.com/lab47x/agenticid/internal/update"
)

var version = "dev"

const usage = `SubsRelay: one API for your Claude Code, Codex, Antigravity, ChatGPT plan, local models and OpenRouter.

Usage:
  agid                         Setup on first run; afterwards a menu
  agid setup [--yes]           Run the setup wizard (--yes: no prompts, reads AGID_* env vars)
  agid providers [--rediscover] Add, sign in to, or remove providers (same as setup)
  agid login <claude-code|codex>  Sign a CLI in for SubsRelay (its own settings folder)
  agid login antigravity       Sign Antigravity in for SubsRelay and turn it on (Linux, Windows)
  agid login chatgpt           Sign in with ChatGPT: your ChatGPT plan as chatgpt/<model>
  agid logout chatgpt          Sign out of ChatGPT and turn it off
  agid link [--name N]         Link this machine to your SubsRelay account (opens the browser)
  agid unlink                  Remove this machine from your account
  agid doctor                  Check installs, sign-ins, settings and your plan
  agid serve [flags]           Start the API server
  agid dashboard               Print a one-time sign-in link for the dashboard
  agid keys create --name N [--profile P] [--expires 90d] [--global]
  agid keys list | revoke <id> | rotate <id> | disable <id> | enable <id>
  agid keys scope <id> local|global
  agid profiles                List key profiles
  agid sources [list | find | add <name> <url> | remove <name>]
                               Local model sources such as Ollama or LM Studio
  agid cli [list | install <claude-code|codex> | update [name] | remove <name>]
                               SubsRelay's own copies of Claude Code and Codex
  agid sessions [list | end <id>]
  agid logs [--limit 50] [--errors]
  agid service install | uninstall | status | restart
  agid update [--version vX.Y.Z]  Install the newest SubsRelay and restart it
  agid uninstall [--all | --keep-data] [--yes]
                               Remove SubsRelay: everything, or only the program
                               (--keep-data keeps settings, keys and data)
  agid version

Data folder: %s (set AGID_HOME to change)
`

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	args := os.Args[1:]
	cmd := ""
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "":
		err = home(ctx)
	case "setup", "providers", "init":
		fs := flag.NewFlagSet("setup", flag.ExitOnError)
		yes := fs.Bool("yes", false, "run without prompts, using AGID_* environment variables")
		rediscover := fs.Bool("rediscover", false, "forget saved binary paths and detect installed CLIs again")
		fs.Parse(args)
		opts := setupOptions(ctx, *yes)
		opts.Rediscover = *rediscover
		err = setup.Run(ctx, opts)
		if err == nil && *yes {
			err = linkHint()
		}
	case "login":
		err = loginCmd(ctx, args)
	case "logout":
		err = logoutCmd(ctx, args)
	case "link":
		err = linkCmd(ctx, args)
	case "unlink":
		err = unlinkCmd(ctx)
	case "doctor":
		err = doctor(ctx)
	case "serve":
		err = serve(ctx, args)
	case "dashboard":
		err = dashboardLink()
	case "keys":
		err = keysCmd(args)
	case "profiles":
		err = profilesCmd()
	case "sources":
		err = sourcesCmd(ctx, args)
	case "cli":
		err = cliCmd(ctx, args)
	case "sessions":
		err = sessionsCmd(args)
	case "logs":
		err = logsCmd(args)
	case "service":
		err = serviceCmd(args)
	case "update":
		err = updateCmd(ctx, args)
	case "uninstall":
		err = uninstallCmd(ctx, args)
	case "version", "--version", "-v":
		fmt.Println("agid", version)
	case "help", "--help", "-h":
		fmt.Printf(usage, config.Home())
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q\n\n", cmd)
		fmt.Printf(usage, config.Home())
		os.Exit(2)
	}
	if err != nil {
		if errors.Is(err, huh.ErrUserAborted) || errors.Is(err, context.Canceled) {
			fmt.Println("Cancelled.")
			os.Exit(130)
		}
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

// serviceStartup is starting at login for the dashboard: the background
// service, switched on and off without starting or stopping this SubsRelay.
type serviceStartup struct{}

func (serviceStartup) StartsAtLogin() (bool, error)  { return service.StartsAtLogin() }
func (serviceStartup) SetStartAtLogin(on bool) error { return service.SetStartAtLogin(on) }

func serviceInstaller() func() error {
	if _, err := os.Stat("/.dockerenv"); err == nil {
		return nil // containers run `agid serve` as their main process
	}
	return func() error {
		if err := service.Install(); err != nil {
			return err
		}
		addShortcut()
		return nil
	}
}

// addShortcut adds the "SubsRelay dashboard" shortcut to the Start menu or
// the desktop's app list, where there is a desktop to show it. Not fatal.
func addShortcut() {
	cfg, err := config.Load()
	if err != nil || setup.Headless() {
		return
	}
	if p, err := service.AddShortcut(strings.TrimSuffix(cfg.BaseURL(), "/v1") + "/dashboard/"); err != nil {
		fmt.Fprintln(os.Stderr, "note: couldn't add the dashboard shortcut:", err)
	} else if p != "" {
		fmt.Println("Added a \"SubsRelay dashboard\" shortcut to your", map[bool]string{true: "Start menu.", false: "apps."}[runtime.GOOS == "windows"])
	}
}

// setupOptions are setup's ways to start SubsRelay and open the dashboard,
// where the rest of setup happens.
func setupOptions(ctx context.Context, yes bool) setup.Options {
	return setup.Options{NonInteractive: yes, ServiceInstall: serviceInstaller(), OpenDashboard: dashboardLink,
		FinishHere: func() error {
			if acct, err := openAccount(); err == nil && acct.Enforced() && !acct.Status().Linked {
				if err := linkCmd(ctx, nil); err != nil {
					return err
				}
				fmt.Println()
			}
			return interactiveKey()
		},
		ServeHere: func() error {
			// The dashboard link works once the server answers.
			go func() {
				if cfg, err := config.Load(); err == nil && setup.WaitReady(ctx, cfg, 30*time.Second) {
					fmt.Println()
					_ = dashboardLink()
				}
			}()
			return serve(ctx, nil)
		}}
}

// home is `agid` with no arguments: setup on first run, then a small menu
// that says whether SubsRelay is running and starts it if not.
func home(ctx context.Context) error {
	if !config.Exists() {
		return setup.Run(ctx, setupOptions(ctx, false))
	}
	for {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		running := setup.Running(ctx, cfg)
		status := "Not running. Start it so your programs can reach it."
		if running {
			status = "Running at " + setup.BaseURL(cfg)
		}
		unlinked := false
		if acct, err := openAccount(); err == nil && acct.Enforced() && !acct.Status().Linked {
			unlinked = true
		}
		newer := ""
		if serviceInstaller() != nil { // in Docker, a new image updates it
			newer = newerRelease(ctx, 3*time.Second)
		}
		if newer != "" {
			status += "\nSubsRelay " + newer + " is out (you have " + version + ")."
		}
		choice := ""
		err = setup.Prompt(huh.NewSelect[string]().Title("SubsRelay").Description(status).
			Options(menuOptions(running, unlinked, serviceInstaller() != nil, newer)...).Value(&choice))
		if err != nil {
			return err
		}
		switch choice {
		case "background":
			if err = startBackground(ctx); err == nil {
				err = dashboardLink()
			}
		case "update":
			if err = updateCmd(ctx, nil); err == nil {
				fmt.Println("Run `agid` again to use the new version.")
				return nil
			}
		case "link":
			err = linkCmd(ctx, nil)
		case "doctor":
			err = doctor(ctx)
		case "dashboard":
			err = dashboardLink()
		case "key":
			err = interactiveKey()
		case "keys":
			err = keysCmd([]string{"list"})
		case "setup":
			err = setup.Run(ctx, setupOptions(ctx, false))
		case "serve":
			return serve(ctx, nil)
		case "uninstall":
			var removed bool
			if removed, err = runUninstall(ctx, nil); removed {
				return err
			}
		case "quit":
			return nil
		}
		if err != nil && ctx.Err() == nil { // after Ctrl+C, main says Cancelled.
			fmt.Fprintln(os.Stderr, "error:", err)
		}
		// On macOS the menu takes over the window: keep the output (a new
		// key, doctor's report, an error) on screen until Enter.
		if err := setup.Pause(ctx); err != nil {
			return err
		}
		fmt.Println()
	}
}

// menuOptions are the menu's choices. While SubsRelay is not running, the
// first ones start it, and the dashboard, which needs it, is left out; while
// it runs, starting it again here would clash on its port, so that goes.
// newer is a newer release's version, or "".
func menuOptions(running, unlinked, canBackground bool, newer string) []huh.Option[string] {
	var opts []huh.Option[string]
	if running {
		opts = append(opts, huh.NewOption("Open the dashboard", "dashboard"))
	} else {
		if canBackground {
			opts = append(opts, huh.NewOption("Start SubsRelay in the background (and when you log in)", "background"))
		}
		opts = append(opts, huh.NewOption("Start SubsRelay in this window", "serve"))
	}
	if newer != "" {
		opts = append(opts, huh.NewOption("Update SubsRelay to "+newer, "update"))
	}
	if unlinked {
		opts = append(opts, huh.NewOption("Link this computer to your SubsRelay account", "link"))
	}
	opts = append(opts,
		huh.NewOption("Create an API key", "key"),
		huh.NewOption("List API keys", "keys"),
		huh.NewOption("Change providers or settings", "setup"),
		huh.NewOption("Check everything (doctor)", "doctor"),
	)
	if canBackground { // in Docker, the container is the install
		opts = append(opts, huh.NewOption("Uninstall SubsRelay", "uninstall"))
	}
	return append(opts, huh.NewOption("Quit", "quit"))
}

// startBackground starts SubsRelay as the background service, set to start
// at login, and waits until it answers.
func startBackground(ctx context.Context) error {
	install := serviceInstaller()
	if install == nil {
		return errors.New("SubsRelay can't run in the background here; run `agid serve`")
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if setup.PortTakenByOther(ctx, cfg) {
		return setup.ListenError(ctx, cfg, syscall.EADDRINUSE)
	}
	fmt.Println("Starting SubsRelay in the background. It starts again when you log in; turn that off in the dashboard's Settings.")
	old, up := setup.Instance(ctx, cfg)
	if err := install(); err != nil {
		return fmt.Errorf("SubsRelay couldn't start in the background: %w. Choose \"Start SubsRelay in this window\" instead", err)
	}
	if !setup.WaitRestarted(ctx, cfg, old, up, restartWait) {
		return fmt.Errorf("SubsRelay hasn't answered at %s yet; see `agid service status`", setup.BaseURL(cfg))
	}
	fmt.Println("✓ SubsRelay is running at", setup.BaseURL(cfg))
	return nil
}

func openStore() (*config.Config, *store.Store, []byte, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, nil, err
	}
	st, err := store.Open(config.Path("state.db"))
	if err != nil {
		return nil, nil, nil, err
	}
	secret, err := config.ServerSecret()
	if err != nil {
		st.Close()
		return nil, nil, nil, err
	}
	return cfg, st, secret, nil
}

// ---- serve ----

// serve runs the API server until it is stopped. When the dashboard's
// Uninstall stopped it, the files go once the server has closed them.
func serve(ctx context.Context, args []string) error {
	var finish func()
	err := serveUntil(ctx, args, &finish)
	if finish != nil {
		finish()
	}
	return err
}

// serveUntil runs the API server. The dashboard's Uninstall sets *finish,
// for serve to run once everything here is closed.
func serveUntil(ctx context.Context, args []string, finish *func()) (err error) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	listen := fs.String("listen", "", "address to listen on (default from config, 127.0.0.1:8787)")
	insecure := fs.Bool("allow-insecure-remote", false, "allow a non-localhost address without TLS (for Docker, behind a host port bound to 127.0.0.1)")
	jsonLogs := fs.Bool("json-logs", false, "log as JSON")
	wait := fs.Bool("wait-for-setup", false, "if setup has not run yet, wait for it instead of exiting (for Docker)")
	background := fs.Bool("background", false, "run without a console window, logging to logs/agid.log in the data folder (the Windows logon task uses this)")
	dataDir := fs.String("data-dir", "", "use this data folder instead of AGID_HOME")
	fs.Parse(args)
	if *dataDir != "" {
		if err := os.Setenv("AGID_HOME", *dataDir); err != nil {
			return err
		}
	}
	// Everything below stops with ctx, which the dashboard's Update now and
	// Uninstall end too.
	ctx, stopServing := context.WithCancel(ctx)
	defer stopServing()
	var logOut io.Writer = os.Stderr
	if *background {
		f, ferr := openServeLog()
		if ferr != nil {
			return ferr
		}
		defer f.Close()
		// Nothing reads the console from here on: errors go to the log too.
		defer func() {
			if err != nil {
				fmt.Fprintf(f, "time=%s level=ERROR msg=%q\n", time.Now().Format(time.RFC3339), "SubsRelay stopped: "+err.Error())
			}
		}()
		logOut = f
		proc.HideWindows()
		_ = proc.Detach()
	}
	if *wait && !config.Exists() {
		fmt.Fprintln(os.Stderr, "SubsRelay is not set up yet. Run: docker compose exec -it agenticid agid setup")
		for !config.Exists() {
			select {
			case <-ctx.Done():
				return nil
			case <-time.After(5 * time.Second):
			}
		}
		time.Sleep(2 * time.Second) // let setup finish writing secrets
	}

	cfg, st, secret, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	sec, err := config.LoadSecrets()
	if err != nil {
		return err
	}
	if *listen != "" {
		cfg.Listen = *listen
	}
	if len(cfg.EnabledProviders()) == 0 {
		return errors.New("no provider is enabled; run `agid setup`")
	}
	pol := policy.New(cfg, config.Home())
	if err := pol.CheckConfig(); err != nil {
		return fmt.Errorf("%s: %w", config.Path("config.toml"), err)
	}
	host, _, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", cfg.Listen, err)
	}
	loopback := host == "localhost" || (net.ParseIP(host) != nil && net.ParseIP(host).IsLoopback())
	if !loopback && cfg.TLSCert == "" && !*insecure {
		return fmt.Errorf("refusing to listen on %s without TLS. Set tls_cert and tls_key in config.toml, "+
			"or pass --allow-insecure-remote when a firewall or Docker port binding keeps it private", cfg.Listen)
	}

	var handler slog.Handler = slog.NewTextHandler(logOut, nil)
	if *jsonLogs {
		handler = slog.NewJSONHandler(logOut, nil)
	}
	log := slog.New(handler)
	for _, w := range pol.Warnings() {
		log.Warn(w)
	}
	reg := provider.NewRegistry(cfg, sec)
	go warnNotReady(ctx, log, reg)
	go keepCLIsUpdated(ctx, log, cfg)
	go watchForUpdates(ctx, log)
	acct, err := openAccount()
	if err != nil {
		return err
	}
	if s := acct.Status(); s.Problem != "" {
		log.Warn(s.Problem)
	}
	go acct.Run(ctx, log, time.Minute)
	var startup server.Startup
	if serviceInstaller() != nil && os.Getenv("AGID_HEADLESS") == "" {
		startup = serviceStartup{}
	}
	var uninst *server.Uninstall
	if serviceInstaller() != nil { // in Docker, the container is the install
		uninst = &server.Uninstall{
			New: func() (*uninstall.Uninstaller, error) { return newUninstaller(acct) },
			Finish: func(u *uninstall.Uninstaller, m uninstall.Mode) {
				*finish = func() { finishUninstall(u, m) }
				stopServing()
			},
		}
	}
	srv := server.New(server.Options{Config: cfg, Store: st, Secret: secret, Policy: pol,
		Providers: reg, Log: log, Account: acct, Startup: startup, Uninstall: uninst,
		Release: server.Release{Version: version, Command: updateCommand(), Newer: func() string {
			if !update.Release(version) {
				return ""
			}
			return update.LoadCheck(config.Home()).Available(version)
		}, Update: dashboardUpdate(cfg, *background, stopServing)}})
	srv.StartMaintenance(ctx)

	hs := &http.Server{Addr: cfg.Listen, Handler: srv.Handler(), ReadHeaderTimeout: 15 * time.Second,
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12}}
	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil && *background && setup.AddrInUse(err) {
		// Started by a restart of the background SubsRelay: the one it
		// replaces may still be stopping (on Windows, for a few seconds
		// after `schtasks /End`), so wait for the port instead of quitting.
		log.Info("waiting for the previous SubsRelay to stop", "addr", cfg.Listen)
		ln, err = setup.ListenWait(ctx, cfg.Listen, 30*time.Second)
	}
	if err != nil {
		return setup.ListenError(ctx, cfg, err)
	}
	errCh := make(chan error, 1)
	go func() {
		if cfg.TLSCert != "" {
			errCh <- hs.ServeTLS(ln, cfg.TLSCert, cfg.TLSKey)
		} else {
			errCh <- hs.Serve(ln)
		}
	}()
	log.Info("SubsRelay listening", "addr", cfg.Listen, "providers", strings.Join(cfg.EnabledProviders(), ","),
		"base_url", setup.BaseURL(cfg), "dashboard", strings.TrimSuffix(setup.BaseURL(cfg), "/v1")+"/dashboard/")
	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		log.Info("shutting down")
		sctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		return hs.Shutdown(sctx)
	}
}

// warnNotReady logs each enabled CLI that runs cannot use yet, such as one
// not signed in to AgenticID's own settings folder.
func warnNotReady(ctx context.Context, log *slog.Logger, reg *provider.Registry) {
	for _, s := range reg.Status(ctx) {
		if !s.Enabled || s.Ready || s.Name == provider.NameOpenRouter {
			continue
		}
		hint := "run `agid setup`"
		switch {
		case s.CheckFailed:
			hint = "see detail"
		case s.Name == provider.NameChatGPT && s.SignedIn:
			hint = "see detail"
		case s.Name == provider.NameChatGPT, s.Path != "" && !s.TooOld:
			hint = "run `agid login " + s.Name + "`"
		case s.Name == provider.NameAntigravity:
			hint = "see detail"
		}
		log.Warn("provider not ready", "provider", s.Name, "detail", s.Detail, "settings", s.Settings, "fix", hint)
	}
}

// ---- doctor ----

func doctor(ctx context.Context) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	sec, err := config.LoadSecrets()
	if err != nil {
		return err
	}
	ok, bad := "✓", "✗"
	fmt.Println("SubsRelay", version, "· data folder", config.Home())
	if update.Release(version) {
		c, err := update.Refresh(ctx, &http.Client{Timeout: 10 * time.Second}, update.Base(), config.Home())
		switch v := c.Available(version); {
		case v != "":
			fmt.Printf("  ↑ SubsRelay %s is out: run `%s`\n", v, updateCommand())
		case err != nil:
			fmt.Println("  " + bad + " couldn't check for a newer SubsRelay: " + err.Error())
		default:
			fmt.Println("  " + ok + " the newest release")
		}
	}
	labels := map[string]string{provider.NameClaude: "Claude Code", provider.NameCodex: "Codex", provider.NameAntigravity: "Antigravity",
		provider.NameOpenRouter: "OpenRouter", provider.NameChatGPT: "ChatGPT"}
	reg := provider.NewRegistry(cfg, sec)
	for _, s := range reg.Status(ctx) {
		mark, state := bad, "off"
		if s.Ready {
			mark = ok
		}
		if s.Enabled {
			state = "on"
		}
		label := labels[s.Name]
		if label == "" {
			label = s.Name
		}
		fmt.Printf("  %s %-12s %-4s %s %s\n", mark, label, state, s.Version, s.Detail)
		if s.Managed && s.Path != "" {
			fmt.Printf("      SubsRelay's own copy, %s\n", s.Path)
		}
		if s.Settings != "" {
			fmt.Printf("      settings folder %s\n", s.Settings)
		}
		switch {
		case !s.Enabled || s.Ready || s.Name == provider.NameOpenRouter || s.Name == provider.NameChatGPT:
		case s.Name == provider.NameCodex && s.Path != "" && !s.TooOld:
			// The account probe already reported the appropriate recovery step.
		case reg.Local(s.Name) != nil:
			fmt.Println("      start the model server, or fix its URL with `agid sources`")
		case s.Name == provider.NameAntigravity && runtime.GOOS == "darwin":
		case s.Name == provider.NameAntigravity && s.Path == "":
			fmt.Println("      not installed: install it from https://antigravity.google/docs/getting-started")
		case s.Path == "" && s.Managed:
			fmt.Printf("      run `agid cli install %s`\n", s.Name)
		case s.Path == "":
			fmt.Println("      not installed: run `agid setup` to install it")
		case s.TooOld && s.Managed:
			fmt.Printf("      too old: run `agid cli update %s`, then restart the server\n", s.Name)
		case s.TooOld:
			fmt.Println("      too old: update it, then restart the server")
		default:
			fmt.Printf("      not signed in for SubsRelay: run `agid login %s`\n", s.Name)
		}
	}
	accountDoctor(ok, bad)
	fmt.Println("  listen    ", cfg.Listen, "→", setup.BaseURL(cfg))
	fmt.Println("  workspace ", cfg.Workspace)
	pol := policy.New(cfg, config.Home())
	folderErr := pol.CheckConfig()
	if folderErr != nil {
		fmt.Println("  " + bad + " run folders: " + strings.ReplaceAll(folderErr.Error(), "\n", "\n      "))
	}
	for _, w := range pol.Warnings() {
		fmt.Println("  ! " + w)
	}
	if len(cfg.EnabledProviders()) == 0 {
		return errors.New("no provider is enabled")
	}
	// Asked as the menu asks, so a TLS listener with its own certificate counts.
	if setup.Running(ctx, cfg) {
		fmt.Println("  " + ok + " server is running")
	} else {
		fmt.Println("  " + bad + " server is not running: start it with `agid serve` or `agid service install`")
	}
	if folderErr != nil {
		return errors.New("fix the run folders in config.toml; the server will not start until then")
	}
	return nil
}

// ---- login ----

// loginCmd hands the terminal to a CLI's own sign-in, which goes to the
// settings folder AgenticID runs that CLI with, apart from the Owner's own
// sign-in. In Docker: `docker compose exec -it agenticid agid login codex`.
// `agid login chatgpt` is Sign in with ChatGPT, which AgenticID runs itself.
func loginCmd(ctx context.Context, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: agid login claude-code | codex | antigravity | chatgpt")
	}
	cfg := setup.InitialConfig()
	if config.Exists() {
		var err error
		if cfg, err = config.Load(); err != nil {
			return err
		}
	}
	var step setup.Step
	var bin, dir string
	switch args[0] {
	case provider.NameChatGPT:
		return loginChatGPT(ctx, cfg)
	case provider.NameAntigravity, "agy":
		return loginAntigravity(ctx, cfg)
	case provider.NameClaude, "claude":
		dir = cfg.ClaudeSettingsDir()
		st := provider.CheckCLI(context.Background(), provider.NameClaude, cfg.Claude.Binary, cfg.ClaudeManaged(), dir)
		if bin = st.Path; bin == "" {
			return fmt.Errorf("Claude Code: %s; run `agid setup` to install it", st.Detail)
		}
		step = setup.LoginClaude(bin, dir)
	case provider.NameCodex:
		dir = cfg.CodexSettingsDir()
		st := provider.CheckCLI(context.Background(), provider.NameCodex, cfg.Codex.Binary, cfg.CodexManaged(), dir)
		if bin = st.Path; bin == "" {
			return fmt.Errorf("Codex: %s; run `agid setup` to install it", st.Detail)
		}
		step = setup.LoginCodex(bin, dir, setup.Headless())
	default:
		return fmt.Errorf("unknown CLI %q: use claude-code, codex, antigravity or chatgpt", args[0])
	}
	fmt.Printf("Signing in for SubsRelay: `%s` with settings folder %s\n", step.Display, dir)
	if err := step.Run(); err != nil {
		return err
	}
	fmt.Println("Done. Restart the server if it is running.")
	return nil
}

// loginAntigravity signs Antigravity in for SubsRelay, in its own home
// folder, and turns the provider on.
func loginAntigravity(ctx context.Context, cfg *config.Config) error {
	if runtime.GOOS == "darwin" {
		return errors.New("Antigravity is " + provider.AntigravityOnMac)
	}
	dir := cfg.AntigravitySettingsDir()
	agy := &provider.Antigravity{Binary: cfg.Antigravity.Binary, SettingsDir: dir}
	st := agy.Check(ctx)
	switch {
	case st.Path == "":
		return fmt.Errorf("Antigravity: %s; install it from https://antigravity.google/docs/getting-started, then run this again", st.Detail)
	case st.TooOld:
		return errors.New(st.Detail)
	case st.SignedIn:
		fmt.Println("Antigravity is already signed in for SubsRelay:", st.Detail)
	default:
		step := setup.LoginAntigravity(st.Path, dir)
		fmt.Printf("Signing in for SubsRelay: `%s` with its own home folder %s\n", step.Display, dir)
		fmt.Println("Open the address it shows in your browser, sign in with Google, and paste the code back here.")
		if err := step.Run(); err != nil {
			return err
		}
		if st = agy.Check(ctx); !st.SignedIn {
			return fmt.Errorf("Antigravity is still not signed in for SubsRelay: %s", st.Detail)
		}
		fmt.Println("Signed in:", st.Detail)
	}
	if !config.Exists() {
		fmt.Println("Run `agid setup` next, then `agid login antigravity` again to turn Antigravity on.")
		return nil
	}
	if !cfg.Antigravity.Enabled {
		cfg.Antigravity.Enabled = true
		if err := cfg.Save(); err != nil {
			return err
		}
	}
	fmt.Println("Antigravity is on as antigravity/<model>. Restart the server if it is running.")
	return nil
}

// loginChatGPT signs SubsRelay in with the Owner's ChatGPT account and
// turns the chatgpt provider on.
func loginChatGPT(ctx context.Context, cfg *config.Config) error {
	fmt.Println("Sign in with ChatGPT lets your programs use your ChatGPT plan (Plus or Pro) as chatgpt/<model>.")
	cred, err := setup.SignInChatGPT(ctx, config.Home(), setup.Headless())
	if err != nil {
		return err
	}
	fmt.Printf("Signed in as %s. The sign-in is saved in %s, which only you can read.\n", cred.Email, filepath.Join(chatgpt.Dir(config.Home()), "credential.json"))
	gpt := &provider.ChatGPT{Session: provider.ChatGPTSession(config.Home()), BaseURL: chatgpt.Resource, Models: cfg.ChatGPT.Models}
	if models, err := gpt.ListModels(ctx); err != nil {
		fmt.Println("Could not list the account's models:", err)
	} else {
		fmt.Printf("Models: chatgpt/%s\n", strings.Join(models, ", chatgpt/"))
	}
	switch {
	case !config.Exists():
		fmt.Println("Run `agid setup` next; ChatGPT will be offered there.")
	case cfg.ChatGPT.Enabled:
		fmt.Println("Done. A running server picks up the new sign-in by itself.")
	default:
		cfg.ChatGPT.Enabled = true
		if err := cfg.Save(); err != nil {
			return err
		}
		fmt.Println("ChatGPT is now on. Restart the server if it is running.")
	}
	return nil
}

// logoutCmd ends Sign in with ChatGPT and turns the provider off.
func logoutCmd(ctx context.Context, args []string) error {
	if len(args) != 1 || args[0] != provider.NameChatGPT {
		return errors.New("usage: agid logout chatgpt (to sign a CLI out, run its own logout with its settings folder)")
	}
	err := setup.SignOutChatGPT(ctx, config.Home())
	if _, statErr := os.Stat(filepath.Join(chatgpt.Dir(config.Home()), "credential.json")); !errors.Is(statErr, os.ErrNotExist) {
		if err == nil {
			err = statErr
		}
		return fmt.Errorf("signing out of ChatGPT: %w", err)
	}
	if err != nil {
		fmt.Println("Signed out here, but OpenAI could not be told:", err)
		fmt.Println("You can also disconnect SubsRelay at https://chatgpt.com/settings/usage.")
	} else {
		fmt.Println("Signed out of ChatGPT.")
	}
	if config.Exists() {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		if cfg.ChatGPT.Enabled {
			cfg.ChatGPT.Enabled = false
			if err := cfg.Save(); err != nil {
				return err
			}
			fmt.Println("ChatGPT is now off. Restart the server if it is running.")
		}
	}
	return nil
}

// ---- dashboard ----

func dashboardLink() error {
	cfg, st, _, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	tok := keys.RandomToken(32)
	if err := st.AddLoginToken(tok, 10*time.Minute); err != nil {
		return err
	}
	url := strings.TrimSuffix(setup.BaseURL(cfg), "/v1") + "/dashboard/login?token=" + tok
	fmt.Println("Open this link within 10 minutes to sign in to the dashboard (it works once):")
	fmt.Println("  " + url)
	if setup.OpenBrowser(url) {
		return nil
	}
	if tunnel := setup.SSHTunnel(cfg.Listen); tunnel != "" {
		fmt.Println()
		fmt.Println("You're connected over SSH, so open it from your own computer through a tunnel. There, in a new")
		fmt.Println("terminal, run this and leave it open, then open the link above in your browser:")
		fmt.Println("  " + tunnel)
		fmt.Println("(If SubsRelay also runs on your own computer, stop it there first: both use the same port.)")
	}
	return nil
}

// ---- keys ----

func parseDuration(s string) (time.Duration, error) {
	if s == "" || s == "never" {
		return 0, nil
	}
	if d, ok := strings.CutSuffix(s, "d"); ok {
		n, err := strconv.ParseUint(d, 10, 64)
		const day = 24 * time.Hour
		if err != nil || n == 0 || n > uint64((1<<63-1)/day) {
			return 0, fmt.Errorf("bad duration %q", s)
		}
		return time.Duration(n) * day, nil
	}
	ttl, err := time.ParseDuration(s)
	if err != nil || ttl <= 0 {
		return 0, fmt.Errorf("use a positive duration or never, got %q", s)
	}
	return ttl, nil
}

func keysCmd(args []string) error {
	sub := "list"
	if len(args) > 0 {
		sub, args = args[0], args[1:]
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	kr, err := keys.Open(cfg)
	if err != nil {
		return err
	}
	defer kr.Close()
	switch sub {
	case "create":
		fs := flag.NewFlagSet("keys create", flag.ExitOnError)
		name := fs.String("name", "", "who will use the key, e.g. n8n")
		profile := fs.String("profile", "readonly", "profile that limits what the key can do (see `agid profiles`)")
		expires := fs.String("expires", "", "lifetime such as 90d or 720h; empty = never")
		global := fs.Bool("global", false, "also accept the key through Cloud (keys are local by default)")
		fs.Parse(args)
		if fs.NArg() != 0 {
			return fmt.Errorf("unexpected argument %q to keys create", fs.Arg(0))
		}
		d, err := parseDuration(*expires)
		if err != nil {
			return err
		}
		scope := keys.Local
		if *global {
			scope = keys.Global
		}
		full, k, err := kr.Issue(*name, *profile, d, scope)
		if err != nil {
			return err
		}
		setup.PrintKey(cfg, k.Name, full)
	case "list":
		list, err := kr.List()
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tPROFILE\tSCOPE\tCREATED\tLAST USED\tSTATUS")
		now := time.Now()
		for _, k := range list {
			used := "never"
			if k.LastUsedAt != nil {
				used = k.LastUsedAt.Format("2006-01-02 15:04")
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", k.ID, k.Name, k.Profile, k.Scope, k.CreatedAt.Format("2006-01-02"), used, k.Status(now))
		}
		tw.Flush()
	case "revoke":
		if len(args) != 1 {
			return errors.New("usage: agid keys revoke <id>")
		}
		if err := kr.Revoke(args[0]); err != nil {
			return err
		}
		fmt.Println("Revoked", args[0])
	case "disable", "enable":
		if len(args) != 1 {
			return fmt.Errorf("usage: agid keys %s <id>", sub)
		}
		change, done := kr.Disable, "Disabled"
		if sub == "enable" {
			change, done = kr.Enable, "Enabled"
		}
		if err := change(args[0]); err != nil {
			return err
		}
		fmt.Println(done, args[0])
	case "scope":
		if len(args) != 2 {
			return errors.New("usage: agid keys scope <id> local|global")
		}
		scope, err := keys.ParseScope(args[1])
		if err != nil {
			return err
		}
		if err := kr.SetScope(args[0], scope); err != nil {
			return err
		}
		fmt.Printf("Key %s is now %s\n", args[0], scope)
	case "rotate":
		if len(args) != 1 {
			return errors.New("usage: agid keys rotate <id>")
		}
		full, k, err := kr.Rotate(args[0])
		if err != nil {
			return err
		}
		fmt.Println("Revoked", args[0])
		setup.PrintKey(cfg, k.Name, full)
	default:
		return fmt.Errorf("unknown keys command %q", sub)
	}
	return nil
}

func interactiveKey() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	name, profile := "", "readonly"
	var opts []huh.Option[string]
	names := make([]string, 0, len(cfg.Profiles))
	for n := range cfg.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		opts = append(opts, huh.NewOption(n+" - "+cfg.Profiles[n].Description, n))
	}
	if err := setup.Prompt(
		huh.NewInput().Title("Which program is this key for?").Value(&name).Validate(keys.CheckName),
		huh.NewSelect[string]().Title("What may it do?").Options(opts...).Value(&profile),
	); err != nil {
		return err
	}
	return keysCmd([]string{"create", "--name", strings.TrimSpace(name), "--profile", profile})
}

func profilesCmd() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	names := make([]string, 0, len(cfg.Profiles))
	for n := range cfg.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "PROFILE\tMODELS\tCLAUDE\tCODEX\tLIMITS\tDESCRIPTION")
	for _, n := range names {
		p := cfg.Profiles[n]
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%d at once, %d/h, %ds\t%s\n", n, strings.Join(p.Models, ","), p.ClaudePermissionMode,
			p.CodexSandbox, p.MaxConcurrent, p.RunsPerHour, p.TimeoutSeconds, p.Description)
	}
	tw.Flush()
	fmt.Println("\nEdit profiles in", config.Path("config.toml"))
	return nil
}

func sessionsCmd(args []string) error {
	if len(args) != 0 && !(len(args) == 1 && args[0] == "list") &&
		!(len(args) == 2 && args[0] == "end" && args[1] != "") {
		return errors.New("usage: agid sessions [list | end <id>]")
	}
	_, st, _, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	if len(args) == 2 {
		if err := st.DeleteSession(args[1]); err != nil {
			return err
		}
		fmt.Println("Ended", args[1])
		return nil
	}
	list, err := st.ListSessions("")
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "SESSION\tKEY\tMODEL\tTURNS\tLAST USED\tFOLDER")
	for _, s := range list {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\t%s\n", s.ID, s.KeyID, s.Model, s.Turns, s.LastUsedAt.Format("2006-01-02 15:04"), s.Cwd)
	}
	return tw.Flush()
}

func logsCmd(args []string) error {
	fs := flag.NewFlagSet("logs", flag.ExitOnError)
	limit := fs.Int("limit", 50, "rows to show")
	errorsOnly := fs.Bool("errors", false, "only failed requests")
	fs.Parse(args)
	_, st, _, err := openStore()
	if err != nil {
		return err
	}
	defer st.Close()
	rows, err := st.Logs(store.LogFilter{Limit: *limit, ErrorsOnly: *errorsOnly})
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(os.Stdout, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "TIME\tKEY\tMODEL\tSTATUS\tMS\tIN\tOUT\tERROR")
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%d\t%d\t%d\t%s\n", time.UnixMilli(r.TS).Format("01-02 15:04:05"), r.KeyName, r.Model,
			r.Status, r.LatencyMS, r.InputTokens, r.OutputTokens, truncate(r.ErrorMessage, 60))
	}
	return tw.Flush()
}

func truncate(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > n {
		return s[:n-1] + "…"
	}
	return s
}

func serviceCmd(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: agid service install | uninstall | status | restart [--if-running]")
	}
	switch args[0] {
	case "install":
		install := serviceInstaller()
		if install == nil {
			return errors.New("in a container SubsRelay runs as the container's main process (`agid serve`), not as a background service")
		}
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		ctx := context.Background()
		old, up := setup.Instance(ctx, cfg)
		if err := install(); err != nil {
			return err
		}
		if !setup.WaitRestarted(ctx, cfg, old, up, restartWait) {
			return fmt.Errorf("SubsRelay hasn't answered at %s since it was started in the background; see `agid service status`", setup.BaseURL(cfg))
		}
		fmt.Println("SubsRelay now runs in the background and starts when you log in.")
	case "uninstall":
		if err := service.Uninstall(); err != nil {
			return err
		}
		_ = service.RemoveShortcut()
		fmt.Println("Background service removed.")
	case "status":
		out, err := service.Status()
		fmt.Println(out)
		return err
	case "restart":
		// --if-running: the installers' "after an update" restart, which leaves a stopped SubsRelay stopped.
		if len(args) > 1 && args[1] == "--if-running" {
			return restartRunning(context.Background())
		}
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		restarted, err := restartAndWait(context.Background(), cfg)
		if err != nil {
			return err
		}
		if !restarted {
			fmt.Println("SubsRelay isn't set up to run in the background. Start it with `agid service install`.")
			return nil
		}
		fmt.Println("Restarted SubsRelay in the background.")
	default:
		return fmt.Errorf("unknown service command %q", args[0])
	}
	return nil
}
