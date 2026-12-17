package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/lab47x/agenticid/internal/chatgpt"
	"github.com/lab47x/agenticid/internal/config"
)

// Provider names, as they appear in model ids, the request log and the
// dashboard.
const (
	NameClaude      = "claude-code"
	NameCodex       = "codex"
	NameAntigravity = "antigravity"
	NameOpenRouter  = "openrouter"
)

// Model is a model id a client can call.
type Model struct {
	ID       string // as the client names it, e.g. claude-code/opus
	Provider string // NameClaude, NameCodex, NameAntigravity, NameOpenRouter or a Local model source's name
	Sub      string // the CLI's model name, the OpenRouter id or the source's model; empty = the CLI's default
}

// Registry builds the provider adapters from the configuration and secrets,
// and knows which model ids they expose. The server and setup reach every
// provider through it, so neither needs to know how a provider is wired.
type Registry struct {
	claudeModels, agyModels catalog
	cfg                     *config.Config
	agents                  map[string]Agent // CLI adapters, built whether or not they are enabled
	or                      *OpenRouter      // nil unless enabled with a key
	orKey                   bool             // an OpenRouter key is saved
	locals                  []*Local         // the Local model sources, in config order
	gpt                     *ChatGPT         // nil unless enabled
}

// NewRegistry builds the adapters for cfg. The registry reads cfg's enabled
// flags and model lists on every call.
func NewRegistry(cfg *config.Config, sec *config.Secrets) *Registry {
	if sec == nil {
		sec = &config.Secrets{}
	}
	r := &Registry{cfg: cfg, agents: map[string]Agent{}}
	claudeEnv := map[string]string{}
	if cfg.Claude.Auth == "api_key" {
		claudeEnv["ANTHROPIC_API_KEY"] = sec.AnthropicAPIKey
	}
	r.agents[NameClaude] = &Claude{Binary: cfg.Claude.Binary, ExtraArgs: cfg.Claude.ExtraArgs, ExtraEnv: claudeEnv,
		SettingsDir: cfg.ClaudeSettingsDir(), Managed: cfg.ClaudeManaged()}
	codexEnv := map[string]string{}
	if cfg.Codex.Auth == "api_key" {
		codexEnv["CODEX_API_KEY"] = sec.CodexAPIKey
	}
	r.agents[NameCodex] = &Codex{Binary: cfg.Codex.Binary, ExtraArgs: cfg.Codex.ExtraArgs, ExtraEnv: codexEnv,
		SettingsDir: cfg.CodexSettingsDir(), Managed: cfg.CodexManaged()}
	r.agents[NameAntigravity] = &Antigravity{Binary: cfg.Antigravity.Binary, ExtraArgs: cfg.Antigravity.ExtraArgs,
		SettingsDir: cfg.AntigravitySettingsDir()}
	r.orKey = sec.OpenRouterKey != ""
	if cfg.OpenRouter.Enabled && r.orKey {
		r.or = &OpenRouter{BaseURL: cfg.OpenRouter.BaseURL, Key: sec.OpenRouterKey}
	}
	for _, src := range cfg.Local {
		r.locals = append(r.locals, &Local{Name: src.Name, BaseURL: src.BaseURL, Key: sec.SourceKeys[src.Name], Models: src.Models})
	}
	if cfg.ChatGPT.Enabled {
		r.gpt = &ChatGPT{Session: ChatGPTSession(config.Home()), BaseURL: chatgpt.Resource, Models: cfg.ChatGPT.Models}
	}
	return r
}

// ChatGPTSession is the Sign in with ChatGPT saved in the data folder dir.
func ChatGPTSession(dir string) *chatgpt.Session {
	return &chatgpt.Session{Store: &chatgpt.Store{Dir: chatgpt.Dir(dir)}}
}

// ChatGPT returns the ChatGPT plan provider, or nil when it is off.
func (r *Registry) ChatGPT() *ChatGPT { return r.gpt }

// UseChatGPT replaces the ChatGPT provider, for example with one on a fake
// server in tests.
func (r *Registry) UseChatGPT(c *ChatGPT) { r.gpt = c }

// Local returns the Local model source called name, or nil.
func (r *Registry) Local(name string) *Local {
	for _, l := range r.locals {
		if l.Name == name {
			return l
		}
	}
	return nil
}

// Use replaces the adapter for a CLI provider, for example with a fake in
// tests. Whether the provider is enabled still comes from the config.
func (r *Registry) Use(name string, a Agent) { r.agents[name] = a }

// Agent returns the adapter for an enabled CLI provider, or nil.
func (r *Registry) Agent(name string) Agent {
	if !r.enabled(name) {
		return nil
	}
	return r.agents[name]
}

// OpenRouter returns the OpenRouter pass-through, or nil when it is off.
func (r *Registry) OpenRouter() *OpenRouter { return r.or }

// Check reports whether a CLI provider is ready for runs, enabled or not.
func (r *Registry) Check(ctx context.Context, name string) Readiness {
	a, ok := r.agents[name]
	if !ok {
		return Readiness{Name: name, Detail: "unknown provider"}
	}
	st := a.Check(ctx)
	st.Name, st.Enabled = name, r.configured(name)
	return st
}

