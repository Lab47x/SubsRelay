package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Local is a Local model source: a model server such as Ollama or LM
// Studio that speaks the OpenAI API. AgenticID passes requests through to it
// unchanged apart from the model name, tools included.
type Local struct {
	Name    string   // the model id prefix
	BaseURL string   // the server's OpenAI-compatible API, e.g. http://127.0.0.1:11434/v1
	Key     string   // sent as a bearer token when the server needs one
	Models  []string // the models offered; empty offers what the server lists
	Client  *http.Client

	mu     sync.Mutex
	listed []string  // the server's models at the last listing
	at     time.Time // when it was listed
}

// localListTTL is how long a source's model list is reused.
const localListTTL = 30 * time.Second

func (l *Local) client() *http.Client {
	if l.Client != nil {
		return l.Client
	}
	return http.DefaultClient
}

// Forward sends an OpenAI chat request to the source with its model
// replaced by model, and writes the answer to w.
func (l *Local) Forward(ctx context.Context, w http.ResponseWriter, body map[string]any, model string) ForwardResult {
	up := upstream{label: l.Name, baseURL: l.BaseURL, key: l.Key, client: l.client()}
	return up.forward(ctx, w, body, model)
}

// ListModels asks the server for its models (GET /models).
func (l *Local) ListModels(ctx context.Context) ([]string, error) {
	return listModels(ctx, l.client(), l.BaseURL, l.Key)
}

// Offered returns the model names the source offers: its configured list,
// or the server's own list, reused for a short while. A server that does
// not answer offers none.
func (l *Local) Offered(ctx context.Context) []string {
	if len(l.Models) > 0 {
		return l.Models
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.at.IsZero() && time.Since(l.at) < localListTTL {
		return l.listed
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	list, err := l.ListModels(ctx)
	if err != nil {
		list = nil
	}
	l.listed, l.at = list, time.Now()
	return list
}

// Check reports whether the source answers.
func (l *Local) Check(ctx context.Context) Readiness {
	r := Readiness{Name: l.Name, Enabled: true, Path: l.BaseURL, SignedIn: true}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	list, err := l.ListModels(ctx)
	if err != nil {
		r.Detail = err.Error()
		return r
	}
	r.Ready = true
	if len(l.Models) > 0 {
		r.Detail = fmt.Sprintf("%s offered, %d on the server", models(len(l.Models)), len(list))
	} else {
		r.Detail = models(len(list)) + " offered"
	}
	return r
}

// models says "1 model" or "n models".
func models(n int) string {
	if n == 1 {
		return "1 model"
	}
	return fmt.Sprintf("%d models", n)
}

// listModels reads an OpenAI-compatible model list.
func listModels(ctx context.Context, c *http.Client, baseURL, key string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(baseURL, "/")+"/models", nil)
	if err != nil {
		return nil, err
	}
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := c.Do(req)
	if err != nil {
		return nil, fmt.Errorf("not reachable at %s", baseURL)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("%s/models answered HTTP %d: %s", strings.TrimRight(baseURL, "/"), resp.StatusCode, extractErrorMessage(b))
	}
	var out struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&out); err != nil {
		return nil, fmt.Errorf("%s/models did not return an OpenAI model list", strings.TrimRight(baseURL, "/"))
	}
	ids := make([]string, 0, len(out.Data))
	for _, m := range out.Data {
		if m.ID != "" {
			ids = append(ids, m.ID)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// FoundSource is a model server that FindSources found.
type FoundSource struct {
	Kind    string // "Ollama" or "LM Studio"
	Name    string // the suggested prefix: "ollama" or "lmstudio"
	BaseURL string
	Models  []string
}

// knownSources are the model servers FindSources looks for, at their
// default ports.
var knownSources = []struct{ kind, name, port string }{
	{"Ollama", "ollama", "11434"},
	{"LM Studio", "lmstudio", "1234"},
}

// FindSources looks for Ollama and LM Studio on this machine (from inside
// a container, on the host Docker Desktop names host.docker.internal).
func FindSources(ctx context.Context) []FoundSource {
	hosts := []string{"127.0.0.1"}
	if _, err := os.Stat("/.dockerenv"); err == nil {
		hosts = append(hosts, "host.docker.internal")
	}
	return findSources(ctx, hosts)
}

func findSources(ctx context.Context, hosts []string) []FoundSource {
	c := &http.Client{Timeout: 2 * time.Second}
	out := make([]*FoundSource, len(knownSources))
	var wg sync.WaitGroup
	for i, k := range knownSources {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, h := range hosts {
				base := "http://" + h + ":" + k.port + "/v1"
				if list, err := listModels(ctx, c, base, ""); err == nil {
					out[i] = &FoundSource{Kind: k.kind, Name: k.name, BaseURL: base, Models: list}
					return
				}
			}
		}()
	}
	wg.Wait()
	var found []FoundSource
	for _, f := range out {
		if f != nil {
			found = append(found, *f)
		}
	}
	return found
}
