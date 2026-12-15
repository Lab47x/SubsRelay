// Package provider runs requests on the user's Claude Code and Codex CLIs.
// OpenRouter is a plain HTTP pass-through and lives in openrouter.go.
package provider

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/lab47x/agenticid/internal/policy"
	"github.com/lab47x/agenticid/internal/proc"
)

// Request is one agent turn.
type Request struct {
	Model      string // sub-model, e.g. "opus"; empty = the CLI's default
	Prompt     string // text sent for this turn
	System     string // extra system instructions
	ResumeID   string // native session/thread id to continue; empty = new
	JSONSchema string // optional JSON Schema for structured output
	// Grant is what the run may do, from the run policy: its folder,
	// tools, sandbox, private files and time limit. Adapters translate it
	// into flags and decide nothing themselves.
	Grant policy.Grant
}

// EventType is the kind of a streamed event.
type EventType int

const (
	EventDelta EventType = iota // text for the reply
	EventTool                   // the agent used a tool (summary in Text)
)

// Event is streamed while a turn runs.
type Event struct {
	Type EventType
	Text string
}

// Usage is what a turn consumed.
type Usage struct {
	InputTokens  int64
	OutputTokens int64
	CachedTokens int64
	// CostUSD is cumulative for the whole native session when Cumulative is
	// true (Claude reports conversation totals on --resume).
	CostUSD    float64
	Cumulative bool
}

// Result is the outcome of a finished turn.
type Result struct {
	Text      string
	NativeID  string
	Usage     Usage
	ToolCalls int
}

// Error is a provider failure with a category for the API and the log.
type Error struct {
	Type    string // auth_error, rate_limit, timeout, provider_error, not_installed
	Message string
}

func (e *Error) Error() string { return e.Type + ": " + e.Message }

// Agent is a CLI-backed provider: Claude Code or Codex.
type Agent interface {
	// Run runs one turn, streaming events to emit.
	Run(ctx context.Context, req Request, emit func(Event)) (*Result, error)
	// Check reports whether runs can use the CLI: found, new enough and
	// signed in, under the environment its runs get.
	Check(ctx context.Context) Readiness
}

// ---- shared process plumbing ----

// withTimeout applies a run's time limit; zero means none.
func withTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, d)
}

