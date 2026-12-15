package setup

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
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
	dim   = lipgloss.NewStyle().Foreground(lipgloss.Color("#8A8A85"))
	bold  = lipgloss.NewStyle().Bold(true)
)

// Options control the wizard.
type Options struct {
	NonInteractive bool
	// ServiceInstall installs the background service; nil means "ask".
	ServiceInstall func() error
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
		w.cfg = config.Default()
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

// policy is the run policy for the configuration being edited.
func (w *Wizard) policy() *policy.Policy { return policy.New(w.cfg, config.Home()) }

func (w *Wizard) detect() {
	w.claude = w.check(provider.NameClaude)
	w.codex = w.check(provider.NameCodex)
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
		w.cfg.Codex.Binary = st.Path
	} else {
		w.cfg.Claude.Binary = st.Path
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

func line(s provider.Readiness, label string) string {
	mark := badS
	if s.Ready {
		mark = okS
	}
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
	orMark := badS
	if w.sec.OpenRouterKey != "" {
		orMark = okS
	}
	say("  %s %-12s  %s", orMark, "OpenRouter", dim.Render(map[bool]string{true: "API key saved", false: "not set up"}[w.sec.OpenRouterKey != ""]))
	gptMark, gptDetail := badS, "not signed in"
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

	if err := w.askServer(); err != nil {
		return err
	}
	if err := w.policy().CheckConfig(); err != nil {
		return fmt.Errorf("config.toml: %w", err)
	}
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

	runTest := true
	_ = huh.NewConfirm().Title("Send a short test prompt to each provider?").Value(&runTest).Run()
	if runTest {
		w.testProviders()
	}
	if err := w.firstKey(); err != nil {
		return err
	}
	return w.askService()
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
			say("  %s Skipped. Install or update %s yourself, then run `agid setup` again.", badS, label)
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
	planLabel := "Sign in with my Claude subscription (recommended)"
	keyLabel := "Use an Anthropic API key (billed per token)"
	if name == provider.NameCodex {
		planLabel, keyLabel = "Sign in with ChatGPT (recommended)", "Use an OpenAI API key (billed per token)"
	}
	switch v := choose("How should "+label+" sign in?", "", auth,
		huh.NewOption(planLabel, "subscription"), huh.NewOption(keyLabel, "api_key")); v {
	case goBack:
		return back
	case "subscription", "api_key":
		auth = v
	}

	if auth == "api_key" {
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
	}

	if name == provider.NameClaude {
		w.cfg.Claude.Auth = "subscription"
	} else {
		w.cfg.Codex.Auth = "subscription"
	}
	w.useCLI(name, st)
	if !st.SignedIn {
		say(dim.Render("  SubsRelay keeps its own " + label + " sign-in, apart from yours, so your personal settings,"))
		say(dim.Render("  instructions and history stay out of API runs. It lives in " + dir))
	}
	for attempt := 0; !st.SignedIn && attempt < 3; attempt++ {
		headless := Headless()
		step := LoginClaude(st.Path, dir)
		if name == provider.NameCodex {
			step = LoginCodex(st.Path, dir, headless)
		}
		hint := "Your browser will open the sign-in page."
		if headless {
			hint = "No browser here: open the link it prints on any device, sign in, and paste the code back if asked."
		}
		v := choose("Sign in to "+label+" for SubsRelay now?",
			"Runs `"+step.Display+"` with SubsRelay's settings folder. "+hint, "",
			huh.NewOption("Sign in now", "yes"), huh.NewOption("Not now", "no"))
		if v == goBack {
			return back
		}
		if v != "yes" {
			break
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
	w.cfg.Antigravity.Binary = st.Path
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
			say("  %s Antigravity is not signed in for SubsRelay, so it stays off. Run `agid login antigravity` later.", badS)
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

func (w *Wizard) askServer() error {
	fmt.Println()
	say(bold.Render("Server"))
	ws := w.cfg.Workspace
	listen := w.cfg.Listen
	mode := "local"
	if host, _, _ := net.SplitHostPort(listen); host != "127.0.0.1" && host != "localhost" && host != "::1" {
		mode = "custom"
	}
	pw := ""
	if err := huh.NewForm(
		huh.NewGroup(
			huh.NewInput().Title("Working folder for agent runs").
				Description("Claude Code and Codex run here unless a key's profile names other folders.").Value(&ws).
				Validate(func(s string) error { return w.policy().CheckFolder(s) }),
			huh.NewSelect[string]().Title("Who can reach the API?").Options(
				huh.NewOption("Only this computer (127.0.0.1:8787, recommended)", "local"),
				huh.NewOption("Another address (for example a Docker network or LAN, needs TLS)", "custom"),
			).Value(&mode),
		),
		huh.NewGroup(
			huh.NewInput().Title("Listen address").Description("host:port. Addresses other than localhost need tls_cert and tls_key in config.toml, or `agid serve --allow-insecure-remote` inside Docker.").
				Value(&listen).Validate(func(s string) error { _, _, err := net.SplitHostPort(s); return err }),
		).WithHideFunc(func() bool { return mode == "local" }),
		huh.NewGroup(
			huh.NewInput().Title("Dashboard password (optional)").
				Description("Leave empty to sign in with one-time links from `agid dashboard` instead.").
				EchoMode(huh.EchoModePassword).Value(&pw),
		),
	).WithShowHelp(true).Run(); err != nil {
		return err
	}
	if abs, err := filepath.Abs(policy.ExpandHome(strings.TrimSpace(ws))); err == nil {
		w.cfg.Workspace = abs
	}
	if mode == "local" {
		listen = config.DefaultListen
	}
	w.cfg.Listen = listen
	if pw != "" {
		h, err := dashboard.HashPassword(pw)
		if err != nil {
			return err
		}
		w.cfg.Dashboard.PasswordHash = h
	}
	return nil
}

func (w *Wizard) testProviders() {
	reg := provider.NewRegistry(w.cfg, w.sec)
	grant, err := w.policy().Grant(config.DefaultProfiles()["readonly"], "", "")
	if err != nil {
		say("  %s %v", badS, err)
		return
	}
	test := func(label string, a provider.Agent) {
		if a == nil {
			return
		}
		start := time.Now()
		ctx, cancel := context.WithTimeout(w.ctx, 3*time.Minute)
		defer cancel()
		res, err := a.Run(ctx, provider.Request{Prompt: "Reply with exactly one word: ready", Grant: grant}, func(provider.Event) {})
		if err != nil {
			say("  %s %-11s %v", badS, label, err)
			return
		}
		say("  %s %-11s replied %q in %.1fs", okS, label, strings.TrimSpace(res.Text), time.Since(start).Seconds())
	}
	test("Claude Code", reg.Agent(provider.NameClaude))
	test("Codex", reg.Agent(provider.NameCodex))
	if w.cfg.Antigravity.Enabled {
		test("Antigravity", reg.Agent(provider.NameAntigravity))
	}
	if reg.OpenRouter() != nil && len(w.cfg.OpenRouter.Models) > 0 {
		say("  %s %-11s key verified", okS, "OpenRouter")
	}
	if w.cfg.ChatGPT.Enabled {
		st := chatgptCheck(w.ctx, w.cfg)
		say("  %s %-11s %s", map[bool]string{true: okS, false: badS}[st.Ready], "ChatGPT", st.Detail)
	}
}

func (w *Wizard) firstKey() error {
	kr, err := keys.Open(w.cfg)
	if err != nil {
		return err
	}
	defer kr.Close()
	existing, _ := kr.List()
	create := len(existing) == 0
	if create {
		fmt.Println()
		_ = huh.NewConfirm().Title("Create an API key for one of your programs now?").
			Description("Each program that calls SubsRelay needs its own key. You can also create keys later in the dashboard (`agid dashboard`) or with `agid keys create`.").
			Affirmative("Create one now").Negative("Later, in the dashboard").Value(&create).Run()
		if !create {
			say(dim.Render("  No key yet. Create one in the dashboard (`agid dashboard`) or with `agid keys create --name NAME`."))
		}
	} else {
		_ = huh.NewConfirm().Title(fmt.Sprintf("You have %d API keys. Create another?", len(existing))).Value(&create).Run()
	}
	if !create {
		return nil
	}
	name, profile := "", "readonly"
	var popts []huh.Option[string]
	names := make([]string, 0, len(w.cfg.Profiles))
	for n := range w.cfg.Profiles {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		popts = append(popts, huh.NewOption(n+dim.Render(" - "+w.cfg.Profiles[n].Description), n))
	}
	fmt.Println()
	if err := huh.NewForm(huh.NewGroup(
		huh.NewInput().Title("Name the program that will use this key").
			Description("Any short name you'll recognize later, such as the app or script that calls SubsRelay.").
			Value(&name).Validate(keys.CheckName),
		huh.NewSelect[string]().Title("What may it do?").Options(popts...).Value(&profile),
	)).Run(); err != nil {
		return err
	}
	full, k, err := kr.Issue(name, profile, 0, keys.Local)
	if err != nil {
		return err
	}
	PrintKey(w.cfg, k.Name, full)
	return nil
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
	say("  Models     GET %s/models", base)
	fmt.Println()
	say(dim.Render("  n8n: add a \"Custom Model Endpoint\" (or OpenAI) credential with this base URL and key,"))
	say(dim.Render("  then use the Custom Endpoint Chat Model node. If n8n runs in Docker on this machine,"))
	say(dim.Render("  use http://host.docker.internal:" + port(cfg.Listen) + "/v1 instead."))
}

// BaseURL is the address clients should call.
func BaseURL(cfg *config.Config) string {
	host, p, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return "http://127.0.0.1:8787/v1"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	scheme := "http"
	if cfg.TLSCert != "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1", scheme, net.JoinHostPort(host, p))
}

func port(listen string) string {
	_, p, err := net.SplitHostPort(listen)
	if err != nil {
		return "8787"
	}
	return p
}

func (w *Wizard) askService() error {
	if w.opts.ServiceInstall == nil {
		return nil
	}
	fmt.Println()
	install := true
	if err := huh.NewConfirm().Title("Run SubsRelay in the background and start it when you log in?").
		Description("Otherwise start it yourself with `agid serve`.").Value(&install).Run(); err != nil {
		return err
	}
	if !install {
		say("Start the server with: %s", bold.Render("agid serve"))
		return nil
	}
	if err := w.opts.ServiceInstall(); err != nil {
		say("  %s Could not install the service: %v", badS, err)
		say("Start the server with: %s", bold.Render("agid serve"))
		return nil
	}
	say("  %s SubsRelay is running. Open the dashboard with %s", okS, bold.Render("agid dashboard"))
	return nil
}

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
				*st = w.check(name)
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
			w.cfg.Antigravity.Binary = st.Path
		}
	} else {
		w.cfg.Antigravity.Enabled = false
	}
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
	}
	if v := env("AGID_DASHBOARD_PASSWORD"); v != "" {
		h, err := dashboard.HashPassword(v)
		if err != nil {
			return err
		}
		w.cfg.Dashboard.PasswordHash = h
	}
	if err := w.cfg.Save(); err != nil {
		return err
	}
	if err := w.sec.Save(); err != nil {
		return err
	}
	_ = os.MkdirAll(w.cfg.Workspace, 0o700)
	if len(w.cfg.EnabledProviders()) == 0 {
		return errors.New("no provider is ready. Sign in first (`agid login claude-code`, `agid login codex`, `agid login antigravity`, `agid login chatgpt`), set AGID_OPENROUTER_KEY and AGID_OPENROUTER_MODELS, or add a local model source (AGID_PROVIDERS=ollama, or AGID_SOURCES=name=url), then run setup again")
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
