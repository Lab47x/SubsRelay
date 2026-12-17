package setup

import (
	"strings"
	"testing"

	"github.com/charmbracelet/huh"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
)

// TestProviderLabel checks that prompts name providers as the picker does.
func TestProviderLabel(t *testing.T) {
	for name, want := range map[string]string{provider.NameCodex: "Codex", provider.NameClaude: "Claude Code", "lab": "lab"} {
		if got := providerLabel(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// TestPause: with the alternate screen, Pause shows a hint and reads one
// line, leaving the rest for the next prompt; without it, it reads nothing.
func TestPause(t *testing.T) {
	in, out := strings.NewReader("\nnext"), &strings.Builder{}
	pause(in, out, true)
	if out.String() != "Press Enter to continue." || in.Len() != len("next") {
		t.Fatalf("printed %q, left %d bytes", out, in.Len())
	}
	in, out = strings.NewReader("\n"), &strings.Builder{}
	pause(in, out, false)
	if out.Len() != 0 || in.Len() != 1 {
		t.Fatalf("paused without the alternate screen: %q", out)
	}
	pause(strings.NewReader(""), &strings.Builder{}, true) // ends at EOF
}

// TestChooseProvidersPausesAfterSteps: the list returns only after the
// owner has read each step's outcome.
func TestChooseProvidersPausesAfterSteps(t *testing.T) {
	w := &Wizard{cfg: config.Default(), sec: &config.Secrets{}, goos: "windows"}
	picks := []string{provider.NameCodex, provider.NameClaude, saveProviders}
	w.pick = func([]huh.Option[string], string) (string, error) {
		name := picks[0]
		picks = picks[1:]
		return name, nil
	}
	steps, pauses := 0, 0
	w.step = func(string) outcome { steps++; return on }
	w.pause = func() {
		if pauses++; pauses != steps {
			t.Fatalf("pause %d after %d steps", pauses, steps)
		}
	}
	if err := w.chooseProviders(); err != nil || steps != 2 || pauses != 2 {
		t.Fatalf("%v: %d steps, %d pauses", err, steps, pauses)
	}
}

// TestTurnOffAndRemove: Turn off switches off only the chosen provider;
// Remove drops the source and its saved key, and Keep it keeps both.
func TestTurnOffAndRemove(t *testing.T) {
	w := &Wizard{cfg: config.Default(), goos: "windows", pause: func() {}}
	w.cfg.Claude.Enabled, w.cfg.Codex.Enabled = true, true
	w.cfg.Local = []config.LocalSource{{Name: "lab", BaseURL: "http://lab/v1"}, {Name: "other", BaseURL: "http://other/v1"}}
	w.sec = &config.Secrets{SourceKeys: map[string]string{"lab": "k1", "other": "k2"}}
	var picks, answers []string
	w.pick = func(options []huh.Option[string], _ string) (string, error) {
		name := picks[0]
		picks = picks[1:]
		return name, nil
	}
	w.ask = func(title string, options []huh.Option[string]) (string, error) {
		a := answers[0]
		answers = answers[1:]
		return a, nil
	}
	w.step = func(name string) outcome { t.Fatalf("set up %s", name); return off }

	picks = []string{provider.NameCodex, sourceValue("lab"), saveProviders}
	answers = []string{"disable", "keep"}
	if err := w.chooseProviders(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(w.cfg.EnabledProviders(), ","); got != "claude-code,lab,other" || len(w.sec.SourceKeys) != 2 {
		t.Fatalf("after Turn off and Keep it: %s, keys %v", got, w.sec.SourceKeys)
	}

	picks = []string{sourceValue("lab"), saveProviders}
	answers = []string{"remove"}
	if err := w.chooseProviders(); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(w.cfg.EnabledProviders(), ","); got != "claude-code,other" || w.sec.SourceKeys["lab"] != "" || w.sec.SourceKeys["other"] != "k2" {
		t.Fatalf("after Remove: %s, keys %v", got, w.sec.SourceKeys)
	}
}

// TestOpenRouterCodeShowsLink: the code prompt carries OpenRouter's link,
// which the alternate screen would otherwise hide.
func TestOpenRouterCodeShowsLink(t *testing.T) {
	code := ""
	if v := openRouterCodeInput("https://or.test/a", &code).View(); !strings.Contains(v, "https://or.test/a") {
		t.Fatalf("link missing from %q", v)
	}
}
