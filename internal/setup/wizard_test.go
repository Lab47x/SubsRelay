package setup

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/huh"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
)

// TestNonInteractiveRefusesParentWorkspace checks that setup refuses an
// AGID_WORKSPACE that contains the data folder, which the server would refuse
// on every run, before it saves or installs anything.
func TestNonInteractiveRefusesParentWorkspace(t *testing.T) {
	parent := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(parent, ".agenticid"))
	t.Setenv("AGID_WORKSPACE", parent)
	t.Setenv("AGID_INSTALL", "")
	w := &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}}
	err := w.runNonInteractive()
	if err == nil || !strings.Contains(err.Error(), "contains SubsRelay's data folder") {
		t.Fatalf("err = %v, want the run-folder refusal", err)
	}
	if config.Exists() {
		t.Fatal("setup saved config.toml despite the refused folder")
	}
}

// TestNonInteractiveSources checks that AGID_PROVIDERS can pick a model
// server setup found, and AGID_SOURCES can add any.
func TestNonInteractiveSources(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(home, ".agenticid"))
	t.Setenv("AGID_WORKSPACE", filepath.Join(home, "ws"))
	t.Setenv("AGID_INSTALL", "")
	t.Setenv("AGID_PROVIDERS", "ollama,lmstudio")
	t.Setenv("AGID_SOURCES", "lab=http://10.0.0.5:8000/v1/")
	old := findSources
	findSources = func(context.Context) []provider.FoundSource {
		return []provider.FoundSource{{Kind: "Ollama", Name: "ollama", BaseURL: "http://127.0.0.1:11434/v1", Models: []string{"qwen3:8b"}}}
	}
	t.Cleanup(func() { findSources = old })
	w := &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Local) != 2 || cfg.Local[0].Name != "ollama" || cfg.Local[0].BaseURL != "http://127.0.0.1:11434/v1" ||
		cfg.Local[1].Name != "lab" || cfg.Local[1].BaseURL != "http://10.0.0.5:8000/v1" {
		t.Fatalf("sources %+v", cfg.Local)
	}

	// Running setup again keeps them and does not add Ollama twice.
	w = &Wizard{ctx: context.Background(), cfg: cfg, sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err != nil {
		t.Fatal(err)
	}
	if cfg, _ = config.Load(); len(cfg.Local) != 2 {
		t.Fatalf("after a second run: %+v", cfg.Local)
	}

	t.Setenv("AGID_SOURCES", "codex=http://x/v1")
	w = &Wizard{ctx: context.Background(), cfg: cfg, sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err == nil || !strings.Contains(err.Error(), "taken") {
		t.Fatalf("a reserved name: %v", err)
	}
}

func TestNonInteractiveConflictingSource(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(home, "data"))
	t.Setenv("AGID_WORKSPACE", filepath.Join(home, "work"))
	t.Setenv("AGID_INSTALL", "")
	t.Setenv("AGID_PROVIDERS", "lab")
	t.Setenv("AGID_FIRST_KEY_NAME", "")
	t.Setenv("AGID_SOURCES", "lab=http://other.example/v1")
	old := findSources
	findSources = func(context.Context) []provider.FoundSource { return nil }
	t.Cleanup(func() { findSources = old })
	cfg := config.Default()
	cfg.Local = []config.LocalSource{{Name: "lab", BaseURL: "http://original.example/v1"}}
	sec := &config.Secrets{SourceKeys: map[string]string{"lab": "original-key"}}
	if err := cfg.Save(); err != nil {
		t.Fatal(err)
	}
	if err := sec.Save(); err != nil {
		t.Fatal(err)
	}
	w := &Wizard{ctx: context.Background(), cfg: cfg, sec: sec}
	if err := w.runNonInteractive(); err == nil || !strings.Contains(err.Error(), "different URL") {
		t.Fatalf("expected a source conflict, got %v", err)
	}
	saved, err := config.Load()
	if err != nil || saved.Source("lab") == nil || saved.Source("lab").BaseURL != "http://original.example/v1" {
		t.Fatalf("original source changed: %v", err)
	}
	if saved, err := config.LoadSecrets(); err != nil || saved.SourceKeys["lab"] != "original-key" {
		t.Fatalf("original source key changed: %v", err)
	}
}

