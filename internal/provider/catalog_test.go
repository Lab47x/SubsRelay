package provider

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
)

type catalogAgent struct {
	Agent
	calls atomic.Int32
}

func (a *catalogAgent) listModels(context.Context) []string {
	if a.calls.Add(1) > 1 {
		return nil
	}
	return []string{"alpha", "alpha", "beta", ""}
}

func TestPickerCatalog(t *testing.T) {
	cfg := config.Default()
	cfg.Antigravity.Enabled = true
	cfg.Claude.Enabled = true
	cfg.Claude.Models = []string{"manual"}
	r := NewRegistry(cfg, nil)
	a, b := &catalogAgent{}, &catalogAgent{}
	r.Use(NameAntigravity, a)
	r.Use(NameClaude, b)
	if m, ok := r.Resolve("antigravity/alpha"); !ok || m.Sub != "alpha" || a.calls.Load() != 0 {
		t.Fatal("routing should not start discovery")
	}
	check := func() {
		if got := ids(r.Models()); got != "claude-code,claude-code/manual,antigravity,antigravity/alpha,antigravity/beta" {
			t.Errorf("models = %q", got)
		}
	}
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(check)
	}
	wg.Wait()
	if a.calls.Load() != 1 || b.calls.Load() != 0 {
		t.Fatal("duplicate refresh or explicit list ignored")
	}
	r.agyModels.next = time.Time{}
	check() // retain the previous list after a failed refresh
	if a.calls.Load() != 2 {
		t.Fatal("did not refresh")
	}
}

func TestCodexPickerPages(t *testing.T) {
	n := 0
	got, err := codexCatalog(context.Background(), func(_ context.Context, method string, args any) (json.RawMessage, error) {
		n++
		p := args.(map[string]any)
		if method != "model/list" || p["includeHidden"] != false {
			t.Fatalf("%s %v", method, p)
		}
		if n == 1 {
			return json.RawMessage(`{"data":[{"id":"one","model":"usable"},{"id":"secret","hidden":true}],"nextCursor":"page2"}`), nil
		}
		if p["cursor"] != "page2" || n > 2 {
			t.Fatal("bad pagination")
		}
		return json.RawMessage(`{"data":[{"id":"two"}],"nextCursor":null}`), nil
	})
	if err != nil || !slices.Equal(got, []string{"usable", "two"}) {
		t.Fatalf("got %v, err %v", got, err)
	}
}

func TestAntigravityPicker(t *testing.T) {
	got := agyModels("Available models:\n  - gemini-4-high  description\nmodel-1.2\n")
	if !slices.Equal(got, []string{"gemini-4-high", "model-1.2"}) {
		t.Fatal(got)
	}
	if (&Antigravity{GOOS: "darwin"}).listModels(context.Background()) != nil {
		t.Fatal("Antigravity on Mac")
	}
}

// TestClaudeListModels runs Claude Code's model discovery against a fake CLI:
// it must ask only for the SDK initialize reply, never send a user message,
// keep the restricted flags, and read the model picker from the reply.
func TestClaudeListModels(t *testing.T) {
	dir := t.TempDir()
	args, first, more := filepath.Join(dir, "args"), filepath.Join(dir, "stdin"), filepath.Join(dir, "more")
	record := `printf '%s\n' "$@" > '` + args + `'
read -r line
printf '%s\n' "$line" > '` + first + `'
if read -r extra; then printf '%s\n' "$extra" > '` + more + `'; fi
`
	reply := `{"type":"system","subtype":"warning"}
{"type":"control_response","response":{"request_id":"other","response":{"models":[{"value":"wrong"}]}}}
{"type":"control_response","response":{"subtype":"success","request_id":"catalog","response":{"models":[{"value":"default","resolvedModel":"claude-default-x"},{"value":"opus","resolvedModel":"claude-opus-x"},{"value":"sonnet"}]}}}`
	bin := fakeCLI(t, "claude", "2.1.300 (Claude Code)", record+"printf '%s\\n' '"+strings.ReplaceAll(reply, "\n", "' '")+"'")
	got := (&Claude{Binary: bin, SettingsDir: t.TempDir()}).listModels(t.Context())
	if want := []string{"claude-default-x", "opus", "claude-opus-x", "sonnet"}; !slices.Equal(got, want) {
		t.Fatalf("models %q, want %q", got, want)
	}
	b, err := os.ReadFile(args)
	if err != nil {
		t.Fatal(err)
	}
	argv := strings.Fields(string(b))
	for _, want := range [][]string{{"-p"}, {"--input-format", "stream-json"}, {"--output-format", "stream-json"}, {"--restricted"}, {"--strict-mcp-config"}} {
		i := slices.Index(argv, want[0])
		if i < 0 || (len(want) == 2 && (i+1 >= len(argv) || argv[i+1] != want[1])) {
			t.Errorf("missing %v in %q", want, argv)
		}
	}
	line, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	var req struct {
		Type      string
		RequestID string `json:"request_id"`
		Request   struct{ Subtype string }
	}
	if err := json.Unmarshal(line, &req); err != nil || req.Type != "control_request" || req.RequestID != "catalog" || req.Request.Subtype != "initialize" {
		t.Fatalf("stdin %q", line)
	}
	if b, err := os.ReadFile(more); err == nil {
		t.Fatalf("sent more than the initialize request: %q", b)
	}

	// A CLI that answers nothing gives no list, and no error.
	silent := fakeCLI(t, "claude", "2.1.300 (Claude Code)", "exit 0")
	if got := (&Claude{Binary: silent, SettingsDir: t.TempDir()}).listModels(t.Context()); got != nil {
		t.Fatalf("silent CLI gave %q", got)
	}
}
