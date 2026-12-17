// Package config loads and saves AgenticID's settings and secrets.
//
// Everything lives in one data folder: $AGID_HOME, or ~/.agenticid.
//
//	config.toml   settings (safe to read and edit)
//	secret        random server secret used to hash API keys (0600)
//	secrets.json  provider secrets AgenticID itself owns, such as the OpenRouter key (0600)
//	state.db      SQLite: API keys, sessions, request log
//	settings/     each Agent CLI's own settings folder and sign-in (0700)
//	cli/          SubsRelay's own copies of Claude Code and Codex
//	account/      this Machine's link to its SubsRelay Account (0700)
package config

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
)

const DefaultListen = "127.0.0.1:8787"

// Config is the content of config.toml.
type Config struct {
	Listen        string `toml:"listen"`
	TLSCert       string `toml:"tls_cert,omitempty"`
	TLSKey        string `toml:"tls_key,omitempty"`
	Workspace     string `toml:"workspace"`
	LogContent    bool   `toml:"log_content"`
	RetentionDays int    `toml:"retention_days"`
	// CLIUpdates is how SubsRelay's own CLI copies (cli/ in the data
	// folder) are updated: "auto" (the default: `agid serve` checks daily)
	// or "off" (only `agid cli update`).
	CLIUpdates string `toml:"cli_updates,omitempty"`

	Claude     ClaudeConfig     `toml:"claude"`
	Codex      CodexConfig      `toml:"codex"`
	OpenRouter OpenRouterConfig `toml:"openrouter"`
	// Antigravity is Google's Antigravity CLI (`agy`), as a chat model.
	Antigravity AntigravityConfig `toml:"antigravity"`
	// ChatGPT is the Owner's ChatGPT plan through Sign in with ChatGPT.
	ChatGPT ChatGPTConfig `toml:"chatgpt"`
	// Local are the Local model sources, written [[local]].
	Local []LocalSource `toml:"local,omitempty"`

	Dashboard DashboardConfig    `toml:"dashboard"`
	Profiles  map[string]Profile `toml:"profiles"`
}

type ClaudeConfig struct {
	Enabled bool   `toml:"enabled"`
	Binary  string `toml:"binary,omitempty"`
	// DetectedBinary records an automatic choice. A hand-edited binary stays pinned.
	DetectedBinary string `toml:"detected_binary,omitempty"`
	// Managed runs SubsRelay's own copy of Claude Code, which it installs
	// and keeps up to date in cli/ of the data folder, instead of Binary or
	// the user's own install.
	Managed bool `toml:"managed,omitempty"`
	// Auth is "subscription" (the CLI's own sign-in) or "api_key"
	// (ANTHROPIC_API_KEY from secrets.json is passed to the CLI).
	Auth string `toml:"auth"`
	// Models are the sub-model names exposed as claude-code/<name>.
	Models []string `toml:"models"`
	// ExtraArgs are appended to every claude invocation.
	ExtraArgs []string `toml:"extra_args,omitempty"`
	// SettingsDir is the settings folder Claude Code runs with
	// (CLAUDE_CONFIG_DIR), which holds its sign-in for AgenticID. Empty
	// means AgenticID's own, settings/claude-code in the data folder.
	SettingsDir string `toml:"settings_dir,omitempty"`
}

type CodexConfig struct {
	Enabled bool   `toml:"enabled"`
	Binary  string `toml:"binary,omitempty"`
	// DetectedBinary records an automatic choice. A hand-edited binary stays pinned.
	DetectedBinary string `toml:"detected_binary,omitempty"`
	// Managed runs SubsRelay's own copy of Codex, as for Claude Code.
	Managed   bool     `toml:"managed,omitempty"`
	Auth      string   `toml:"auth"`
	Models    []string `toml:"models"`
	ExtraArgs []string `toml:"extra_args,omitempty"`
	// SettingsDir is the settings folder Codex runs with (CODEX_HOME),
	// which holds its sign-in for AgenticID. Empty means AgenticID's own,
	// settings/codex in the data folder.
	SettingsDir string `toml:"settings_dir,omitempty"`
}

// AntigravityConfig turns on antigravity/<model>: Google's Antigravity CLI
// (`agy`), signed in for SubsRelay with `agid login antigravity`. Runs are
// chat only for now; the CLI gets no tools. Not offered on macOS yet.
type AntigravityConfig struct {
	Enabled bool   `toml:"enabled"`
	Binary  string `toml:"binary,omitempty"`
	// DetectedBinary records an automatic choice. A hand-edited binary stays pinned.
	DetectedBinary string `toml:"detected_binary,omitempty"`
	// Models are the model names exposed as antigravity/<name>; other
	// names are passed to the CLI too.
	Models []string `toml:"models,omitempty"`
	// ExtraArgs are appended to every agy invocation.
	ExtraArgs []string `toml:"extra_args,omitempty"`
	// SettingsDir is the home folder agy runs with, which holds its
	// settings and its sign-in for SubsRelay. Empty means
	// settings/antigravity in the data folder.
	SettingsDir string `toml:"settings_dir,omitempty"`
}

