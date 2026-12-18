package provider

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/lab47x/agenticid/internal/proc"
)

// These are the only errors that may leave the probe. RPC errors and account
// payloads may contain private information and must not reach logs or clients.
var (
	ErrCodexSignIn      = errors.New("Codex needs a new sign-in. Run `agid login codex` on the server, then refresh the model list.")
	ErrCodexUnavailable = errors.New("Could not verify the Codex sign-in. Check the CLI and connection, then retry.")
	ErrCodexCatalog     = errors.New("Could not confirm the Codex account model list. Retry, update Codex or configure models under [codex] on the server.")
	ErrCodexKey         = errors.New("The Codex API key is missing. Run `agid setup` on the server.")
)

type codexRPC func(context.Context, string, any) (json.RawMessage, error)

func codexFailure(err error, fallback error) error {
	msg := strings.ToLower(err.Error())
	for _, reason := range []string{
		"sign in again", "not logged in", "not signed in", "login required", "authentication required",
		"refresh_token_reused", "refresh_token_expired", "refresh_token_invalidated", "invalid_grant",
		"token has expired", "token expired", "token was revoked", "token has already been used", "401 unauthorized",
	} {
		if strings.Contains(msg, reason) {
			return ErrCodexSignIn
		}
	}
	return fallback
}

// login status can report a saved login even after the refresh token stops
// working. Ask the CLI itself, without forcing a token rotation on each GET.
func codexAccount(ctx context.Context, call codexRPC) (string, error) {
	raw, err := call(ctx, "account/read", map[string]bool{"refreshToken": false})
	if err != nil {
		return "", codexFailure(err, ErrCodexUnavailable)
	}
	var reply struct {
		Account json.RawMessage
	}
	if json.Unmarshal(raw, &reply) != nil || len(reply.Account) == 0 {
		return "", ErrCodexUnavailable
	}
	if string(reply.Account) == "null" {
		return "", ErrCodexSignIn
	}
	var account struct{ Type string }
	if json.Unmarshal(reply.Account, &account) != nil {
		return "", ErrCodexUnavailable
	}
	switch account.Type {
	case "chatgpt", "chatgptAuthTokens", "apiKey":
		return account.Type, nil
	default:
		return "", ErrCodexUnavailable
	}
}

func (c *Codex) picker(ctx context.Context, configured []string) ([]string, error) {
	// API keys have no ChatGPT subscription catalog. Keep owner-configured
	// names (or the default shortcut) without guessing from the CLI bundle.
	if key, ok := c.ExtraEnv["CODEX_API_KEY"]; ok {
		if strings.TrimSpace(key) == "" {
			return nil, ErrCodexKey
		}
		return configured, nil
	}
	bin, _ := c.program()
	env, err := c.env()
	if bin == "" || err != nil {
		return nil, ErrCodexUnavailable
	}
	_, ids, err := c.probe(ctx, bin, env, len(configured) == 0)
	if err != nil {
		return nil, err
	}
	if len(configured) > 0 {
		return configured, nil
	}
	return ids, nil
}

// How long a probe's answer is reused. Pickers ask /v1/models often, and
// each probe starts an app-server and two more Codex commands. A new
// sign-in, a sign-out or a changed CLI starts a fresh probe at once.
const (
	codexProbeTTL       = time.Minute
	codexProbeFailedTTL = 10 * time.Second
)

// codexProbe is one probe's answer, for the CLI and sign-in in key.
type codexProbe struct {
	key      string
	until    time.Time
	discover bool // the model list was asked for too
	account  string
	ids      []string
	err      error
}

// answer returns the saved answer if it is still current for key and
// covers what the caller asks.
func (p *codexProbe) answer(key string, discover bool, now time.Time) (string, []string, error, bool) {
	if p == nil || p.key != key || !now.Before(p.until) || (discover && !p.discover) {
		return "", nil, nil, false
	}
	if discover {
		return p.account, slices.Clone(p.ids), p.err, true
	}
	if p.err == ErrCodexCatalog {
		// The account was confirmed; only the model list was not.
		return p.account, nil, nil, true
	}
	return p.account, nil, p.err, true
}

// probeKey changes when the CLI or the saved sign-in changes. It only looks
// at file sizes and times: SubsRelay never reads auth.json. Codex rewrites
// that file on sign-in, sign-out and token refresh.
func (c *Codex) probeKey(bin string) string {
	stamp := func(path string) string {
		if st, err := os.Stat(path); err == nil {
			return strconv.FormatInt(st.ModTime().UnixNano(), 10) + ":" + strconv.FormatInt(st.Size(), 10)
		}
		return "-"
	}
	auth := "-"
	if c.SettingsDir != "" {
		auth = stamp(filepath.Join(c.SettingsDir, "auth.json"))
	}
	return bin + "\x00" + stamp(bin) + "\x00" + auth
}

func (c *Codex) savedProbe(bin string, discover bool) (string, []string, error, bool) {
	c.probeMu.Lock()
	defer c.probeMu.Unlock()
	return c.lastProbe.answer(c.probeKey(bin), discover, time.Now())
}

