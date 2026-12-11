package provider

import (
	"strings"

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
	Provider string // NameClaude, NameCodex or NameOpenRouter
	Sub      string // the CLI's model name or the OpenRouter id; empty = the CLI's default
}

// Registry builds the provider adapters from the configuration and secrets,
// and knows which model ids they expose. The server and setup reach every
// provider through it, so neither needs to know how a provider is wired.
type Registry struct {
	cfg    *config.Config
	agents map[string]Agent // CLI adapters, built whether or not they are enabled
	or     *OpenRouter      // nil unless enabled with a key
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
	r.agents[NameClaude] = &Claude{Binary: orDefault(cfg.Claude.Binary, "claude"), ExtraArgs: cfg.Claude.ExtraArgs, ExtraEnv: claudeEnv}
	codexEnv := map[string]string{}
	if cfg.Codex.Auth == "api_key" {
		codexEnv["CODEX_API_KEY"] = sec.CodexAPIKey
	}
	r.agents[NameCodex] = &Codex{Binary: orDefault(cfg.Codex.Binary, "codex"), ExtraArgs: cfg.Codex.ExtraArgs, ExtraEnv: codexEnv}
	if cfg.OpenRouter.Enabled && sec.OpenRouterKey != "" {
		r.or = &OpenRouter{BaseURL: cfg.OpenRouter.BaseURL, Key: sec.OpenRouterKey}
	}
	return r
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

// Models lists every model id the configuration exposes.
func (r *Registry) Models() []Model {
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

// Resolve maps a client's model id to a model. Claude Code and Codex also
// accept model names the config does not list.
func (r *Registry) Resolve(id string) (Model, bool) {
	for _, m := range r.Models() {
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

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}
