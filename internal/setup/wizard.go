package setup

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/lipgloss"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/dashboard"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/managed"
	"github.com/lab47x/agenticid/internal/policy"
	"github.com/lab47x/agenticid/internal/provider"
)

var (
	title = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("#D97757"))
	okS   = lipgloss.NewStyle().Foreground(lipgloss.Color("#2B8A4B")).Render("✓")
	badS  = lipgloss.NewStyle().Foreground(lipgloss.Color("#C2362B")).Render("✗")
	offS  = lipgloss.NewStyle().Foreground(lipgloss.Color("#8A8A85")).Render("○") // not set up yet: nothing wrong
	dim   = lipgloss.NewStyle().Foreground(lipgloss.Color("#8A8A85"))
	bold  = lipgloss.NewStyle().Bold(true)
)

// Options control the wizard.
type Options struct {
	NonInteractive bool
	Rediscover     bool
	// ServiceInstall starts SubsRelay in the background with the saved
	// settings, restarting it if it runs, and has it start at login. nil
	// where there is no background service, as in Docker.
	ServiceInstall func() error
	// OpenDashboard prints, and opens in the browser, a one-time sign-in
	// link to the dashboard.
	OpenDashboard func() error
	// ServeHere runs SubsRelay in this terminal until it is stopped, for when
	// it can't run in the background.
	ServeHere func() error
	// FinishHere links this computer and creates a first key in the terminal,
	// for a computer whose browser is elsewhere, such as over SSH.
	FinishHere func() error
}

// Wizard is the first-run (and re-run) setup.
type Wizard struct {
	opts    Options
	cfg     *config.Config
	sec     *config.Secrets
	ctx     context.Context
	claude  provider.Readiness
	codex   provider.Readiness
	agy     provider.Readiness
	orReady bool
	// goos is the operating system; empty means this one. Tests set it.
	goos  string
	found []provider.FoundSource // model servers found that are not sources yet
	// pick asks which providers to use and step sets one up; nil means the
	// interactive prompts. Tests replace them.
	pick func(chosen *[]string) error
	step func(name string) outcome
	// fresh: this is the first setup, with no config.toml before it.
	fresh bool
}

// outcome is how one provider's setup ended.
type outcome int

const (
	off  outcome = iota // skipped or failed: the provider stays off
	on                  // ready to use
	back                // the Owner wants to choose providers again
)

// goBack is the choice, offered at each provider's prompts, that returns to
// the provider list.
const goBack = "back"

// choose asks title with options plus a way back to the provider list, and
// returns the value picked: goBack for the way back, and "" when the prompt
// was cancelled. value is the one highlighted first; "" means the first.
func choose(title, description, value string, options ...huh.Option[string]) string {
	if value == "" {
		value = options[0].Value
	}
	options = append(options, huh.NewOption("Back to the provider list", goBack))
	if err := huh.NewSelect[string]().Title(title).Description(description).Options(options...).Value(&value).Run(); err != nil {
		return ""
	}
	return value
}

// Run executes the wizard and saves the configuration.
func Run(ctx context.Context, opts Options) error {
	w := &Wizard{opts: opts, ctx: ctx}
	var err error
	if config.Exists() {
		if w.cfg, err = config.Load(); err != nil {
			return err
		}
	} else {
		w.cfg, w.fresh = InitialConfig(), true
	}
	if opts.Rediscover {
		w.cfg.Claude.Binary, w.cfg.Codex.Binary, w.cfg.Antigravity.Binary = "", "", ""
	}
	if w.sec, err = config.LoadSecrets(); err != nil {
		return err
	}
	if opts.NonInteractive {
		return w.runNonInteractive()
	}
	return w.runInteractive()
}

func say(format string, a ...any) { fmt.Printf(format+"\n", a...) }

// freePort moves a first setup to another port when another program holds
// the default one, so SubsRelay can start. A setup that changes an existing
// config.toml keeps its address: programs already call it.
func (w *Wizard) freePort() {
	if !w.fresh {
		return
	}
	if old := FreePort(w.ctx, w.cfg); old != "" {
		_, p, _ := net.SplitHostPort(old)
		say("%s Port %s is in use by another program, so SubsRelay will use %s instead.", okS, p, BaseURL(w.cfg))
	}
}

// policy is the run policy for the configuration being edited.
func (w *Wizard) policy() *policy.Policy { return policy.New(w.cfg, config.Home()) }

func (w *Wizard) detect() {
	if w.opts.NonInteractive {
		reg := provider.NewRegistry(w.cfg, w.sec)
		w.claude = reg.Check(w.ctx, provider.NameClaude)
		w.codex = reg.Check(w.ctx, provider.NameCodex)
	} else {
		w.claude = w.check(provider.NameClaude)
		w.codex = w.check(provider.NameCodex)
	}
	w.agy = w.agyCheck()
	w.found = nil
	for _, f := range findSources(w.ctx) {
		if !w.hasSourceAt(f.BaseURL) {
			w.found = append(w.found, f)
		}
	}
}

// findSources looks for model servers; tests replace it.
var findSources = provider.FindSources

// hasSourceAt reports whether a Local model source already uses url.
func (w *Wizard) hasSourceAt(url string) bool {
	for _, s := range w.cfg.Local {
		if strings.TrimRight(s.BaseURL, "/") == strings.TrimRight(url, "/") {
			return true
		}
	}
	return false
}

// sourceValue is a Local model source's value in the provider choice.
func sourceValue(name string) string { return "source:" + name }