// TestNonInteractiveSourceBeatsDiscovered: AGID_SOURCES names a source that
// setup also found on this machine in the same run. The URL given wins.
func TestNonInteractiveSourceBeatsDiscovered(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(home, "data"))
	t.Setenv("AGID_WORKSPACE", filepath.Join(home, "work"))
	t.Setenv("AGID_INSTALL", "")
	t.Setenv("AGID_PROVIDERS", "ollama")
	t.Setenv("AGID_FIRST_KEY_NAME", "")
	t.Setenv("AGID_SOURCES", "ollama=http://gpu-box.example:11434/v1/")
	old := findSources
	findSources = func(context.Context) []provider.FoundSource {
		return []provider.FoundSource{{Kind: "Ollama", Name: "ollama", BaseURL: "http://127.0.0.1:11434/v1"}}
	}
	t.Cleanup(func() { findSources = old })
	w := &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err != nil {
		t.Fatal(err)
	}
	saved, err := config.Load()
	if err != nil || len(saved.Local) != 1 || saved.Local[0].Name != "ollama" || saved.Local[0].BaseURL != "http://gpu-box.example:11434/v1" {
		t.Fatalf("sources %+v, %v", saved.Local, err)
	}
}

func TestNonInteractiveChecksFirstKeyBeforeSaving(t *testing.T) {
	for _, tc := range []struct{ name, profile, want string }{
		{"starter", "missing", "AGID_FIRST_KEY_PROFILE"},
		{strings.Repeat("x", 65), "readonly", "AGID_FIRST_KEY_NAME"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("AGID_HOME", filepath.Join(home, "data"))
			t.Setenv("AGID_WORKSPACE", filepath.Join(home, "work"))
			t.Setenv("AGID_PROVIDERS", "lab")
			t.Setenv("AGID_SOURCES", "lab=http://example.test/v1")
			t.Setenv("AGID_INSTALL", "")
			t.Setenv("AGID_FIRST_KEY_NAME", tc.name)
			t.Setenv("AGID_FIRST_KEY_PROFILE", tc.profile)
			w := &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}}
			if err := w.runNonInteractive(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected a key validation error, got %v", err)
			}
			if config.Exists() {
				t.Fatal("saved a configuration despite invalid key settings")
			}
		})
	}
}

func TestChooseSourcesNames(t *testing.T) {
	w := &Wizard{cfg: config.Default(), sec: &config.Secrets{SourceKeys: map[string]string{"old": "k"}}}
	w.cfg.Local = []config.LocalSource{{Name: "old", BaseURL: "http://a/v1"}, {Name: "ollama", BaseURL: "http://b/v1"}}
	w.found = []provider.FoundSource{{Kind: "Ollama", Name: "ollama", BaseURL: "http://127.0.0.1:11434/v1"}}
	w.chooseSources(func(v string) bool { return v != sourceValue("old") })
	if len(w.cfg.Local) != 2 || w.cfg.Local[0].Name != "ollama" || w.cfg.Local[1].Name != "ollama2" || w.sec.SourceKeys["old"] != "" {
		t.Fatalf("sources %+v keys %v", w.cfg.Local, w.sec.SourceKeys)
	}
}

// TestLoginGoesToAgenticIDsFolder checks that a sign-in step points the CLI
// at AgenticID's settings folder, not the Owner's, and drops shell API keys
// that would make the CLI skip the sign-in.
func TestLoginGoesToAgenticIDsFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "settings", "codex")
	step := LoginCodex("codex", dir, true)
	if step.Env["CODEX_HOME"] != dir || step.Display != "codex login --device-auth" {
		t.Fatalf("step = %+v", step)
	}
	env := withEnv([]string{"CODEX_HOME=/owner/.codex", "OPENAI_API_KEY=sk-x", "PATH=/bin"}, step.Env)
	joined := strings.Join(env, " ")
	if !strings.Contains(joined, "CODEX_HOME="+dir) || strings.Contains(joined, "/owner/.codex") ||
		strings.Contains(joined, "OPENAI_API_KEY") || !strings.Contains(joined, "PATH=/bin") {
		t.Fatalf("env = %v", env)
	}
	if c := LoginClaude("claude", dir); c.Env["CLAUDE_CONFIG_DIR"] != dir {
		t.Fatalf("claude step = %+v", c)
	}
}

