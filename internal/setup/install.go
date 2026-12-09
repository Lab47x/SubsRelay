package setup

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
)

// Step is a command shown to the user before it runs.
type Step struct {
	Display string
	Name    string
	Args    []string
}

func (s Step) Run() error {
	cmd := exec.Command(s.Name, s.Args...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// InstallClaude returns the official install command for this OS.
// See https://code.claude.com/docs/en/setup.
func InstallClaude() (Step, error) {
	switch runtime.GOOS {
	case "windows":
		if _, err := exec.LookPath("winget"); err == nil {
			return Step{"winget install Anthropic.ClaudeCode", "winget", []string{"install", "--exact", "--id", "Anthropic.ClaudeCode"}}, nil
		}
		ps := "irm https://claude.ai/install.ps1 | iex"
		return Step{ps, "powershell", []string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", ps}}, nil
	default:
		if _, err := exec.LookPath("curl"); err != nil {
			return Step{}, fmt.Errorf("curl is required to install Claude Code; install curl and try again")
		}
		sh := "curl -fsSL https://claude.ai/install.sh | bash"
		return Step{sh, "bash", []string{"-c", sh}}, nil
	}
}

// InstallCodex returns the official install command for this OS.
// See https://learn.chatgpt.com/codex/cli.
func InstallCodex() (Step, error) {
	switch runtime.GOOS {
	case "windows":
		if _, err := exec.LookPath("npm"); err == nil {
			return Step{"npm install -g @openai/codex", "npm", []string{"install", "-g", "@openai/codex"}}, nil
		}
		return Step{}, fmt.Errorf("on Windows, Codex installs with npm: install Node.js from https://nodejs.org, then run `npm install -g @openai/codex`, then re-run `agid setup`")
	default:
		if _, err := exec.LookPath("curl"); err != nil {
			return Step{}, fmt.Errorf("curl is required to install Codex; install curl and try again")
		}
		sh := "curl -fsSL https://chatgpt.com/codex/install.sh | sh"
		return Step{sh, "sh", []string{"-c", sh}}, nil
	}
}

// LoginClaude hands the terminal to Claude Code's own sign-in.
func LoginClaude(bin string) Step {
	return Step{"claude auth login", bin, []string{"auth", "login"}}
}

// LoginCodex hands the terminal to Codex's own sign-in. On a machine with no
// browser it uses the device-code flow.
func LoginCodex(bin string, headless bool) Step {
	if headless {
		return Step{"codex login --device-auth", bin, []string{"login", "--device-auth"}}
	}
	return Step{"codex login", bin, []string{"login"}}
}
