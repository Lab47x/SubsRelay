package setup

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/managed"
	"github.com/lab47x/agenticid/internal/provider"
)

// Step is a command shown to the user before it runs.
type Step struct {
	Display string
	Name    string
	Args    []string
	// Env sets variables on top of AgenticID's own environment, such as
	// the settings folder a sign-in goes to.
	Env map[string]string
	// Environ, when set, is the whole environment instead.
	Environ []string
}

func (s Step) Run() error {
	cmd := exec.Command(s.Name, s.Args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	switch {
	case s.Environ != nil:
		cmd.Env = s.Environ
	case len(s.Env) > 0:
		cmd.Env = withEnv(os.Environ(), s.Env)
	}
	return cmd.Run()
}

// withEnv returns env with the variables in set replaced or added; an empty
// value removes the variable.
func withEnv(env []string, set map[string]string) []string {
	out := make([]string, 0, len(env)+len(set))
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if _, ok := set[k]; !ok {
			out = append(out, kv)
		}
	}
	for k, v := range set {
		if v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

// installCopy installs SubsRelay's own copy of a CLI (managed.Claude or
// managed.Codex) into cli/ in the data folder and returns its version. Tests
// replace it.
var installCopy = func(ctx context.Context, name string) (string, error) {
	in := managed.New(config.CLIRoot(config.Home()))
	in.Say = func(format string, args ...any) { say("  "+format, args...) }
	return in.Install(ctx, name, "")
}

// copyNote explains what installing SubsRelay's own copy of a CLI does.
func copyNote(name string) string {
	from := "Anthropic's release server, and checks Anthropic's signature and the checksum"
	if name == managed.Codex {
		from = "OpenAI's release server (or GitHub), and checks the published checksums"
	}
	return "SubsRelay downloads the official build from " + from + ".\n" +
		"It keeps the copy in " + config.CLIRoot(config.Home()) + " and updates it daily while the server runs.\n" +
		"Any install of your own is left as it is."
}

// LoginClaude hands the terminal to Claude Code's own sign-in, which goes to
// the settings folder dir (AgenticID's own, apart from the user's).
func LoginClaude(bin, dir string) Step {
	env := settingsEnv("CLAUDE_CONFIG_DIR", dir)
	env["DISABLE_AUTOUPDATER"] = "1" // a sign-in is no time to update a copy SubsRelay keeps
	return Step{Display: "claude auth login", Name: bin, Args: []string{"auth", "login"}, Env: env}
}

// LoginCodex hands the terminal to Codex's own sign-in, which goes to the
// settings folder dir. On a machine with no browser it uses the device-code
// flow.
func LoginCodex(bin, dir string, headless bool) Step {
	env := settingsEnv("CODEX_HOME", dir)
	if headless {
		return Step{Display: "codex login --device-auth", Name: bin, Args: []string{"login", "--device-auth"}, Env: env}
	}
	return Step{Display: "codex login", Name: bin, Args: []string{"login"}, Env: env}
}

// LoginAntigravity hands the terminal to Antigravity's own sign-in, which
// goes to the home folder dir in a file, apart from the Owner's own
// sign-in. It never opens a browser: agy prints the address for the Owner
// to open and asks for the code the page shows. A browser that agy
// started would inherit the moved home folder and miss the Owner's own
// profile and keychain.
func LoginAntigravity(bin, dir string) Step {
	return Step{Display: "agy login --no-browser", Name: bin, Args: []string{"login", "--no-browser"},
		Environ: provider.AntigravityEnv(dir, runtime.GOOS)}
}

// settingsEnv points a CLI at the settings folder dir, creating it for
// this user only. An API key in the shell would make the CLI skip the
// sign-in, so those are removed.
func settingsEnv(variable, dir string) map[string]string {
	_ = os.MkdirAll(dir, 0o700)
	return map[string]string{variable: dir, "ANTHROPIC_API_KEY": "", "OPENAI_API_KEY": "", "CODEX_API_KEY": ""}
}

// InitialConfig recognizes copies installed by agid cli install before
// first setup. An existing configuration always takes precedence.
func InitialConfig() *config.Config {
	cfg := config.Default()
	copies := managed.Copies{Root: config.CLIRoot(config.Home())}
	cfg.Claude.Managed = copies.Program(managed.Claude) != ""
	cfg.Codex.Managed = copies.Program(managed.Codex) != ""
	return cfg
}