// TestNonInteractiveInstallsCopies checks that AGID_INSTALL=1 installs
// SubsRelay's own copy of a missing CLI and switches the configuration to it
// rather than to a path that changes with each update.
func TestNonInteractiveInstallsCopies(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	home := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(home, ".agenticid"))
	t.Setenv("AGID_WORKSPACE", filepath.Join(home, "ws"))
	t.Setenv("AGID_INSTALL", "1")
	t.Setenv("AGID_PROVIDERS", "codex")
	t.Setenv("PATH", t.TempDir()) // no codex of the Owner's
	t.Setenv("HOME", home)
	old := installCopy
	var installed []string
	installCopy = func(_ context.Context, name string) (string, error) {
		installed = append(installed, name)
		dir := filepath.Join(config.CLIRoot(config.Home()), name, "0.180.0", "bin")
		os.MkdirAll(dir, 0o755)
		script := `#!/bin/sh
if [ "$1" = --version ]; then echo 'codex-cli 0.180.0'; exit 0; fi
read -r init
echo '{"id":1,"result":{}}'
read -r initialized
read -r account
echo '{"id":2,"result":{"account":{"type":"chatgpt"}}}'
read -r done
`
		os.WriteFile(filepath.Join(dir, "codex"), []byte(script), 0o755)
		os.WriteFile(filepath.Join(config.CLIRoot(config.Home()), name, "current"), []byte("0.180.0\n"), 0o644)
		return "0.180.0", nil
	}
	t.Cleanup(func() { installCopy = old })
	findSources = func(context.Context) []provider.FoundSource { return nil }
	t.Cleanup(func() { findSources = provider.FindSources })

	w := &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(installed, ",") != "codex" || !cfg.Codex.Enabled || !cfg.Codex.Managed || cfg.Codex.Binary != "" {
		t.Fatalf("installed %v, codex config %+v", installed, cfg.Codex)
	}
	if cfg.Claude.Enabled || cfg.Claude.Managed {
		t.Fatalf("claude config %+v", cfg.Claude)
	}
}

// TestNonInteractiveAntigravity checks that setup turns Antigravity on only
// when agy is signed in for SubsRelay, records the agy it found, tries it by
// default when agy is found, and never offers it on macOS.
func TestNonInteractiveAntigravity(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script fake")
	}
	home := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(home, ".agenticid"))
	t.Setenv("AGID_WORKSPACE", filepath.Join(home, "ws"))
	t.Setenv("AGID_INSTALL", "")
	t.Setenv("HOME", home)
	bin := t.TempDir()
	t.Setenv("PATH", bin) // only the fake agy
	signedIn := filepath.Join(home, "signed-in")
	script := "#!/bin/sh\nif [ \"$1\" = --version ]; then echo 'agy 1.5.30'; exit 0; fi\n" +
		"if [ \"$1\" = login ] && [ \"$2\" = --status ]; then\n" +
		"  if [ -f '" + signedIn + "' ]; then echo 'Signed in as owner@example.test'; exit 0; fi\n" +
		"  echo 'Not signed in. Run agy login.'; exit 1\nfi\nexit 9\n"
	agy := filepath.Join(bin, "agy")
	os.WriteFile(agy, []byte(script), 0o755)
	findSources = func(context.Context) []provider.FoundSource { return nil }
	t.Cleanup(func() { findSources = provider.FindSources })
	var printed string // what the last run printed
	run := func(providers, goos string) (*config.Config, error) {
		t.Setenv("AGID_PROVIDERS", providers)
		w := &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}, goos: goos}
		var err error
		printed = captureStdout(t, func() { err = w.runNonInteractive() })
		cfg, _ := config.Load()
		return cfg, err
	}

	// Signed out: it stays off, and setup says how to sign in.
	if _, err := run("antigravity", "linux"); err == nil || !strings.Contains(err.Error(), "agid login antigravity") {
		t.Fatalf("signed out: %v", err)
	}
	if !strings.Contains(printed, "sign in for SubsRelay with `agid login antigravity`") {
		t.Fatalf("signed out: no sign-in hint in %q", printed)
	}

	os.WriteFile(signedIn, nil, 0o600)
	cfg, err := run("antigravity", "linux")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Antigravity.Enabled || cfg.Antigravity.Binary != agy || cfg.Claude.Enabled || cfg.Codex.Enabled {
		t.Fatalf("antigravity %+v, claude %v, codex %v", cfg.Antigravity, cfg.Claude.Enabled, cfg.Codex.Enabled)
	}

	// By default it is tried because agy is found.
	if cfg, err = run("", "linux"); err != nil || !cfg.Antigravity.Enabled {
		t.Fatalf("default: %v %+v", err, cfg)
	}

	// Never on macOS, even when asked for.
	if _, err := run("antigravity", "darwin"); err == nil {
		t.Fatal("macOS: Antigravity was turned on")
	}
	if _, err := run("", "darwin"); err == nil || !strings.Contains(err.Error(), "no provider is ready") {
		t.Fatalf("macOS default: %v", err)
	}
}