// ChatGPTConfig turns on chatgpt/<model>: requests that use the Owner's
// ChatGPT Plus or Pro plan through Sign in with ChatGPT (`agid login
// chatgpt`). The sign-in lives in chatgpt/ in the data folder.
type ChatGPTConfig struct {
	Enabled bool `toml:"enabled"`
	// Models limits the models offered as chatgpt/<model>; empty offers
	// every model the account lists.
	Models []string `toml:"models,omitempty"`
}

type OpenRouterConfig struct {
	Enabled bool   `toml:"enabled"`
	BaseURL string `toml:"base_url"`
	// Models are OpenRouter ids such as "google/gemini-2.5-pro", exposed as
	// openrouter/<id>.
	Models []string `toml:"models"`
}

// LocalSource is a Local model source: a model server on the Owner's
// machine or network, such as Ollama or LM Studio, that speaks the OpenAI
// API. Its models are offered as <name>/<model>.
type LocalSource struct {
	// Name is the prefix of the source's model ids, such as "ollama".
	Name string `toml:"name"`
	// BaseURL is the server's OpenAI-compatible API, such as
	// http://127.0.0.1:11434/v1.
	BaseURL string `toml:"base_url"`
	// Models limits the models offered; empty offers whatever the server
	// lists.
	Models []string `toml:"models,omitempty"`
}

// reservedSourceNames are model id prefixes that belong to other providers.
var reservedSourceNames = map[string]bool{
	"claude-code": true, "codex": true, "openrouter": true, "antigravity": true, "chatgpt": true,
	"agid": true, "subsrelay": true, "agenticid": true, "local": true,
}

var sourceName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// CheckSource reports whether a Local model source's name and URL are
// usable, and the name not taken by another provider or source in c.
func (c *Config) CheckSource(src LocalSource) error {
	if !sourceName.MatchString(src.Name) {
		return fmt.Errorf("a source name is 1 to 32 lowercase letters, digits or dashes, such as ollama, not %q", src.Name)
	}
	if reservedSourceNames[src.Name] {
		return fmt.Errorf("%q is taken by another provider; pick another name", src.Name)
	}
	u, err := url.Parse(src.BaseURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return fmt.Errorf("source %s: base_url must be an http or https URL such as http://127.0.0.1:11434/v1, not %q", src.Name, src.BaseURL)
	}
	n := 0
	for _, other := range c.Local {
		if other.Name == src.Name {
			n++
		}
	}
	if n > 1 {
		return fmt.Errorf("two local model sources are named %q", src.Name)
	}
	return nil
}

// Source returns the Local model source called name, or nil.
func (c *Config) Source(name string) *LocalSource {
	for i := range c.Local {
		if c.Local[i].Name == name {
			return &c.Local[i]
		}
	}
	return nil
}

type DashboardConfig struct {
	Enabled      bool   `toml:"enabled"`
	PasswordHash string `toml:"password_hash,omitempty"`
}

// Profile is what an API key is allowed to do.
type Profile struct {
	Description string `toml:"description,omitempty"`
	// Models are allowed model ids. Entries may end in "*" as a prefix match;
	// "*" alone allows every configured model.
	Models []string `toml:"models"`
	// Folders the agent may run in. Empty means the global workspace only.
	Folders []string `toml:"folders,omitempty"`

	ClaudePermissionMode string   `toml:"claude_permission_mode"`
	ClaudeAllowedTools   []string `toml:"claude_allowed_tools"`
	CodexSandbox         string   `toml:"codex_sandbox"`

	MaxConcurrent  int `toml:"max_concurrent"`
	RunsPerHour    int `toml:"runs_per_hour"`
	TimeoutSeconds int `toml:"timeout_seconds"`
}

// Secrets is the content of secrets.json.
type Secrets struct {
	OpenRouterKey   string `json:"openrouter_key,omitempty"`
	AnthropicAPIKey string `json:"anthropic_api_key,omitempty"`
	CodexAPIKey     string `json:"codex_api_key,omitempty"`
	// SourceKeys are API keys for Local model sources that need one, by
	// source name.
	SourceKeys map[string]string `json:"source_keys,omitempty"`
}

// BaseURL is the address programs on this computer call, such as
// http://127.0.0.1:8787/v1: the listen address, with an address that listens
// everywhere replaced by 127.0.0.1.
func (c *Config) BaseURL() string {
	host, p, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return "http://127.0.0.1:8787/v1"
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	scheme := "http"
	if c.TLSCert != "" {
		scheme = "https"
	}
	return fmt.Sprintf("%s://%s/v1", scheme, net.JoinHostPort(host, p))
}

