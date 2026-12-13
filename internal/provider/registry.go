package provider

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/lab47x/agenticid/internal/config"
)

// Provider names, as they appear in model ids, the request log and the
// dashboard.
const (
	NameClaude     = "claude-code"
	NameCodex      = "codex"
	NameOpenRouter = "openrouter"
)

// Model is a model id a client can call.
type Model struct {
	ID       string // as the client names it, e.g. claude-code/opus
	Provider string // NameClaude, NameCodex, NameOpenRouter or a Local model source's name
	Sub      string // the CLI's model name, the OpenRouter id or the source's model; empty = the CLI's default
}

// Registry builds the provider adapters from the configuration and secrets,
// and knows which model ids they expose. The server and setup reach every
// provider through it, so neither needs to know how a provider is wired.
type Registry struct {
	cfg    *config.Config
	agents map[string]Agent // CLI adapters, built whether or not they are enabled
	or     *OpenRouter      // nil unless enabled with a key
	orKey  bool             // an OpenRouter key is saved
	locals []*Local         // the Local model sources, in config order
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
	r.orKey = sec.OpenRouterKey != ""
	if cfg.OpenRouter.Enabled && r.orKey {
		r.or = &OpenRouter{BaseURL: cfg.OpenRouter.BaseURL, Key: sec.OpenRouterKey}
	}
	for _, src := range cfg.Local {
		r.locals = append(r.locals, &Local{Name: src.Name, BaseURL: src.BaseURL, Key: sec.SourceKeys[src.Name], Models: src.Models})
	}
	return r
}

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
	out := make([]Readiness, 3+len(r.locals))
	var wg sync.WaitGroup
	for i, name := range []string{NameClaude, NameCodex} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[i] = r.Check(ctx, name)
		}()
	}
	for i, l := range r.locals {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out[3+i] = l.Check(ctx)
		}()
	}
	wg.Wait()
	n := len(r.cfg.OpenRouter.Models)
	out[2] = Readiness{Name: NameOpenRouter, Enabled: r.cfg.OpenRouter.Enabled, SignedIn: r.orKey,
		Detail: fmt.Sprintf("%d models exposed", n), Ready: r.orKey && n > 0}
	if !r.orKey {
		out[2].Detail = "no API key saved"
	}
	return out
}

func (r *Registry) configured(name string) bool {
	switch name {
	case NameClaude:
		return r.cfg.Claude.Enabled
	case NameCodex:
		return r.cfg.Codex.Enabled
	}
	return r.cfg.OpenRouter.Enabled
}

func (r *Registry) enabled(name string) bool {
	switch name {
	case NameClaude:
		return r.cfg.Claude.Enabled
	case NameCodex:
		return r.cfg.Codex.Enabled
	case NameOpenRouter:
		return r.or != nil
	}
	return false
}

// Models lists every model id the configuration exposes. A Local model
// source without a model list in the config is asked for its own, which
// is reused for a short while.
func (r *Registry) Models() []Model {
	out := r.fixedModels()
	for _, l := range r.locals {
		for _, m := range l.Offered(context.Background()) {
			out = append(out, Model{l.Name + "/" + m, l.Name, m})
		}
	}
	return out
}

// fixedModels are the models of the CLIs and OpenRouter, which need no
// network to list.
func (r *Registry) fixedModels() []Model {
	var out []Model
	for _, p := range []struct {
		name   string
		models []string
	}{{NameClaude, r.cfg.Claude.Models}, {NameCodex, r.cfg.Codex.Models}} {
		if r.Agent(p.name) == nil {
			continue
		}
		out = append(out, Model{p.name, p.name, ""})
		for _, m := range p.models {
			out = append(out, Model{p.name + "/" + m, p.name, m})
		}
	}
	if r.or != nil {
		for _, m := range r.cfg.OpenRouter.Models {
			out = append(out, Model{NameOpenRouter + "/" + m, NameOpenRouter, m})
		}
	}
	return out
}

// Resolve maps a client's model id to a model. Claude Code, Codex and
// Local model sources also accept model names the config does not list.
func (r *Registry) Resolve(id string) (Model, bool) {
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
	for _, m := range r.fixedModels() {
		if m.ID == id {
			return m, true
		}
	}
	for _, name := range []string{NameClaude, NameCodex} {
		if sub, ok := strings.CutPrefix(id, name+"/"); ok && sub != "" && r.Agent(name) != nil {
			return Model{id, name, sub}, true
		}
	}
	return Model{}, false
}