// chooseSources keeps the existing sources that were chosen and adds the
// found servers that were chosen, under their suggested names (or the
// first free name after them).
func (w *Wizard) chooseSources(chosen func(string) bool) {
	var keep []config.LocalSource
	for _, s := range w.cfg.Local {
		if chosen(sourceValue(s.Name)) {
			keep = append(keep, s)
		} else {
			delete(w.sec.SourceKeys, s.Name)
		}
	}
	w.cfg.Local = keep
	for _, f := range w.found {
		if !chosen(sourceValue(f.Name)) {
			continue
		}
		name := f.Name
		for i := 2; w.cfg.Source(name) != nil; i++ {
			name = fmt.Sprintf("%s%d", f.Name, i)
		}
		w.cfg.Local = append(w.cfg.Local, config.LocalSource{Name: name, BaseURL: f.BaseURL})
		say("  %s %s models are offered as %s/<model>", okS, f.Kind, name)
	}
}

// check checks a CLI as the configuration being edited would run it.
func (w *Wizard) check(name string) provider.Readiness {
	if name == provider.NameCodex {
		return provider.CheckCLI(w.ctx, name, w.cfg.Codex.Binary, w.cfg.CodexManaged(), w.cfg.CodexSettingsDir())
	}
	return provider.CheckCLI(w.ctx, name, w.cfg.Claude.Binary, w.cfg.ClaudeManaged(), w.cfg.ClaudeSettingsDir())
}

// agyCheck checks Antigravity as the configuration being edited would run
// it. It never starts a sign-in.
func (w *Wizard) agyCheck() provider.Readiness {
	return w.antigravity().Check(w.ctx)
}

func (w *Wizard) antigravity() *provider.Antigravity {
	return &provider.Antigravity{Binary: w.cfg.Antigravity.Binary, SettingsDir: w.cfg.AntigravitySettingsDir(), GOOS: w.goos}
}

// agyOffered reports whether Antigravity can be offered on this machine.
func (w *Wizard) agyOffered() bool {
	goos := w.goos
	if goos == "" {
		goos = runtime.GOOS
	}
	return goos != "darwin"
}

// installCopy installs SubsRelay's own copy of a CLI and switches the
// configuration to it.
func (w *Wizard) installCopy(name string) bool {
	v, err := installCopy(w.ctx, name)
	if err != nil {
		say("  %s Install failed: %v", badS, err)
		return false
	}
	w.setManaged(name, true)
	say("  %s Installed SubsRelay's own copy of %s %s", okS, managed.Label(name), v)
	return true
}

// setManaged switches a CLI to SubsRelay's own copy, or back to the user's
// install.
func (w *Wizard) setManaged(name string, on bool) {
	if name == provider.NameCodex {
		w.cfg.Codex.Managed, w.cfg.Codex.Binary = on, ""
	} else {
		w.cfg.Claude.Managed, w.cfg.Claude.Binary = on, ""
	}
}

// useCLI records the CLI the check found, so runs use the same one. A
// managed copy is found again on each run, since updates change its path.
func (w *Wizard) useCLI(name string, st provider.Readiness) {
	if st.Managed {
		return
	}
	if name == provider.NameCodex {
		if w.cfg.Codex.Binary == "" {
			w.cfg.Codex.Binary, w.cfg.Codex.DetectedBinary = st.Path, st.Path
		}
	} else {
		if w.cfg.Claude.Binary == "" {
			w.cfg.Claude.Binary, w.cfg.Claude.DetectedBinary = st.Path, st.Path
		}
	}
}

// settingsDir is the settings folder AgenticID runs a CLI with, where its
// sign-in for AgenticID goes.
func (w *Wizard) settingsDir(name string) string {
	if name == provider.NameCodex {
		return w.cfg.CodexSettingsDir()
	}
	return w.cfg.ClaudeSettingsDir()
}

// mark is ✓ for a provider runs can use, ○ for one simply not set up yet
// (not installed, not signed in, or not offered here), and ✗ for a problem to
// fix, such as a version that is too old or a launcher SubsRelay refuses.
func mark(s provider.Readiness) string {
	switch {
	case s.Ready:
		return okS
	case s.TooOld:
		return badS
	case s.Path == "" && s.Detail != "not installed" && s.Detail != provider.AntigravityOnMac:
		return badS
	}
	return offS
}

func line(s provider.Readiness, label string) string {
	mark := mark(s)
	ver := ""
	if s.Version != "" {
		ver = " " + s.Version
	}
	return fmt.Sprintf("  %s %-12s%s  %s", mark, label, dim.Render(ver), dim.Render(s.Detail))
}