// Home returns the data folder.
func Home() string {
	if h := os.Getenv("AGID_HOME"); h != "" {
		return h
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ".agenticid"
	}
	return filepath.Join(home, ".agenticid")
}

func Path(name string) string { return filepath.Join(Home(), name) }

// ExpandHome replaces a leading ~ (alone, or followed by a path separator)
// with the user's home folder. Other paths are returned unchanged.
func ExpandHome(p string) string {
	if p != "~" && !strings.HasPrefix(p, "~/") && !(runtime.GOOS == "windows" && strings.HasPrefix(p, `~\`)) {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	return filepath.Join(home, p[1:])
}

// SettingsRoot is the folder in the data folder dir that holds AgenticID's
// own settings folder for each Agent CLI.
func SettingsRoot(dir string) string { return filepath.Join(dir, "settings") }

// CLIRoot is the folder in the data folder dir that holds SubsRelay's own
// copies of the Agent CLIs.
func CLIRoot(dir string) string { return filepath.Join(dir, "cli") }

// ClaudeManaged is the folder of SubsRelay's own CLI copies when Claude Code
// runs from it, or "".
func (c *Config) ClaudeManaged() string { return managedRoot(c.Claude.Managed) }

// CodexManaged is the folder of SubsRelay's own CLI copies when Codex runs
// from it, or "".
func (c *Config) CodexManaged() string { return managedRoot(c.Codex.Managed) }

func managedRoot(on bool) string {
	if !on {
		return ""
	}
	return CLIRoot(Home())
}

// ClaudeSettingsDir is the settings folder Claude Code runs with.
func (c *Config) ClaudeSettingsDir() string {
	return settingsDir(c.Claude.SettingsDir, "claude-code")
}

// CodexSettingsDir is the settings folder Codex runs with.
func (c *Config) CodexSettingsDir() string {
	return settingsDir(c.Codex.SettingsDir, "codex")
}

// AntigravitySettingsDir is the home folder the Antigravity CLI runs with.
func (c *Config) AntigravitySettingsDir() string {
	return settingsDir(c.Antigravity.SettingsDir, "antigravity")
}

func settingsDir(set, name string) string {
	if set = strings.TrimSpace(set); set != "" {
		return ExpandHome(set)
	}
	return filepath.Join(SettingsRoot(Home()), name)
}

// PrivatePaths lists the files and folders in the data folder dir that agent
// runs must not read: settings, secrets, the key-hashing secret, their
// temporary copies, the database (with SQLite's WAL and journal files),
// service logs, the Agent CLIs' own settings folders with their sign-ins,
// and the Machine's link to its SubsRelay Account. The workspace folder is not in the list, so the default
// workspace inside the data folder keeps working.
func PrivatePaths(dir string) []string {
	var out []string
	for _, n := range []string{
		"config.toml", "secret", "secrets.json",
		"config.toml.tmp", "secret.tmp", "secrets.json.tmp", // writeFileAtomic's temp copies
		"state.db", "state.db-wal", "state.db-shm", "state.db-journal",
		"logs", "settings", "chatgpt", "account",
	} {
		out = append(out, filepath.Join(dir, n))
	}
	return out
}

// Default returns a fresh configuration with safe defaults.
func Default() *Config {
	ws := os.Getenv("AGID_WORKSPACE")
	if ws == "" {
		ws = filepath.Join(Home(), "workspace")
	}
	return &Config{
		Listen:        DefaultListen,
		Workspace:     ws,
		RetentionDays: 90,
		Claude:        ClaudeConfig{Auth: "subscription", Models: []string{"opus", "sonnet", "haiku"}},
		Codex:         CodexConfig{Auth: "subscription"},
		OpenRouter:    OpenRouterConfig{BaseURL: "https://openrouter.ai/api/v1"},
		Dashboard:     DashboardConfig{Enabled: true},
		Profiles:      DefaultProfiles(),
	}
}

// DefaultProfiles are created by setup. "readonly" is the default for new keys.
func DefaultProfiles() map[string]Profile {
	return map[string]Profile{
		"readonly": {
			Description:          "Read files and search the web; no edits, no shell",
			Models:               []string{"*"},
			ClaudePermissionMode: "dontAsk",
			ClaudeAllowedTools:   []string{"Read", "Grep", "Glob", "WebSearch", "WebFetch"},
			CodexSandbox:         "read-only",
			MaxConcurrent:        2,
			RunsPerHour:          60,
			TimeoutSeconds:       600,
		},
		"workspace-write": {
			Description:          "Edit files inside the workspace; shell commands still blocked for Claude",
			Models:               []string{"*"},
			ClaudePermissionMode: "acceptEdits",
			ClaudeAllowedTools:   []string{"Read", "Edit", "Write", "Grep", "Glob", "WebSearch", "WebFetch"},
			CodexSandbox:         "workspace-write",
			MaxConcurrent:        2,
			RunsPerHour:          60,
			TimeoutSeconds:       1200,
		},
		"chat-only": {
			Description:          "Plain models only (OpenRouter, ChatGPT plan); no agent access",
			Models:               []string{"openrouter/*", "chatgpt/*"},
			ClaudePermissionMode: "dontAsk",
			CodexSandbox:         "read-only",
			MaxConcurrent:        4,
			RunsPerHour:          300,
			TimeoutSeconds:       300,
		},
	}
}

// Exists reports whether setup has written a config file.
func Exists() bool {
	_, err := os.Stat(Path("config.toml"))
	return err == nil
}

// Load reads config.toml, filling defaults for missing fields.
func Load() (*Config, error) {
	c := Default()
	b, err := os.ReadFile(Path("config.toml"))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("SubsRelay is not set up yet: run `agid setup`")
		}
		return nil, err
	}
	c.Profiles = nil
	if _, err := toml.Decode(string(b), c); err != nil {
		return nil, fmt.Errorf("config.toml: %w", err)
	}
	// A package manager may have moved an executable. A saved path that no
	// longer exists cannot run, so search again, whether setup detected it,
	// an older version saved it or it was typed in. A bare name such as
	// "codex" is left to the PATH lookup.
	for _, p := range []struct{ bin, detected *string }{{&c.Claude.Binary, &c.Claude.DetectedBinary}, {&c.Codex.Binary, &c.Codex.DetectedBinary}, {&c.Antigravity.Binary, &c.Antigravity.DetectedBinary}} {
		if *p.bin != *p.detected {
			*p.detected = ""
		}
		if filepath.IsAbs(*p.bin) {
			if _, err := os.Stat(*p.bin); errors.Is(err, os.ErrNotExist) {
				*p.bin, *p.detected = "", ""
			}
		}
	}
	if c.Profiles == nil {
		c.Profiles = DefaultProfiles()
	}
	if c.Listen == "" {
		c.Listen = DefaultListen
	}
	if c.OpenRouter.BaseURL == "" {
		c.OpenRouter.BaseURL = "https://openrouter.ai/api/v1"
	}
	for _, src := range c.Local {
		if err := c.CheckSource(src); err != nil {
			return nil, fmt.Errorf("config.toml: %w", err)
		}
	}
	switch c.CLIUpdates {
	case "", "auto", "off":
	default:
		return nil, fmt.Errorf("config.toml: cli_updates must be \"auto\" or \"off\", not %q", c.CLIUpdates)
	}
	return c, nil
}

// Save writes config.toml.
func (c *Config) Save() error {
	if err := os.MkdirAll(Home(), 0o700); err != nil {
		return err
	}
	var sb strings.Builder
	sb.WriteString("# SubsRelay configuration. Edit with care, or re-run `agid setup`.\n")
	if err := toml.NewEncoder(&sb).Encode(c); err != nil {
		return err
	}
	return writeFileAtomic(Path("config.toml"), []byte(sb.String()), 0o600)
}

// EnabledProviders lists the providers that are switched on.
func (c *Config) EnabledProviders() []string {
	var out []string
	if c.Claude.Enabled {
		out = append(out, "claude-code")
	}
	if c.Codex.Enabled {
		out = append(out, "codex")
	}
	if c.Antigravity.Enabled {
		out = append(out, "antigravity")
	}
	if c.OpenRouter.Enabled {
		out = append(out, "openrouter")
	}
	if c.ChatGPT.Enabled {
		out = append(out, "chatgpt")
	}
	for _, src := range c.Local {
		out = append(out, src.Name)
	}
	return out
}

// ServerSecret returns the HMAC secret for API keys, creating it if needed.
func ServerSecret() ([]byte, error) {
	p := Path("secret")
	b, err := os.ReadFile(p)
	if err == nil {
		if len(b) < 32 {
			// Replacing it would silently break every API key.
			return nil, fmt.Errorf("%s is damaged (%d bytes); restore it or delete it to reset every API key", p, len(b))
		}
		return b, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := os.MkdirAll(Home(), 0o700); err != nil {
		return nil, err
	}
	b = make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, writeFileAtomic(p, b, 0o600)
}

// LoadSecrets reads secrets.json; a missing file yields empty secrets.
func LoadSecrets() (*Secrets, error) {
	s := &Secrets{}
	b, err := os.ReadFile(Path("secrets.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	return s, json.Unmarshal(b, s)
}

// Save writes secrets.json with owner-only permissions.
func (s *Secrets) Save() error {
	if err := os.MkdirAll(Home(), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(Path("secrets.json"), b, 0o600)
}

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, mode); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp) // a leftover copy of secrets would outlive the failed write
		return err
	}
	return nil
}
