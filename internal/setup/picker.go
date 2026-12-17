package setup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/huh"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
)

// altScreen reports whether prompts take over the terminal's alternate
// screen, as they do on macOS. Tests replace it.
var altScreen = func() bool { return runtime.GOOS == "darwin" && os.Getenv("TERM") != "dumb" }

// runForm shows form, on the alternate screen when alt is set. Tests
// replace it.
var runForm = func(form *huh.Form, alt bool) error {
	opts := []tea.ProgramOption{tea.WithOutput(os.Stderr), tea.WithReportFocus()}
	if alt {
		opts = append(opts, tea.WithAltScreen())
	}
	return runFitted(form, opts...)
}

// fitForm lays form out one column narrower than the terminal. huh pads
// every line of a form to the full width it is given, so each line would end
// in the terminal's last column. There the cursor waits to wrap, and macOS
// Terminal then puts the next redraw one row too low: moving through a menu
// leaves a copy of a row behind (the first option, the help line). A line
// that stops short of the last column is also cleared to its end, so nothing
// of an earlier frame survives.
type fitForm struct{ form *huh.Form }

func (m fitForm) Init() tea.Cmd { return m.form.Init() }

func (m fitForm) View() string { return m.form.View() }

func (m fitForm) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		msg = fitSize(size)
	}
	model, cmd := m.form.Update(msg)
	if f, ok := model.(*huh.Form); ok {
		m.form = f
	}
	return m, cmd
}

// fitSize is the size a form is laid out for: one column short of the
// terminal, as fitForm explains.
func fitSize(size tea.WindowSizeMsg) tea.WindowSizeMsg {
	if size.Width > 1 {
		size.Width--
	}
	return size
}

// runFitted runs form as huh's Form.Run does, but through fitForm.
func runFitted(form *huh.Form, opts ...tea.ProgramOption) error {
	form.SubmitCmd = tea.Quit
	form.CancelCmd = tea.Interrupt
	_, err := tea.NewProgram(fitForm{form}, opts...).Run()
	if form.State == huh.StateAborted || errors.Is(err, tea.ErrInterrupted) {
		return huh.ErrUserAborted
	}
	if err != nil {
		return fmt.Errorf("huh: %w", err)
	}
	return nil
}

// Prompt keeps macOS menus on a separate screen. Repainting from the
// origin avoids accumulating rows when Terminal wraps an inline frame.
// Restore the previous output before handing control to a provider CLI.
// Output printed just before a prompt is hidden while it shows: call Pause
// first when the owner needs to read it.
func Prompt(fields ...huh.Field) error {
	return runForm(huh.NewForm(huh.NewGroup(fields...)), altScreen())
}

// promptInline draws fields below the output on every system, for a prompt
// that must leave what was printed before it on screen, such as a link to
// copy. Like every prompt it is laid out by fitForm, so it redraws in place
// in macOS Terminal too.
func promptInline(fields ...huh.Field) error {
	return runForm(huh.NewForm(huh.NewGroup(fields...)), false)
}

// Pause keeps what was just printed on screen until the owner presses
// Enter, where the next prompt would cover it (macOS). Elsewhere prompts are
// drawn below the output, and Pause returns at once, as it does when no one
// is typing at a terminal. It returns ctx's error once ctx is cancelled
// (Ctrl+C), also while it waits, so the caller stops instead of going on
// with a cancelled context.
func Pause(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if st, err := os.Stdin.Stat(); err != nil || st.Mode()&os.ModeCharDevice == 0 {
		return nil
	}
	return pause(ctx, os.Stdin, os.Stdout, altScreen())
}

// pause waits for one line from in when alt is set, or until ctx is
// cancelled. It reads a byte at a time so that nothing after the line is
// taken from the next prompt. After a cancel the read is left waiting: the
// caller returns the error and the program ends.
func pause(ctx context.Context, in io.Reader, out io.Writer, alt bool) error {
	if err := ctx.Err(); err != nil || !alt {
		return err
	}
	fmt.Fprint(out, "Press Enter to continue.")
	read := make(chan error, 1)
	go func() {
		b := make([]byte, 1)
		for {
			n, err := in.Read(b)
			if n == 1 && b[0] == '\n' {
				read <- nil
				return
			}
			if err != nil {
				read <- err
				return
			}
		}
	}()
	select {
	case err := <-read:
		if err != nil {
			fmt.Fprintln(out)
		}
		return nil
	case <-ctx.Done():
		fmt.Fprintln(out)
		return ctx.Err()
	}
}