func (w *Wizard) runInteractive() error {
	fmt.Println()
	say(title.Render("SubsRelay setup"))
	say("Connect your Claude Code, Codex, Antigravity, ChatGPT, OpenRouter and local model accounts, then create API keys for your own programs.")
	say(dim.Render("At least one provider is required; the others are optional and can be added later with `agid providers`."))
	fmt.Println()
	w.detect()
	say(bold.Render("Found on this machine"))
	say(line(w.claude, "Claude Code"))
	say(line(w.codex, "Codex"))
	say(line(w.agy, "Antigravity"))
	orMark := offS
	if w.sec.OpenRouterKey != "" {
		orMark = okS
	}
	say("  %s %-12s  %s", orMark, "OpenRouter", dim.Render(map[bool]string{true: "API key saved", false: "not set up"}[w.sec.OpenRouterKey != ""]))
	gptMark, gptDetail := offS, "not signed in"
	if c := chatgptSaved(config.Home()); c != nil && c.ClientID != "" {
		gptMark, gptDetail = okS, "signed in as "+c.Email
	}
	say("  %s %-12s  %s", gptMark, "ChatGPT", dim.Render(gptDetail))
	for _, src := range w.cfg.Local {
		say("  %s %-12s  %s", okS, src.Name, dim.Render("local model source at "+src.BaseURL))
	}
	for _, f := range w.found {
		say("  %s %-12s  %s", okS, f.Kind, dim.Render(fmt.Sprintf("%d models at %s", len(f.Models), f.BaseURL)))
	}
	fmt.Println()

	chosen := []string{}
	if w.cfg.Claude.Enabled || w.claude.Path != "" {
		chosen = append(chosen, provider.NameClaude)
	}
	if w.cfg.Codex.Enabled || w.codex.Path != "" {
		chosen = append(chosen, provider.NameCodex)
	}
	if w.agyOffered() && (w.cfg.Antigravity.Enabled || w.agy.Path != "") {
		chosen = append(chosen, provider.NameAntigravity)
	}
	if w.cfg.OpenRouter.Enabled {
		chosen = append(chosen, provider.NameOpenRouter)
	}
	if w.cfg.ChatGPT.Enabled {
		chosen = append(chosen, provider.NameChatGPT)
	}
	options := []huh.Option[string]{
		huh.NewOption("Claude Code (your Claude subscription)", provider.NameClaude),
		huh.NewOption("Codex (your ChatGPT subscription)", provider.NameCodex),
	}
	if w.agyOffered() {
		options = append(options, huh.NewOption("Antigravity (Google's agy CLI, with your Google account)", provider.NameAntigravity))
	}
	options = append(options,
		huh.NewOption("OpenRouter (API key, for other models)", provider.NameOpenRouter),
		huh.NewOption("ChatGPT (Sign in with ChatGPT: your plan as a plain model, with your program's tools)", provider.NameChatGPT),
	)
	for _, src := range w.cfg.Local {
		options = append(options, huh.NewOption(fmt.Sprintf("%s (local models, as %s/<model>)", src.Name, src.Name), sourceValue(src.Name)))
		chosen = append(chosen, sourceValue(src.Name))
	}
	for _, f := range w.found {
		options = append(options, huh.NewOption(fmt.Sprintf("%s (your local models, as %s/<model>)", f.Kind, f.Name), sourceValue(f.Name)))
		chosen = append(chosen, sourceValue(f.Name))
	}
	if len(chosen) == 0 {
		chosen = []string{provider.NameClaude}
	}
	if w.pick == nil {
		w.pick = func(chosen *[]string) error {
			return huh.NewForm(huh.NewGroup(
				huh.NewMultiSelect[string]().
					Title("Which providers do you want to use?").
					Description("Space to toggle, Enter to continue. Pick at least one. Each provider's questions can bring you back here. Add other model servers later with `agid sources add`.").
					Options(options...).
					Validate(func(v []string) error {
						if len(v) == 0 {
							return errors.New("pick at least one provider")
						}
						return nil
					}).
					Value(chosen),
			)).Run()
		}
	}
	has, err := w.chooseProviders(chosen)
	if err != nil {
		return err
	}
	w.chooseSources(has)
	if len(w.cfg.EnabledProviders()) == 0 {
		return errors.New("no provider is ready yet. Fix the step that failed above, then run `agid setup` again")
	}

	// The rest is set up in the dashboard. A first setup keeps the defaults: the working folder
	// in the data folder, this computer only, and sign-in by one-time links.
	if err := w.policy().CheckConfig(); err != nil {
		return fmt.Errorf("config.toml: %w", err)
	}
	w.freePort()
	if err := w.cfg.Save(); err != nil {
		return err
	}
	if err := w.sec.Save(); err != nil {
		return err
	}
	if err := os.MkdirAll(w.cfg.Workspace, 0o700); err != nil {
		return err
	}
	fmt.Println()
	say("%s Saved settings to %s", okS, config.Path("config.toml"))
	return w.finish()
}

// finish starts SubsRelay in the background with the saved settings, set to
// start at login, and opens the dashboard, where the rest is set up: linking
// this computer, API keys, test prompts, the working folder and a dashboard
// password. Where it can't run in the background, it offers to run here.
func (w *Wizard) finish() error {
	fmt.Println()
	if w.opts.ServiceInstall == nil {
		say("Start SubsRelay with %s (in Docker: %s), then run %s to finish setting up in the dashboard.",
			bold.Render("agid serve"), bold.Render("docker compose restart agenticid"), bold.Render("agid dashboard"))
		return nil
	}
	if PortTakenByOther(w.ctx, w.cfg) {
		say("  %s %v.", badS, ListenError(w.ctx, w.cfg, syscall.EADDRINUSE))
		return nil
	}
	say("Starting SubsRelay in the background. It starts again when you log in; turn that off in the dashboard's Settings.")
	// A SubsRelay already running is restarted with the saved settings: wait
	// for the new one, not an answer from the one it replaces.
	old, up := Instance(w.ctx, w.cfg)
	if err := w.opts.ServiceInstall(); err != nil {
		say("  %s SubsRelay couldn't start in the background: %v", badS, err)
		if w.opts.ServeHere == nil {
			say("Start it with %s, then run %s.", bold.Render("agid serve"), bold.Render("agid dashboard"))
			return nil
		}
		here := true
		if err := huh.NewConfirm().Title("Run SubsRelay in this window instead?").
			Description("Keep this window open while you use it. Press Ctrl+C or close it to stop SubsRelay.").
			Affirmative("Run it here").Negative("Not now").Value(&here).Run(); err != nil {
			return err
		}
		if !here {
			say("Start it later with %s, then run %s.", bold.Render("agid serve"), bold.Render("agid dashboard"))
			return nil
		}
		return w.opts.ServeHere()
	}
	if !WaitRestarted(w.ctx, w.cfg, old, up, 30*time.Second) {
		say("  %s SubsRelay hasn't answered at %s yet. See %s, then run %s.", badS, BaseURL(w.cfg),
			bold.Render("agid service status"), bold.Render("agid dashboard"))
		return nil
	}
	say("  %s SubsRelay is running at %s", okS, BaseURL(w.cfg))
	fmt.Println()
	if Headless() && w.opts.FinishHere != nil {
		// No browser here: the dashboard is only a tunnel away, but the
		// terminal can do the two steps that matter now.
		where := "here"
		desc := "No browser on this computer. The dashboard can be opened from your own computer through an SSH tunnel."
		if err := huh.NewSelect[string]().Title("Link this computer and create an API key").Description(desc).
			Options(huh.NewOption("Here in the terminal", "here"),
				huh.NewOption("In the dashboard, from my own computer", "dashboard")).
			Value(&where).Run(); err != nil {
			return err
		}
		if where == "here" {
			return w.opts.FinishHere()
		}
	}
	say("%s link this computer to your SubsRelay account and create an API key for each program.",
		bold.Render("Next, in the dashboard:"))
	if w.opts.OpenDashboard == nil {
		return nil
	}
	return w.opts.OpenDashboard()
}

