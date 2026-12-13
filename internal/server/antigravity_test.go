package server

import (
	"testing"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
)

// TestAntigravityModels checks that antigravity/<model> runs through the
// agent path, resumes its session, and is listed. Client tools are in
// TestClientToolsForgetThread.
func TestAntigravityModels(t *testing.T) {
	e := newEnv(t, func(c *config.Config) { c.Antigravity.Enabled = true })
	agy := &fakeAgent{}
	e.srv.Providers.Use(provider.NameAntigravity, agy)

	r := e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "antigravity/gemini-4-hydrogen-high",
		"messages": msgs("system", "Be brief.", "user", "hi")}, nil)
	m := decode(t, r)
	if r.StatusCode != 200 {
		t.Fatalf("chat: %d %v", r.StatusCode, m)
	}
	req := agy.last()
	if req.Model != "gemini-4-hydrogen-high" || req.Prompt != "hi" || req.System != "Be brief." {
		t.Fatalf("request %+v", req)
	}
	session := r.Header.Get("X-Agid-Session")
	r = e.do("POST", "/v1/chat/completions", e.key, map[string]any{"model": "antigravity/gemini-4-hydrogen-high",
		"messages": msgs("system", "Be brief.", "user", "hi", "assistant", "Hello world", "user", "and then?")}, nil)
	decode(t, r)
	if r.StatusCode != 200 || r.Header.Get("X-Agid-Session") != session || agy.last().ResumeID != "native-1" {
		t.Fatalf("second turn: %d, session %q (was %q), resume %q", r.StatusCode, r.Header.Get("X-Agid-Session"), session, agy.last().ResumeID)
	}

	if n := len(agy.reqs); n != 2 {
		t.Fatalf("%d runs, want 2", n)
	}

	ids := decode(t, e.do("GET", "/v1/models", e.key, nil, nil))
	found := false
	for _, d := range ids["data"].([]any) {
		if d := d.(map[string]any); d["id"] == "antigravity" && d["owned_by"] == "antigravity" {
			found = true
		}
	}
	if !found {
		t.Fatalf("models %v", ids)
	}
}