// Status checks every provider, for the dashboard and `agid doctor`.
func (r *Registry) Status(ctx context.Context) []Readiness {
	clis := []string{NameClaude, NameCodex, NameAntigravity}
	n := len(clis)
	out := make([]Readiness, n+2+len(r.locals))
	var wg sync.WaitGroup
	for i, name := range clis {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = r.Check(ctx, name)
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		out[n+1] = r.chatgptStatus(ctx)
	}()
	for i, l := range r.locals {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[n+2+i] = l.Check(ctx)
		}()
	}
	wg.Wait()
	models := len(r.cfg.OpenRouter.Models)
	out[n] = Readiness{Name: NameOpenRouter, Enabled: r.cfg.OpenRouter.Enabled, SignedIn: r.orKey,
		Detail: fmt.Sprintf("%d models exposed", models), Ready: r.orKey && models > 0}
	if !r.orKey {
		out[n].Detail = "no API key saved"
	}
	return out
}

// chatgptStatus checks the ChatGPT plan provider. When it is off, only the
// saved record is read, to say whether a sign-in exists.
func (r *Registry) chatgptStatus(ctx context.Context) Readiness {
	if r.gpt != nil {
		st := r.gpt.Check(ctx)
		st.Enabled = true
		return st
	}
	st := Readiness{Name: NameChatGPT, Detail: "off: `agid login chatgpt` signs in and turns it on"}
	if c, err := (&chatgpt.Store{Dir: chatgpt.Dir(config.Home())}).Load(); err == nil && c != nil && c.ClientID != "" {
		st.Detail = "off; a sign-in as " + c.Email + " is saved: `agid login chatgpt` turns it on"
	}
	return st
}

func (r *Registry) configured(name string) bool {
	switch name {
	case NameClaude:
		return r.cfg.Claude.Enabled
	case NameCodex:
		return r.cfg.Codex.Enabled
	case NameAntigravity:
		return r.cfg.Antigravity.Enabled
	}
	return r.cfg.OpenRouter.Enabled
}

func (r *Registry) enabled(name string) bool {
	switch name {
	case NameClaude:
		return r.cfg.Claude.Enabled
	case NameCodex:
		return r.cfg.Codex.Enabled
	case NameAntigravity:
		return r.cfg.Antigravity.Enabled
	case NameOpenRouter:
		return r.or != nil
	}
	return false
}

// Models lists every model id the configuration exposes. A Local model
// source without a model list in the config is asked for its own, which
// is reused for a short while.
func (r *Registry) Models() []Model {
	models, _ := r.Catalog(context.Background())
	return models
}

// Catalog also reports Codex discovery failures, keeping the other providers
// usable when the owner needs to renew the Codex sign-in.
func (r *Registry) Catalog(ctx context.Context) ([]Model, error) {
	out, err := r.cliModels(ctx)
	out = append(out, r.openRouterModels()...)
	out = append(out, r.chatgptModels()...)
	for _, l := range r.locals {
		for _, m := range l.Offered(ctx) {
			out = append(out, Model{l.Name + "/" + m, l.Name, m})
		}
	}
	return out, err
}

func (r *Registry) openRouterModels() []Model {
	var out []Model
	if r.or != nil {
		for _, m := range r.cfg.OpenRouter.Models {
			out = append(out, Model{NameOpenRouter + "/" + m, NameOpenRouter, m})
		}
	}
	return out
}

// chatgptModels are the ChatGPT models offered: the configured list, or
// what the account lists.
func (r *Registry) chatgptModels() []Model {
	if r.gpt == nil {
		return nil
	}
	var out []Model
	for _, m := range r.gpt.Offered(context.Background()) {
		out = append(out, Model{NameChatGPT + "/" + m, NameChatGPT, m})
	}
	return out
}

// Resolve maps a client's model id to a model. Claude Code, Codex,
// Antigravity and Local model sources also accept model names the config
// does not list.
func (r *Registry) Resolve(id string) (Model, bool) {
	if sub, ok := strings.CutPrefix(id, NameChatGPT+"/"); ok && sub != "" {
		// The account's own list is checked by OpenAI, which knows it best.
		if r.gpt == nil || (len(r.gpt.Models) > 0 && !slices.Contains(r.gpt.Models, sub)) {
			return Model{}, false
		}
		return Model{id, NameChatGPT, sub}, true
	}
	for _, l := range r.locals {
		// Without a model list in the config, the source itself says
		// whether it has the model.
		if sub, ok := strings.CutPrefix(id, l.Name+"/"); ok && sub != "" {
			if len(l.Models) > 0 && !slices.Contains(l.Models, sub) {
				return Model{}, false
			}
			return Model{id, l.Name, sub}, true
		}
	}
	for _, m := range r.openRouterModels() {
		if m.ID == id {
			return m, true
		}
	}
	for _, name := range []string{NameClaude, NameCodex, NameAntigravity} {
		if id == name && r.Agent(name) != nil {
			return Model{id, name, ""}, true
		}
		if sub, ok := strings.CutPrefix(id, name+"/"); ok && sub != "" && r.Agent(name) != nil {
			return Model{id, name, sub}, true
		}
	}
	return Model{}, false
}