// Running reports whether SubsRelay answers at the address in cfg now.
func Running(ctx context.Context, cfg *config.Config) bool {
	return WaitReady(ctx, cfg, 0)
}

// probeClient asks SubsRelay's /healthz. With TLS, SubsRelay's certificate is
// often self-signed or made for a host name, which the usual check refuses for
// 127.0.0.1, so it is accepted only when it is the certificate in cfg.TLSCert:
// the answer still comes from this SubsRelay, and no other certificate passes.
func probeClient(cfg *config.Config) *http.Client {
	c := &http.Client{Timeout: 2 * time.Second}
	if cfg.TLSCert == "" {
		return c
	}
	var leaf []byte // the first certificate in the file is SubsRelay's own
	if b, err := os.ReadFile(cfg.TLSCert); err == nil {
		for rest := b; ; {
			var blk *pem.Block
			if blk, rest = pem.Decode(rest); blk == nil || blk.Type == "CERTIFICATE" {
				if blk != nil {
					leaf = blk.Bytes
				}
				break
			}
		}
	}
	c.Transport = &http.Transport{TLSClientConfig: &tls.Config{
		InsecureSkipVerify: true, // replaced by VerifyConnection
		VerifyConnection: func(cs tls.ConnectionState) error {
			if leaf == nil || len(cs.PeerCertificates) == 0 || !bytes.Equal(cs.PeerCertificates[0].Raw, leaf) {
				return errors.New("not the certificate in tls_cert")
			}
			return nil
		},
	}}
	return c
}

// WaitReady waits up to d for SubsRelay to answer at the address in cfg.
func WaitReady(ctx context.Context, cfg *config.Config, d time.Duration) bool {
	return waitHealth(ctx, cfg, d, 500*time.Millisecond, func(_ string, up bool) bool { return up })
}

// Instance asks the SubsRelay at the address in cfg which process answers.
// It reports that process's instance (empty from versions before 1.1.1,
// which don't say) and whether anything answered.
func Instance(ctx context.Context, cfg *config.Config) (string, bool) {
	inst, up := healthz(ctx, probeClient(cfg), healthzURL(cfg))
	return inst, up
}

// WaitRestarted waits up to d for a SubsRelay other than the one Instance
// found before a restart (old, and whether it answered) to answer. The one
// being replaced can answer for a few seconds after the restart was asked
// for, so an answer from it doesn't count. Anything that answers after
// SubsRelay was seen down is the new one, which is how two versions that
// don't report an instance are told apart.
func WaitRestarted(ctx context.Context, cfg *config.Config, old string, wasUp bool, d time.Duration) bool {
	down := !wasUp
	return waitHealth(ctx, cfg, d, 200*time.Millisecond, func(inst string, up bool) bool {
		if !up {
			down = true
			return false
		}
		return down || inst != old
	})
}

// waitHealth asks /healthz every interval for up to d, until done says the
// answer (the instance, and whether anything answered) is the one wanted.
func waitHealth(ctx context.Context, cfg *config.Config, d, interval time.Duration, done func(inst string, up bool) bool) bool {
	url, client := healthzURL(cfg), probeClient(cfg)
	deadline := time.Now().Add(d)
	for {
		if done(healthz(ctx, client, url)) {
			return true
		}
		if time.Now().After(deadline) {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(interval):
		}
	}
}

func healthzURL(cfg *config.Config) string {
	return strings.TrimSuffix(BaseURL(cfg), "/v1") + "/healthz"
}

// healthz asks url once: whether SubsRelay answered, and the instance it
// reported.
func healthz(ctx context.Context, client *http.Client, url string) (string, bool) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", false
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", false
	}
	var body struct {
		Instance string `json:"instance"`
	}
	_ = json.NewDecoder(io.LimitReader(resp.Body, 1<<10)).Decode(&body)
	return body.Instance, true
}

