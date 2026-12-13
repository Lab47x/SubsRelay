package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// For live mode each CLI signs in once more, into its own settings folder
// under the config root (ADR 0008), leaving the Owner's own sign-in alone.

func claudeEnv(o options) []string {
	return cliEnv(o, map[string]string{"CLAUDE_CONFIG_DIR": filepath.Join(o.configRoot, "claude")})
}

func codexEnv(o options) []string {
	return cliEnv(o, map[string]string{"CODEX_HOME": filepath.Join(o.configRoot, "codex")})
}

// signedIn reports whether a CLI is signed in inside its own settings folder.
func signedIn(ctx context.Context, o options, cli string) (bool, string) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	switch cli {
	case "claude":
		cmd := exec.CommandContext(ctx, o.claudeBin, "auth", "status", "--json")
		cmd.Env = claudeEnv(o)
		out, err := cmd.Output()
		var st struct {
			LoggedIn   bool   `json:"loggedIn"`
			AuthMethod string `json:"authMethod"`
		}
		if json.Unmarshal(out, &st) != nil {
			return false, fmt.Sprintf("claude auth status: %v %s", err, out)
		}
		return st.LoggedIn, "auth method: " + st.AuthMethod
	case "codex":
		cmd := exec.CommandContext(ctx, o.codexBin, "login", "status")
		cmd.Env = codexEnv(o)
		out, err := cmd.CombinedOutput()
		text := strings.TrimSpace(string(out))
		return err == nil && strings.Contains(strings.ToLower(text), "logged in") &&
			!strings.Contains(strings.ToLower(text), "not logged in"), text
	}
	return false, "unknown CLI"
}

// login runs each CLI's own interactive sign-in into its own settings folder.
func login(o options) {
	for _, cli := range strings.Split(o.clis, ",") {
		cli = strings.TrimSpace(cli)
		var cmd *exec.Cmd
		switch cli {
		case "claude":
			cmd = exec.Command(o.claudeBin, "auth", "login")
			cmd.Env = claudeEnv(o)
		case "codex":
			cmd = exec.Command(o.codexBin, "login")
			cmd.Env = codexEnv(o)
		default:
			continue
		}
		if err := os.MkdirAll(filepath.Join(o.configRoot, cli), 0o700); err != nil {
			fatal(err)
		}
		fmt.Printf("\n== signing %s in to %s\n", cli, filepath.Join(o.configRoot, cli))
		cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fmt.Printf("%s sign-in failed: %v\n", cli, err)
		}
		ok, detail := signedIn(context.Background(), o, cli)
		fmt.Printf("%s signed in: %v (%s)\n", cli, ok, detail)
	}
}