// probe asks the CLI for the account and, with discover, its model list,
// reusing a recent answer for the same CLI and sign-in. Callers that arrive
// while a probe runs wait for it and share its answer.
func (c *Codex) probe(parent context.Context, bin string, env []string, discover bool) (string, []string, error) {
	if account, ids, err, ok := c.savedProbe(bin, discover); ok {
		return account, ids, err
	}
	ctx, cancel := context.WithTimeout(parent, 12*time.Second)
	defer cancel()
	c.probeOnce.Do(func() { c.probeSlot = make(chan struct{}, 1) })
	select {
	case c.probeSlot <- struct{}{}:
		defer func() { <-c.probeSlot }()
	case <-ctx.Done():
		return "", nil, ErrCodexUnavailable
	}
	if account, ids, err, ok := c.savedProbe(bin, discover); ok {
		return account, ids, err
	}
	account, ids, err := c.probeCLI(ctx, bin, env, discover)
	// Keep no answer for a caller that left, and none that says to sign in:
	// setup checks again right after a sign-in, which may leave no file.
	if parent.Err() != nil || err == ErrCodexSignIn {
		return account, ids, err
	}
	ttl := codexProbeTTL
	if err != nil {
		ttl = codexProbeFailedTTL
	}
	c.probeMu.Lock()
	// The key is taken after the probe: listing models can refresh tokens.
	c.lastProbe = &codexProbe{key: c.probeKey(bin), until: time.Now().Add(ttl), discover: discover,
		account: account, ids: slices.Clone(ids), err: err}
	c.probeMu.Unlock()
	return account, ids, err
}

// probeCLI reads account and model data from a single CLI process in the
// same settings folder used for execution. It never starts a turn or grants
// a server request.
func (c *Codex) probeCLI(ctx context.Context, bin string, env []string, discover bool) (string, []string, error) {
	cmd := proc.Prepare(exec.CommandContext(ctx, bin, "app-server"))
	cmd.Env, cmd.Dir = env, c.SettingsDir
	in, err := cmd.StdinPipe()
	if err != nil {
		return "", nil, ErrCodexUnavailable
	}
	defer in.Close()
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", nil, ErrCodexUnavailable
	}
	// Codex starts helpers in its settings folder (`git ls-remote`): end
	// them with it, or they outlive the probe and, on Windows, keep the
	// folder from being deleted.
	tree, err := proc.Start(cmd)
	if err != nil {
		return "", nil, ErrCodexUnavailable
	}
	defer func() { tree.End(); _ = cmd.Wait() }()
	rpc := newAppServer(in, out, func(string, json.RawMessage) {}, func(string, json.RawMessage) (any, error) {
		return nil, errors.New("model discovery cannot approve requests")
	})
	if _, err := rpc.call(ctx, "initialize", map[string]any{"clientInfo": map[string]string{"name": "agid", "version": "1"}}); err != nil {
		return "", nil, codexFailure(err, ErrCodexUnavailable)
	}
	rpc.notify("initialized", nil)
	account, err := codexAccount(ctx, rpc.call)
	if err != nil || !discover || account == "apiKey" {
		return account, nil, err
	}
	ids, err := codexCatalog(ctx, rpc.call)
	if err != nil {
		return account, nil, err
	}
	if !corroboratedCatalog(c.SettingsDir, cliVersion(ctx, bin, env), ids, time.Now()) {
		return account, nil, ErrCodexCatalog
	}
	// A recent file can still belong to a different account. If the CLI's
	// bundled picker would give the same answer, provenance is ambiguous.
	bundle := proc.Prepare(exec.CommandContext(ctx, bin, "debug", "models", "--bundled"))
	bundle.Env, bundle.Dir = env, c.SettingsDir
	var raw bytes.Buffer
	bundle.Stdout = &raw
	if err := proc.Run(bundle); err != nil || !distinctFromBundle(raw.Bytes(), ids) {
		return account, nil, ErrCodexCatalog
	}
	return account, ids, nil
}

type codexModels []struct{ Slug, Visibility string }

func (models codexModels) visible() map[string]bool {
	visible := make(map[string]bool)
	for _, m := range models {
		if m.Visibility == "list" && m.Slug != "" {
			visible[m.Slug] = true
		}
	}
	return visible
}

func distinctFromBundle(raw []byte, ids []string) bool {
	var bundle struct{ Models codexModels }
	raw = bytes.TrimSpace(raw)
	if bytes.HasPrefix(raw, []byte("[")) {
		if json.Unmarshal(raw, &bundle.Models) != nil {
			return false
		}
	} else if json.Unmarshal(raw, &bundle) != nil {
		return false
	}
	visible := bundle.Models.visible()
	if len(visible) == 0 {
		return false
	}
	for _, id := range ids {
		if !visible[id] {
			return true
		}
		delete(visible, id)
	}
	return len(visible) != 0
}

// model/list can silently use the built-in list even with a valid session.
// Codex validates its own opaque identity and writes provider responses to
// models_cache.json before fallback. Require the CLI's picker to agree with
// that recent, versioned snapshot. Never take additional IDs from disk and
// never read auth.json. Unknown formats fail closed for automatic discovery.
func corroboratedCatalog(dir, version string, ids []string, now time.Time) bool {
	if dir == "" || version == "" || len(ids) == 0 {
		return false
	}
	file, err := os.Open(filepath.Join(dir, "models_cache.json"))
	if err != nil {
		return false
	}
	defer file.Close()
	var cache struct {
		Fetched  time.Time `json:"fetched_at"`
		Version  string    `json:"client_version"`
		Identity string
		Models   codexModels
	}
	if json.NewDecoder(io.LimitReader(file, 16<<20)).Decode(&cache) != nil {
		return false
	}
	v, _, _ := strings.Cut(version, "-")
	if cache.Version != v || strings.TrimSpace(cache.Identity) == "" || cache.Fetched.After(now) || now.Sub(cache.Fetched) >= 5*time.Minute {
		return false
	}
	visible := cache.Models.visible()
	for _, id := range ids {
		if !visible[id] {
			return false
		}
		delete(visible, id)
	}
	return len(visible) == 0
}