// chooseProviders asks which providers to use, starting from chosen, and
// sets each one up in turn. A provider's prompts can go back to the list,
// with the last choice kept; a provider made ready in this run is not set up
// again. It returns a test of whether a value was chosen, for chooseSources.
func (w *Wizard) chooseProviders(chosen []string) (func(string) bool, error) {
	if w.step == nil {
		w.step = w.setupProvider
	}
	ready := map[string]bool{}
	for {
		if err := w.pick(&chosen); err != nil {
			return nil, err
		}
		w.cfg.Claude.Enabled, w.cfg.Codex.Enabled, w.cfg.OpenRouter.Enabled, w.cfg.ChatGPT.Enabled = false, false, false, false
		w.cfg.Antigravity.Enabled = false
		again := false
		for _, name := range []string{provider.NameClaude, provider.NameCodex, provider.NameAntigravity, provider.NameOpenRouter, provider.NameChatGPT} {
			if !slices.Contains(chosen, name) {
				continue
			}
			if !ready[name] {
				switch w.step(name) {
				case on:
					ready[name] = true
				case back:
					again = true
				}
			}
			if again {
				break
			}
			w.enable(name, ready[name])
		}
		if !again {
			return func(n string) bool { return slices.Contains(chosen, n) }, nil
		}
		fmt.Println()
	}
}

// setupProvider sets up one provider interactively.
func (w *Wizard) setupProvider(name string) outcome {
	switch name {
	case provider.NameClaude, provider.NameCodex:
		return w.setupCLI(name)
	case provider.NameAntigravity:
		return w.setupAntigravity()
	case provider.NameOpenRouter:
		return w.setupOpenRouter()
	case provider.NameChatGPT:
		return w.setupChatGPT()
	}
	return off
}

// enable turns a provider on or off in the configuration being edited.
func (w *Wizard) enable(name string, on bool) {
	switch name {
	case provider.NameClaude:
		w.cfg.Claude.Enabled = on
	case provider.NameCodex:
		w.cfg.Codex.Enabled = on
	case provider.NameAntigravity:
		w.cfg.Antigravity.Enabled = on
	case provider.NameOpenRouter:
		w.cfg.OpenRouter.Enabled = on
	case provider.NameChatGPT:
		w.cfg.ChatGPT.Enabled = on
	}
}

// signInChoices is the options of setup's one sign-in question for a CLI, and
// the one picked first: keep what works now (the current sign-in, or the saved
// API key, whichever the CLI uses), else an API key if it used one, else the
// plan sign-in.
func signInChoices(name, auth string, signedIn, savedKey bool, detail string) ([]huh.Option[string], string) {
	planLabel := "Sign in with my Claude subscription (recommended)"
	keyLabel := "Use an Anthropic API key (billed per token)"
	if name == provider.NameCodex {
		planLabel, keyLabel = "Sign in with ChatGPT (recommended)", "Use an OpenAI API key (billed per token)"
	}
	var opts []huh.Option[string]
	value := "subscription"
	switch {
	case auth == "subscription" && signedIn:
		opts, value = append(opts, huh.NewOption("Keep the current sign-in: "+detail, "keep")), "keep"
	case auth == "api_key" && savedKey:
		opts, value = append(opts, huh.NewOption("Keep the saved API key", "keep")), "keep"
	case auth == "api_key":
		value = "api_key"
	}
	opts = append(opts, huh.NewOption(planLabel, "subscription"), huh.NewOption(keyLabel, "api_key"),
		huh.NewOption("Not now: leave "+managed.Label(name)+" off", "skip"))
	return opts, value
}

// setupCLI installs (if needed) and signs in to Claude Code or Codex.
func (w *Wizard) setupCLI(name string) outcome {
	label := managed.Label(name)
	dir := w.settingsDir(name)
	st := w.claude
	if name == provider.NameCodex {
		st = w.codex
	}
	fmt.Println()
	say(bold.Render(label))

	if st.Path == "" || (st.TooOld && !st.Managed) {
		if st.Detail != "" && st.Detail != "not installed" {
			say("  %s %s", badS, st.Detail)
		}
		title := label + " is not installed. Install SubsRelay's own copy now?"
		if st.Path != "" {
			title = "Install SubsRelay's own, up-to-date copy of " + label + "?"
		}
		switch choose(title, copyNote(name), "",
			huh.NewOption("Install it", "install"), huh.NewOption("Skip "+label+" for now", "skip")) {
		case goBack:
			return back
		case "install":
		default:
			say("  %s Skipped. Install or update %s yourself, then run `agid setup` again.", offS, label)
			return off
		}
		if !w.installCopy(name) {
			return off
		}
		st = w.check(name)
		if st.Path == "" {
			say("  %s %s", badS, st.Detail)
			return off
		}
	}
	if st.TooOld {
		say("  %s %s", badS, st.Detail)
		return off
	}

	auth := "subscription"
	if name == provider.NameClaude && w.cfg.Claude.Auth != "" {
		auth = w.cfg.Claude.Auth
	} else if name == provider.NameCodex && w.cfg.Codex.Auth != "" {
		auth = w.cfg.Codex.Auth
	}
	savedKey := w.sec.AnthropicAPIKey
	if name == provider.NameCodex {
		savedKey = w.sec.CodexAPIKey
	}
	headless := Headless()
	step := LoginClaude(st.Path, dir)
	if name == provider.NameCodex {
		step = LoginCodex(st.Path, dir, headless)
	}

	// One question: how it signs in. Picking the sign-in starts it.
	opts, value := signInChoices(name, auth, st.SignedIn, savedKey != "", st.Detail)
	desc := "SubsRelay keeps its own " + label + " sign-in, apart from yours, so your personal settings, instructions and history stay out of API runs."
	if !st.SignedIn {
		if headless {
			desc += " Signing in runs `" + step.Display + "`: open the link it prints on any device, sign in, and paste the code back if asked."
		} else {
			desc += " Signing in runs `" + step.Display + "`, which opens the sign-in page in your browser."
		}
	}
	choice := choose("How should "+label+" sign in for SubsRelay?", desc, value, opts...)
	switch {
	case choice == goBack:
		return back
	case choice == "keep" && auth == "api_key":
		w.useCLI(name, st)
		say("  %s %s will use the saved API key", okS, label)
		return on
	case choice == "api_key":
		key := ""
		if err := huh.NewInput().Title("Paste the API key").EchoMode(huh.EchoModePassword).Value(&key).
			Validate(func(s string) error {
				if strings.TrimSpace(s) == "" {
					return errors.New("required")
				}
				return nil
			}).Run(); err != nil {
			return off
		}
		if name == provider.NameClaude {
			w.sec.AnthropicAPIKey, w.cfg.Claude.Auth = strings.TrimSpace(key), "api_key"
		} else {
			w.sec.CodexAPIKey, w.cfg.Codex.Auth = strings.TrimSpace(key), "api_key"
		}
		w.useCLI(name, st)
		say("  %s %s will use the API key", okS, label)
		return on
	case choice != "keep" && choice != "subscription":
		say("  %s %s stays off for now. Turn it on later with `agid setup` or `agid login %s`.", offS, label, name)
		return off
	}

	if name == provider.NameClaude {
		w.cfg.Claude.Auth = "subscription"
	} else {
		w.cfg.Codex.Auth = "subscription"
	}
	w.useCLI(name, st)
	for attempt := 0; !st.SignedIn && attempt < 3; attempt++ {
		if attempt > 0 {
			v := choose("Sign-in didn't finish. Try again?", "", "",
				huh.NewOption("Try again", "yes"), huh.NewOption("Not now", "no"))
			if v == goBack {
				return back
			}
			if v != "yes" {
				break
			}
		}
		if err := step.Run(); err != nil {
			say("  %s Sign-in did not finish: %v", badS, err)
		}
		st = w.check(name)
	}
	if !st.SignedIn {
		say("  %s %s is not signed in for SubsRelay, so it stays off. Run `agid login %s`, then `agid providers`.", badS, label, name)
		return off
	}
	say("  %s %s %s", okS, label, st.Detail)
	if name == provider.NameClaude {
		w.claude = st
	} else {
		w.codex = st
	}
	return on
}

