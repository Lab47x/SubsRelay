package provider

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/lab47x/agenticid/internal/config"
)

// modelServer answers GET /v1/models with models and counts the calls.
func modelServer(t *testing.T, calls *atomic.Int32, models ...string) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			w.WriteHeader(404)
			return
		}
		if calls != nil {
			calls.Add(1)
		}
		var data []map[string]string
		for _, m := range models {
			data = append(data, map[string]string{"id": m})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	t.Cleanup(s.Close)
	return s
}

func TestLocalOfferedIsCached(t *testing.T) {
	var calls atomic.Int32
	s := modelServer(t, &calls, "b", "a")
	l := &Local{Name: "ollama", BaseURL: s.URL + "/v1"}
	for i := 0; i < 3; i++ {
		if got := strings.Join(l.Offered(context.Background()), ","); got != "a,b" {
			t.Fatalf("offered %q", got)
		}
	}
	if calls.Load() != 1 {
		t.Fatalf("listed %d times, want once", calls.Load())
	}
	// A service may actually be listening on loopback, even on port 1.
	unreachable := &http.Client{Transport: &http.Transport{
		DialContext: func(context.Context, string, string) (net.Conn, error) { return nil, net.ErrClosed },
	}}
	fixed := &Local{Name: "lab", BaseURL: s.URL + "/v1", Client: unreachable, Models: []string{"x"}}
	if got := fixed.Offered(context.Background()); len(got) != 1 || got[0] != "x" {
		t.Fatalf("configured list: %v", got)
	}
	down := &Local{Name: "down", BaseURL: s.URL + "/v1", Client: unreachable}
	if got := down.Offered(context.Background()); len(got) != 0 {
		t.Fatalf("a server that is down offers %v", got)
	}
	if r := down.Check(context.Background()); r.Ready || !strings.Contains(r.Detail, "not reachable") {
		t.Fatalf("down: %+v", r)
	}
	if r := l.Check(context.Background()); !r.Ready || r.Detail != "2 models offered" {
		t.Fatalf("up: %+v", r)
	}
}

func TestRegistryLocal(t *testing.T) {
	s := modelServer(t, nil, "qwen3:8b")
	cfg := config.Default()
	cfg.Local = []config.LocalSource{{Name: "ollama", BaseURL: s.URL + "/v1"}, {Name: "lab", BaseURL: s.URL + "/v1", Models: []string{"small"}}}
	r := NewRegistry(cfg, &config.Secrets{SourceKeys: map[string]string{"lab": "k"}})
	if r.Local("lab").Key != "k" || r.Local("ollama").Key != "" || r.Local("nope") != nil {
		t.Fatal("sources built wrong")
	}
	for _, c := range []struct {
		id   string
		ok   bool
		prov string
		sub  string
	}{
		{"ollama/qwen3:8b", true, "ollama", "qwen3:8b"},
		{"ollama/not-listed", true, "ollama", "not-listed"}, // the server decides
		{"lab/small", true, "lab", "small"},
		{"lab/big", false, "", ""}, // the config's list decides
		{"ollama/", false, "", ""},
		{"other/x", false, "", ""},
	} {
		m, ok := r.Resolve(c.id)
		if ok != c.ok || m.Provider != c.prov || m.Sub != c.sub {
			t.Errorf("Resolve(%q) = %+v, %v", c.id, m, ok)
		}
	}
	var ids []string
	for _, m := range r.Models() {
		ids = append(ids, m.ID)
	}
	if got := strings.Join(ids, " "); !strings.Contains(got, "ollama/qwen3:8b") || !strings.Contains(got, "lab/small") {
		t.Fatalf("models %q", got)
	}
	st := r.Status(context.Background())
	if len(st) != 7 || st[2].Name != NameAntigravity || st[4].Name != NameChatGPT || st[5].Name != "ollama" || !st[5].Ready || st[6].Name != "lab" {
		t.Fatalf("status %+v", st)
	}
}

func TestFindSources(t *testing.T) {
	s := modelServer(t, nil, "llama3.2")
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(s.URL, "http://"))
	old := knownSources
	knownSources = []struct{ kind, name, port string }{{"Ollama", "ollama", port}, {"LM Studio", "lmstudio", "1"}}
	t.Cleanup(func() { knownSources = old })
	found := findSources(context.Background(), []string{"127.0.0.1"})
	if len(found) != 1 || found[0].Name != "ollama" || found[0].BaseURL != "http://127.0.0.1:"+port+"/v1" || found[0].Models[0] != "llama3.2" {
		t.Fatalf("found %+v", found)
	}
}