// captureStdout returns what fn prints to standard output.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	done := make(chan string)
	go func() {
		b, _ := io.ReadAll(r)
		done <- string(b)
	}()
	defer func() { os.Stdout = old }()
	fn()
	w.Close()
	os.Stdout = old
	return <-done
}

func TestChooseProvidersGoesBack(t *testing.T) {
	w := &Wizard{cfg: config.Default(), sec: &config.Secrets{}, goos: "windows", pause: noPause}
	w.cfg.OpenRouter.Enabled = true
	w.found = []provider.FoundSource{{Name: "ollama", Kind: "Ollama", BaseURL: "http://localhost:11434/v1"}}
	picks := []string{provider.NameCodex, provider.NameClaude, provider.NameAntigravity, sourceValue("ollama"), saveProviders}
	var ran []string
	w.pick = func(options []huh.Option[string], initial string) (string, error) {
		name := picks[0]
		picks = picks[1:]
		if name == provider.NameAntigravity && initial != provider.NameClaude {
			t.Fatal("back lost the highlighted row")
		}
		for _, opt := range options {
			if opt.Value == name {
				return name, nil
			}
		}
		t.Fatalf("missing %s", name)
		return "", nil
	}
	w.step = func(name string) outcome {
		ran = append(ran, name)
		if name == provider.NameClaude {
			return back
		}
		return on
	}
	if err := w.chooseProviders(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(ran, ",") != "codex,claude-code,antigravity" {
		t.Fatalf("set up %v", ran)
	}
	if got := strings.Join(w.cfg.EnabledProviders(), ","); got != "codex,antigravity,openrouter,ollama" {
		t.Fatal(got)
	}
}

func TestPickerMacAndCancellation(t *testing.T) {
	w := &Wizard{cfg: config.Default(), goos: "darwin", pause: noPause}
	for _, o := range w.providerOptions() {
		if o.Value == provider.NameAntigravity || o.Value == saveProviders {
			t.Fatal(o)
		}
	}
	w.pick = func([]huh.Option[string], string) (string, error) { return provider.NameCodex, nil }
	w.step = func(name string) outcome { w.promptErr = huh.ErrUserAborted; return off }
	if err := w.chooseProviders(); err != huh.ErrUserAborted {
		t.Fatal(err)
	}
}

// TestFinishOpensTheDashboard checks the end of setup: SubsRelay is started
// in the background and, once it answers, the dashboard opens. Without a
// background service, as in Docker, it only says what to do.
func TestFinishOpensTheDashboard(t *testing.T) {
	// The background SubsRelay listens once ServiceInstall has started it.
	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := free.Addr().String()
	free.Close()
	var srv *httptest.Server
	t.Cleanup(func() {
		if srv != nil {
			srv.Close()
		}
	})
	start := func() error {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return err
		}
		srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			io.WriteString(w, `{"status":"ok"}`)
		}))
		srv.Listener.Close()
		srv.Listener = ln
		srv.Start()
		return nil
	}
	cfg := config.Default()
	cfg.Listen = addr

	opened := 0
	w := &Wizard{ctx: context.Background(), cfg: cfg, opts: Options{
		ServiceInstall: start,
		OpenDashboard:  func() error { opened++; return nil },
	}}
	if err := w.finish(); err != nil || opened != 1 {
		t.Fatalf("finish: %v, dashboard opened %d times", err, opened)
	}

	w.opts.ServiceInstall = nil
	if err := w.finish(); err != nil || opened != 1 {
		t.Fatalf("without a service: %v, dashboard opened %d times", err, opened)
	}

	// Another program on the port: setup says so instead of starting SubsRelay.
	other, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	w.cfg.Listen = other.Addr().String()
	installed := false
	w.opts.ServiceInstall = func() error { installed = true; return nil }
	if err := w.finish(); err != nil || installed || opened != 1 {
		t.Fatalf("port taken: %v, installed %v, dashboard opened %d times", err, installed, opened)
	}
}

// TestWaitReadyGivesUp checks that setup stops waiting for a SubsRelay that
// never answers.
func TestWaitReadyGivesUp(t *testing.T) {
	cfg := config.Default()
	cfg.Listen = "127.0.0.1:1" // nothing listens there
	start := time.Now()
	if WaitReady(context.Background(), cfg, time.Second) {
		t.Fatal("ready with nothing listening")
	}
	if time.Since(start) > 10*time.Second {
		t.Fatal("waited far past the limit")
	}
}