// setupAntigravity signs Antigravity in for SubsRelay, in its own home
// folder. SubsRelay does not install agy; agy prints a sign-in address for
// the Owner to open, and never opens a browser itself.
func (w *Wizard) setupAntigravity() outcome {
	fmt.Println()
	say(bold.Render("Antigravity"))
	st := w.agy
	switch {
	case st.Path == "":
		say("  %s %s. Install Antigravity's CLI from %s, then run `agid login antigravity`.", badS, st.Detail, antigravityInstallURL)
		return off
	case st.TooOld:
		say("  %s %s", badS, st.Detail)
		return off
	}
	if w.cfg.Antigravity.Binary == "" {
		w.cfg.Antigravity.Binary, w.cfg.Antigravity.DetectedBinary = st.Path, st.Path
	}
	if !st.SignedIn {
		dir := w.cfg.AntigravitySettingsDir()
		say(dim.Render("  SubsRelay keeps its own Antigravity sign-in, in " + dir + ", apart from yours."))
		v := choose("Sign in to Antigravity for SubsRelay now?",
			"Runs `agy login --no-browser`. It prints a Google sign-in address: open it in your browser, sign in, and paste the code back here.", "",
			huh.NewOption("Sign in now", "yes"), huh.NewOption("Not now", "no"))
		if v == goBack {
			return back
		}
		if v != "yes" {
			say("  %s Antigravity stays off for now. Turn it on later with `agid login antigravity`.", offS)
			return off
		}
		step := LoginAntigravity(st.Path, dir)
		if err := step.Run(); err != nil {
			say("  %s `%s` failed: %v", badS, step.Display, err)
		}
		if st = w.agyCheck(); !st.SignedIn {
			say("  %s Antigravity is still not signed in for SubsRelay (%s). Run `agid login antigravity` later.", badS, st.Detail)
			return off
		}
	}
	w.agy = st
	say("  %s Antigravity %s", okS, st.Detail)
	return on
}

// antigravityInstallURL is where Google explains how to install agy.
const antigravityInstallURL = "https://antigravity.google/docs/getting-started"