// SafeEnv builds a minimal environment for child CLIs: enough for them to find
// their own install, and nothing else from AgenticID's environment. The
// user's own CLAUDE_CONFIG_DIR and CODEX_HOME are left out: each CLI gets
// AgenticID's settings folder instead (see cliEnv).
func SafeEnv(extra map[string]string) []string {
	keep := []string{
		"PATH", "HOME", "USER", "LOGNAME", "SHELL", "LANG", "LC_ALL", "LC_CTYPE", "TZ", "TMPDIR",
		"XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_STATE_HOME", "XDG_RUNTIME_DIR",
		"CLAUDE_CODE_OAUTH_TOKEN",
		"HTTPS_PROXY", "HTTP_PROXY", "NO_PROXY", "https_proxy", "http_proxy", "no_proxy", "SSL_CERT_FILE", "NODE_EXTRA_CA_CERTS",
		// Windows
		"USERPROFILE", "APPDATA", "LOCALAPPDATA", "SystemRoot", "SYSTEMROOT", "ComSpec", "PATHEXT", "TEMP", "TMP",
		"ProgramData", "ProgramFiles", "ProgramFiles(x86)", "HOMEDRIVE", "HOMEPATH", "CLAUDE_CODE_GIT_BASH_PATH",
	}
	var env []string
	for _, k := range keep {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	for k, v := range extra {
		if v != "" {
			env = append(env, k+"="+v)
		}
	}
	return env
}

// cliEnv is SafeEnv plus a CLI's settings folder in the variable that names
// it (CLAUDE_CONFIG_DIR or CODEX_HOME). The folder is created, readable only
// by this user, if it does not exist; an empty dir leaves the CLI's default.
func cliEnv(extra map[string]string, settingsVar, dir string) ([]string, error) {
	env := SafeEnv(extra)
	if dir == "" {
		return env, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, &Error{Type: "provider_error", Message: fmt.Sprintf("cannot create the settings folder %s: %v", dir, err)}
	}
	return append(env, settingsVar+"="+dir), nil
}

// lineHandler gets each stdout line; returning an error stops the run.
type lineHandler func(line []byte) error

// runJSONL starts a CLI (a path from resolveCLI), writes stdin, and feeds
// stdout lines to handle. On context cancel it interrupts the process, then
// kills it after 10s.
func runJSONL(ctx context.Context, bin string, args []string, dir string, env []string, stdin string, handle lineHandler) (stderr string, err error) {
	cmd := proc.Prepare(exec.CommandContext(ctx, bin, args...))
	cmd.Dir = dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Cancel = func() error {
		if runtime.GOOS == "windows" {
			return cmd.Process.Kill()
		}
		return cmd.Process.Signal(os.Interrupt)
	}
	cmd.WaitDelay = 10 * time.Second
	var errBuf limitedBuffer
	cmd.Stderr = &errBuf
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	if err := cmd.Start(); err != nil {
		if errors.Is(err, exec.ErrNotFound) || os.IsNotExist(err) {
			return "", &Error{Type: "not_installed", Message: fmt.Sprintf("%s not found; run `agid setup`", bin)}
		}
		return "", err
	}
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 64*1024), 32*1024*1024)
	var handleErr error
	for sc.Scan() {
		if handleErr != nil {
			continue // drain
		}
		line := sc.Bytes()
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		handleErr = handle(line)
	}
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errBuf.String(), &Error{Type: "timeout", Message: "the run took longer than its time limit"}
		}
		return errBuf.String(), ctx.Err()
	}
	if handleErr != nil {
		return errBuf.String(), handleErr
	}
	if sc.Err() != nil && !errors.Is(sc.Err(), io.EOF) {
		return errBuf.String(), sc.Err()
	}
	return errBuf.String(), waitErr
}

// CheckLauncher refuses Windows batch launchers. Windows runs a .cmd or .bat
// file through cmd.exe, and Go quotes arguments for ordinary programs, not for
// cmd.exe, so request text in the arguments (model name, system prompt,
// schema, folder) could run commands. npm installs Claude Code and Codex as
// .cmd shims; AgenticID needs the native .exe instead.
func CheckLauncher(path, goos string) error {
	if goos != "windows" {
		return nil
	}
	switch strings.ToLower(filepath.Ext(path)) {
	case ".cmd", ".bat":
		return &Error{Type: "not_installed", Message: fmt.Sprintf(
			"%s is a batch launcher, which SubsRelay will not run on Windows; point `binary` under [claude] or [codex] in config.toml at the native .exe, or run `agid setup`", path)}
	}
	return nil
}

// limitedBuffer keeps the last 8 KB written to it.
type limitedBuffer struct{ b []byte }

func (l *limitedBuffer) Write(p []byte) (int, error) {
	l.b = append(l.b, p...)
	if len(l.b) > 8192 {
		l.b = l.b[len(l.b)-8192:]
	}
	return len(p), nil
}

func (l *limitedBuffer) String() string { return strings.TrimSpace(string(l.b)) }

// classify maps CLI error text to an error type.
func classify(msg string) string {
	m := strings.ToLower(msg)
	switch {
	case strings.Contains(m, "not logged in"), strings.Contains(m, "login"), strings.Contains(m, "auth"),
		strings.Contains(m, "unauthorized"), strings.Contains(m, "401"):
		return "auth_error"
	case strings.Contains(m, "rate limit"), strings.Contains(m, "usage limit"), strings.Contains(m, "429"),
		strings.Contains(m, "quota"):
		return "rate_limit"
	default:
		return "provider_error"
	}
}
