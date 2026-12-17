package setup

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"
	"github.com/charmbracelet/x/ansi"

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

func noPause(context.Context) error { return nil }

// TestPause: with the alternate screen, Pause shows a hint and reads one
// line, leaving the rest for the next prompt; without it, it reads nothing.
func TestPause(t *testing.T) {
	ctx := context.Background()
	in, out := strings.NewReader("\nnext"), &strings.Builder{}
	if err := pause(ctx, in, out, true); err != nil || out.String() != "Press Enter to continue." || in.Len() != len("next") {
		t.Fatalf("%v: printed %q, left %d bytes", err, out, in.Len())
	}
	in, out = strings.NewReader("\n"), &strings.Builder{}
	if err := pause(ctx, in, out, false); err != nil || out.Len() != 0 || in.Len() != 1 {
		t.Fatalf("%v: paused without the alternate screen: %q", err, out)
	}
	if err := pause(ctx, strings.NewReader(""), &strings.Builder{}, true); err != nil { // ends at EOF
		t.Fatal(err)
	}
}

// TestPauseCancelled: Ctrl+C (a cancelled context) ends the wait at once,
// also when no line ever comes, and a cancelled context is reported even
// where Pause would not wait.
func TestPauseCancelled(t *testing.T) {
	r, wr := io.Pipe()
	defer wr.Close()
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	done := make(chan error, 1)
	go func() { done <- pause(ctx, r, io.Discard, true) }()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("got %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("pause kept waiting after the cancel")
	}
	out := &strings.Builder{}
	if err := pause(ctx, strings.NewReader("\n"), out, false); !errors.Is(err, context.Canceled) || out.Len() != 0 {
		t.Fatalf("without the alternate screen: %v, printed %q", err, out)
	}
	if err := Pause(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Pause: %v", err)
	}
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
	w.pause = func(context.Context) error {
		if pauses++; pauses != steps {
			t.Fatalf("pause %d after %d steps", pauses, steps)
		}
		return nil
	}
	if err := w.chooseProviders(); err != nil || steps != 2 || pauses != 2 {
		t.Fatalf("%v: %d steps, %d pauses", err, steps, pauses)
	}

	// Ctrl+C at the pause ends the list instead of showing it again.
	picks = []string{provider.NameOpenRouter, saveProviders}
	w.pause = func(context.Context) error { return context.Canceled }
	if err := w.chooseProviders(); !errors.Is(err, context.Canceled) || len(picks) != 1 {
		t.Fatalf("after a cancelled pause: %v, %d picks left", err, len(picks))
	}
}

// TestTurnOffAndRemove: Turn off switches off only the chosen provider;
// Remove drops the source and its saved key, and Keep it keeps both.
func TestTurnOffAndRemove(t *testing.T) {
	w := &Wizard{cfg: config.Default(), goos: "windows", pause: noPause}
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

// TestOpenRouterCodeInline: the code prompt is drawn below the printed
// link even where prompts use the alternate screen, so the whole link stays
// on screen; other prompts still use the alternate screen there.
func TestOpenRouterCodeInline(t *testing.T) {
	alt := altScreen
	run := runForm
	t.Cleanup(func() { altScreen, runForm = alt, run })
	altScreen = func() bool { return true }
	var asked []bool
	runForm = func(_ *huh.Form, alt bool) error {
		asked = append(asked, alt)
		return nil
	}

	link := "https://openrouter.ai/auth?callback_url=" + strings.Repeat("x", 120)
	printed := captureStdout(t, func() {
		w := &Wizard{}
		if code, err := w.openRouterCode(link); err != nil || code != "" {
			t.Fatalf("code %q, %v", code, err)
		}
	})
	if !strings.Contains(printed, "  "+link+"\n") {
		t.Fatalf("link not printed whole: %q", printed)
	}
	if err := Prompt(huh.NewInput()); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 2 || asked[0] || !asked[1] {
		t.Fatalf("alternate screen asked for: %v, want [false true]", asked)
	}
}

func fitTestForm(value *string) *huh.Form {
	return huh.NewForm(huh.NewGroup(huh.NewSelect[string]().Title("Providers").
		Description("Enter to configure a provider. Choose Save and continue when done.").
		Options(huh.NewOption("Claude Code (signed in)", "claude"), huh.NewOption("Codex (installed)", "codex"),
			huh.NewOption("OpenRouter", "openrouter")).Value(value)))
}

// TestFitFormWidth: huh pads each line of a form to the width it is given.
// Laid out through fitForm, no line reaches the terminal's last column, where
// macOS Terminal redraws the next frame one row low (a copy of a row is left
// behind as the owner moves through the menu).
func TestFitFormWidth(t *testing.T) {
	size := tea.WindowSizeMsg{Width: 120, Height: 40}
	widths := func(m tea.Model) (most int) {
		m, _ = m.Update(size)
		for _, l := range strings.Split(m.View(), "\n") {
			most = max(most, ansi.StringWidth(l))
		}
		return most
	}
	var v string
	if got := widths(fitTestForm(&v)); got != size.Width {
		t.Fatalf("plain huh form: widest line %d, want %d (the padding fitForm works around)", got, size.Width)
	}
	if got := widths(fitForm{fitTestForm(&v)}); got != size.Width-1 {
		t.Fatalf("fitted form: widest line %d, want %d", got, size.Width-1)
	}
	if got := fitSize(tea.WindowSizeMsg{Width: 1, Height: 1}); got.Width != 1 {
		t.Fatalf("a one-column terminal became %d columns", got.Width)
	}
}

// TestRunFitted: a form run through fitForm still moves, selects and cancels
// as huh's own Run does.
func TestRunFitted(t *testing.T) {
	run := func(keys string) (string, error) {
		v := ""
		err := runFitted(fitTestForm(&v), tea.WithInput(strings.NewReader(keys)), tea.WithOutput(io.Discard), tea.WithoutSignalHandler())
		return v, err
	}
	if v, err := run("\x1b[B\x1b[B\x1b[A\r"); err != nil || v != "codex" {
		t.Fatalf("down, down, up, enter: %q, %v; want codex", v, err)
	}
	if _, err := run("\x1b[B\x03"); !errors.Is(err, huh.ErrUserAborted) {
		t.Fatalf("Ctrl+C: %v, want huh.ErrUserAborted", err)
	}
}