func (w *Wizard) setupOpenRouter() outcome {
	fmt.Println()
	say(bold.Render("OpenRouter"))
	method := "oauth"
	if w.sec.OpenRouterKey != "" {
		method = "keep"
	}
	opts := []huh.Option[string]{
		huh.NewOption("Sign in with OpenRouter (creates a key for SubsRelay)", "oauth"),
		huh.NewOption("Paste an existing API key", "paste"),
	}
	if w.sec.OpenRouterKey != "" {
		opts = append([]huh.Option[string]{huh.NewOption("Keep the saved key", "keep")}, opts...)
	}
	switch method = choose("How do you want to connect OpenRouter?", "", method, opts...); method {
	case goBack:
		return back
	case "":
		return off
	}
	key := w.sec.OpenRouterKey
	switch method {
	case "oauth":
		k, err := OpenRouterOAuth(w.ctx, Headless(), func(url string) (string, error) {
			say("Open this link on any device, approve access, then copy the code OpenRouter shows:\n  %s", url)
			code := ""
			err := huh.NewInput().Title("Paste the code").Value(&code).Run()
			return strings.TrimSpace(code), err
		})
		if err != nil {
			say("  %s %v", badS, err)
			return off
		}
		key = k
	case "paste":
		if err := huh.NewInput().Title("Paste your OpenRouter API key").Description("Create one at https://openrouter.ai/keys").
			EchoMode(huh.EchoModePassword).Value(&key).Run(); err != nil {
			return off
		}
		key = strings.TrimSpace(key)
	}
	or := &provider.OpenRouter{BaseURL: w.cfg.OpenRouter.BaseURL, Key: key}
	ctx, cancel := context.WithTimeout(w.ctx, 20*time.Second)
	info, err := or.CheckKey(ctx)
	cancel()
	if err != nil {
		say("  %s %v", badS, err)
		return off
	}
	w.sec.OpenRouterKey = key
	say("  %s Key works%s", okS, dim.Render(fmt.Sprintf(" (used $%.2f so far)", info.Usage)))

	ctx, cancel = context.WithTimeout(w.ctx, 30*time.Second)
	models, err := or.ListModels(ctx)
	cancel()
	if err != nil || len(models) == 0 {
		say("  %s Could not load the model list (%v). Add model ids to config.toml under [openrouter] models.", badS, err)
		if len(w.cfg.OpenRouter.Models) > 0 {
			return on
		}
		return off
	}
	sort.Slice(models, func(i, j int) bool { return models[i].ID < models[j].ID })
	selected := append([]string{}, w.cfg.OpenRouter.Models...)
	var options []huh.Option[string]
	for _, m := range models {
		label := m.ID
		if p, err := strconv.ParseFloat(m.Pricing.Prompt, 64); err == nil {
			c, _ := strconv.ParseFloat(m.Pricing.Completion, 64)
			label += dim.Render(fmt.Sprintf("  $%.2f / $%.2f per M tokens", p*1e6, c*1e6))
		}
		options = append(options, huh.NewOption(label, m.ID))
	}
	if err := huh.NewMultiSelect[string]().
		Title("Which OpenRouter models should your programs see?").
		Description("Type / to search, Space to toggle, Enter when done.").
		Options(options...).Filterable(true).Height(16).
		Validate(func(v []string) error {
			if len(v) == 0 {
				return errors.New("pick at least one model")
			}
			return nil
		}).
		Value(&selected).Run(); err != nil {
		return off
	}
	w.cfg.OpenRouter.Models = selected
	say("  %s %d OpenRouter models exposed", okS, len(selected))
	w.orReady = true
	return on
}

// PrintKey shows a new key once with connection details.
func PrintKey(cfg *config.Config, name, full string) {
	base := BaseURL(cfg)
	fmt.Println()
	say("%s API key for %s %s", okS, bold.Render(name), dim.Render("(shown once; copy it now)"))
	fmt.Println()
	say("  %s", bold.Render(full))
	fmt.Println()
	say("  Base URL   %s", base)
	say("  Models     GET %s/models lists the ones this key can use", base)
	fmt.Println()
	say(dim.Render("  Any program that works with OpenAI's API can use these. Guides for n8n, the OpenAI SDKs,"))
	say(dim.Render("  LangChain and more: https://docs.subsrelay.com/integrations"))
	say(dim.Render("  For a program in Docker on this computer: https://docs.subsrelay.com/network"))
}

// BaseURL is the address clients should call.
func BaseURL(cfg *config.Config) string { return cfg.BaseURL() }

// ---- non-interactive (Docker, scripts) ----

