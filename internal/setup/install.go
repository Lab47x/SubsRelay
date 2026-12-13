package setup

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Step is a command shown to the user before it runs.
type Step struct {
	Display string
	Name    string
	Args    []string
	// Env sets variables on top of AgenticID's own environment, such as
	// the settings folder a sign-in goes to.
	Env map[string]string
}

func (s Step) Run() error {
	cmd := exec.Command(s.Name, s.Args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if len(s.Env) > 0 {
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

// InstallClaude returns the official install command for this OS.
// See https://code.claude.com/docs/en/setup.
func InstallClaude() (Step, error) {
	switch runtime.GOOS {
	case "windows":
		if _, err := exec.LookPath("winget"); err == nil {
			return Step{Display: "winget install Anthropic.ClaudeCode", Name: "winget", Args: []string{"install", "--exact", "--id", "Anthropic.ClaudeCode"}}, nil
		}
		ps := "irm https://claude.ai/install.ps1 | iex"
		return Step{Display: ps, Name: "powershell", Args: []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", ps}}, nil
	default:
		if _, err := exec.LookPath("curl"); err != nil {
			return Step{}, fmt.Errorf("curl is required to install Claude Code; install curl and try again")
		}
		sh := "curl -fsSL https://claude.ai/install.sh | bash"
		return Step{Display: sh, Name: "bash", Args: []string{"-c", sh}}, nil
	}
}

// InstallCodex returns the official install command for this OS.
// See https://learn.chatgpt.com/codex/cli.
func InstallCodex() (Step, error) {
	switch runtime.GOOS {
	case "windows":
		if _, err := exec.LookPath("npm"); err == nil {
			return Step{Display: "npm install -g @openai/codex", Name: "npm", Args: []string{"install", "-g", "@openai/codex"}}, nil
		}
		return Step{}, fmt.Errorf("on Windows, Codex installs with npm: install Node.js from https://nodejs.org, then run `npm install -g @openai/codex`, then re-run `agid setup`")
	default:
		if _, err := exec.LookPath("curl"); err != nil {
			return Step{}, fmt.Errorf("curl is required to install Codex; install curl and try again")
		}
		sh := "curl -fsSL https://chatgpt.com/codex/install.sh | sh"
		return Step{Display: sh, Name: "sh", Args: []string{"-c", sh}}, nil
	}
}

// LoginClaude hands the terminal to Claude Code's own sign-in, which goes to
// the settings folder dir (AgenticID's own, apart from the user's).
func LoginClaude(bin, dir string) Step {
	return Step{Display: "claude auth login", Name: bin, Args: []string{"auth", "login"}, Env: settingsEnv("CLAUDE_CONFIG_DIR", dir)}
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

// settingsEnv points a CLI at the settings folder dir, creating it for
// this user only. An API key in the shell would make the CLI skip the
// sign-in, so those are removed.
func settingsEnv(variable, dir string) map[string]string {
	_ = os.MkdirAll(dir, 0o700)
	return map[string]string{variable: dir, "ANTHROPIC_API_KEY": "", "OPENAI_API_KEY": "", "CODEX_API_KEY": ""}
}