func (w *Wizard) prompt(field huh.Field) error {
	w.promptErr = Prompt(field)
	return w.promptErr
}

const saveProviders = "save"

// providerLabels are the names the picker shows for providers.
var providerLabels = map[string]string{
	provider.NameClaude:      "Claude Code",
	provider.NameCodex:       "Codex",
	provider.NameAntigravity: "Antigravity",
	provider.NameOpenRouter:  "OpenRouter",
	provider.NameChatGPT:     "ChatGPT",
}

func providerLabel(name string) string {
	if l, ok := providerLabels[name]; ok {
		return l
	}
	return name
}

func (w *Wizard) providerOptions() []huh.Option[string] {
	var opts []huh.Option[string]
	enabled := w.cfg.EnabledProviders()
	add := func(name, label, detail string) {
		if slices.Contains(enabled, name) {
			detail = "on"
		}
		if detail != "" {
			label += " (" + detail + ")"
		}
		opts = append(opts, huh.NewOption(label, name))
	}
	cli := func(name, label string, s provider.Readiness) {
		detail := "not installed"
		if s.Path != "" {
			detail = "installed"
		}
		if s.SignedIn {
			detail = "signed in"
		}
		if s.TooOld {
			detail = "update required"
		}
		add(name, label, detail)
	}
	cli(provider.NameClaude, providerLabel(provider.NameClaude), w.claude)
	cli(provider.NameCodex, providerLabel(provider.NameCodex), w.codex)
	if w.agyOffered() {
		cli(provider.NameAntigravity, providerLabel(provider.NameAntigravity), w.agy)
	}
	add(provider.NameOpenRouter, providerLabel(provider.NameOpenRouter), "")
	add(provider.NameChatGPT, providerLabel(provider.NameChatGPT), "")
	for _, s := range w.cfg.Local {
		add(sourceValue(s.Name), s.Name, "on")
	}
	for _, s := range w.found {
		add(sourceValue(s.Name), s.Kind, "detected")
	}
	if len(enabled) > 0 {
		add(saveProviders, "Save and continue", "")
	}
	return opts
}

// Each Enter acts on a single row. Existing providers stay on unless
// explicitly disabled. No changes are saved until Save and continue.
func (w *Wizard) chooseProviders() error {
	if w.pick == nil {
		w.pick = func(options []huh.Option[string], initial string) (string, error) {
			if initial == "" {
				initial = options[0].Value
			}
			field := huh.NewSelect[string]().Title("Providers").Description("Enter to configure a provider. Choose Save and continue when done.").Options(options...).Value(&initial)
			err := Prompt(field)
			return initial, err
		}
	}
	if w.step == nil {
		w.step = w.setupProvider
	}
	if w.pause == nil {
		w.pause = Pause
	}
	initial := ""
	for {
		name, err := w.pick(w.providerOptions(), initial)
		if err != nil {
			return err
		}
		if name == saveProviders {
			return nil
		}
		initial = name
		if src, ok := strings.CutPrefix(name, "source:"); ok {
			if w.cfg.Source(src) != nil {
				if w.choose("Remove "+src+" and its saved key?", "", "", huh.NewOption("Keep it", "keep"), huh.NewOption("Remove", "remove")) == "remove" {
					w.cfg.Local = slices.DeleteFunc(w.cfg.Local, func(s config.LocalSource) bool { return s.Name == src })
					delete(w.sec.SourceKeys, src)
					initial = ""
				}
				if w.promptErr != nil {
					return w.promptErr
				}
			} else {
				for i, f := range w.found {
					if f.Name == src {
						w.cfg.Local = append(w.cfg.Local, config.LocalSource{Name: src, BaseURL: f.BaseURL})
						w.found = slices.Delete(w.found, i, i+1)
						initial = saveProviders
						break
					}
				}
			}
			continue
		}
		if slices.Contains(w.cfg.EnabledProviders(), name) {
			action := w.choose(providerLabel(name)+" is on", "", "", huh.NewOption("Configure", "configure"), huh.NewOption("Turn off", "disable"))
			if w.promptErr != nil {
				return w.promptErr
			}
			if action == "disable" {
				w.enable(name, false)
				continue
			}
			if action == goBack {
				continue
			}
		}
		result := w.step(name)
		if w.promptErr != nil {
			return w.promptErr
		}
		// Let the owner read the step's outcome before the list returns.
		if err := w.pause(w.ctx); err != nil {
			return err
		}
		switch result {
		case on:
			w.enable(name, true)
			initial = saveProviders
		case off:
			w.enable(name, false)
		}
	}
}