func (w *Wizard) runNonInteractive() error {
	env := func(k string) string { return strings.TrimSpace(os.Getenv(k)) }
	want := map[string]bool{}
	for _, p := range strings.Split(env("AGID_PROVIDERS"), ",") {
		if p = strings.TrimSpace(p); p != "" {
			want[p] = true
		}
	}
	defaults := len(want) == 0
	if defaults {
		saved := chatgptSaved(config.Home())
		want = map[string]bool{provider.NameClaude: true, provider.NameCodex: true, provider.NameOpenRouter: env("AGID_OPENROUTER_KEY") != "" || w.sec.OpenRouterKey != "",
			provider.NameChatGPT: saved != nil && saved.ClientID != ""}
	} else {
		// Check names before installing or signing anything in, so a typo
		// is reported as one.
		sources := map[string]bool{}
		for _, entry := range splitList(env("AGID_SOURCES")) {
			name, _, _ := strings.Cut(entry, "=")
			sources[strings.TrimSpace(name)] = true
		}
		for name := range want {
			switch name {
			case provider.NameClaude, provider.NameCodex, provider.NameAntigravity, provider.NameOpenRouter, provider.NameChatGPT, "ollama", "lmstudio":
			default:
				if !sources[name] && w.cfg.Source(name) == nil {
					return fmt.Errorf("AGID_PROVIDERS: unknown provider %q. Use claude-code, codex, antigravity, openrouter, chatgpt, ollama, lmstudio or a source name", name)
				}
			}
		}
	}
	if v := env("AGID_WORKSPACE"); v != "" {
		w.cfg.Workspace = policy.ExpandHome(v)
	}
	if err := w.policy().CheckConfig(); err != nil {
		return fmt.Errorf("config.toml: %w", err)
	}
	install := env("AGID_INSTALL") == "1"
	w.detect()
	setupOne := func(name string, st *provider.Readiness) bool {
		if install && (st.Path == "" || (st.TooOld && !st.Managed)) {
			if w.installCopy(name) {
				*st = provider.NewRegistry(w.cfg, w.sec).Check(w.ctx, name)
			}
		}
		say(line(*st, name))
		if st.Path != "" && !st.SignedIn {
			say("    sign in for SubsRelay with `agid login %s`, then run setup again", name)
		}
		return st.Ready
	}
	w.cfg.Claude.Enabled = want[provider.NameClaude] && setupOne(provider.NameClaude, &w.claude)
	if w.cfg.Claude.Enabled {
		w.useCLI(provider.NameClaude, w.claude)
	}
	w.cfg.Codex.Enabled = want[provider.NameCodex] && setupOne(provider.NameCodex, &w.codex)
	if w.cfg.Codex.Enabled {
		w.useCLI(provider.NameCodex, w.codex)
	}
	// Antigravity is never installed here, and signing in needs the
	// Owner at the keyboard, so setup only turns on an agy that is already
	// signed in for SubsRelay. By default it is tried when agy is found.
	if want[provider.NameAntigravity] || (defaults && w.agy.Path != "" && w.agyOffered()) {
		st := w.agy
		say(line(st, provider.NameAntigravity))
		if st.Path != "" && !st.SignedIn && !st.TooOld && w.agyOffered() {
			say("    sign in for SubsRelay with `agid login antigravity`, then run setup again")
		}
		w.cfg.Antigravity.Enabled = st.Ready
		if st.Ready {
			if w.cfg.Antigravity.Binary == "" {
				w.cfg.Antigravity.Binary, w.cfg.Antigravity.DetectedBinary = st.Path, st.Path
			}
		}
	} else {
		w.cfg.Antigravity.Enabled = false
	}
	w.cfg.OpenRouter.Enabled = false
	if want[provider.NameOpenRouter] {
		if k := env("AGID_OPENROUTER_KEY"); k != "" {
			w.sec.OpenRouterKey = k
		}
		if m := env("AGID_OPENROUTER_MODELS"); m != "" {
			w.cfg.OpenRouter.Models = splitList(m)
		}
		w.cfg.OpenRouter.Enabled = w.sec.OpenRouterKey != "" && len(w.cfg.OpenRouter.Models) > 0
		say("  %s openrouter", map[bool]string{true: okS, false: badS}[w.cfg.OpenRouter.Enabled])
	}
	if want[provider.NameChatGPT] {
		// Signing in needs a browser, so here it only uses a saved sign-in.
		st := chatgptCheck(w.ctx, w.cfg)
		w.cfg.ChatGPT.Enabled = st.SignedIn
		say("  %s chatgpt  %s", map[bool]string{true: okS, false: badS}[st.SignedIn], st.Detail)
	} else {
		w.cfg.ChatGPT.Enabled = false
	}
	w.chooseSources(func(v string) bool {
		name := strings.TrimPrefix(v, "source:")
		return want[name] || w.cfg.Source(name) != nil
	})
	for _, k := range []string{"ollama", "lmstudio"} {
		if want[k] && w.cfg.Source(k) == nil {
			say("  %s %s is not running on this machine; start it and run setup again, or set AGID_SOURCES=%s=<url>", badS, k, k)
		}
	}
	for _, entry := range splitList(env("AGID_SOURCES")) {
		name, url, ok := strings.Cut(entry, "=")
		src := config.LocalSource{Name: strings.TrimSpace(name), BaseURL: strings.TrimRight(strings.TrimSpace(url), "/")}
		if !ok {
			return fmt.Errorf("AGID_SOURCES: %q is not name=url", entry)
		}
		if w.cfg.Source(src.Name) != nil {
			continue
		}
		w.cfg.Local = append(w.cfg.Local, src)
		if err := w.cfg.CheckSource(src); err != nil {
			return fmt.Errorf("AGID_SOURCES: %w", err)
		}
		say("  %s %s (%s)", okS, src.Name, src.BaseURL)
	}
	if v := env("AGID_LISTEN"); v != "" {
		w.cfg.Listen = v
	} else {
		w.freePort()
	}
	if v := env("AGID_DASHBOARD_PASSWORD"); v != "" {
		h, err := dashboard.HashPassword(v)
		if err != nil {
			return err
		}
		w.cfg.Dashboard.PasswordHash = h
	}
	if len(w.cfg.EnabledProviders()) == 0 {
		return errors.New("no provider is ready. Sign in first (`agid login claude-code`, `agid login codex`, `agid login antigravity`, `agid login chatgpt`), set AGID_OPENROUTER_KEY and AGID_OPENROUTER_MODELS, or add a local model source (AGID_PROVIDERS=ollama, or AGID_SOURCES=name=url), then run setup again")
	}
	if _, _, err := net.SplitHostPort(w.cfg.Listen); err != nil {
		return fmt.Errorf("listen address %q: %w", w.cfg.Listen, err)
	}
	if err := os.MkdirAll(w.cfg.Workspace, 0700); err != nil {
		return err
	}
	if err := w.cfg.Save(); err != nil {
		return err
	}
	if err := w.sec.Save(); err != nil {
		return err
	}

	say("%s Saved %s with providers: %s", okS, config.Path("config.toml"), strings.Join(w.cfg.EnabledProviders(), ", "))
	if name := env("AGID_FIRST_KEY_NAME"); name != "" {
		kr, err := keys.Open(w.cfg)
		if err != nil {
			return err
		}
		defer kr.Close()
		profile := env("AGID_FIRST_KEY_PROFILE")
		if profile == "" {
			profile = "readonly"
		}
		full, k, err := kr.Issue(name, profile, 0, keys.Local)
		if err != nil {
			return fmt.Errorf("AGID_FIRST_KEY_NAME, AGID_FIRST_KEY_PROFILE: %w", err)
		}
		PrintKey(w.cfg, k.Name, full)
	}
	return nil
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
