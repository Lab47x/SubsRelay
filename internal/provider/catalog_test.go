package provider

import (
	"context"
	"encoding/json"
	"slices"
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
