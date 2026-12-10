// Package server is AgenticID's HTTP API: an OpenAI-compatible surface over
// the user's Claude Code, Codex and OpenRouter, plus the usage dashboard.
package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

const (
	sessionIdle     = 24 * time.Hour
	sessionWait     = 30 * time.Second
	keepaliveEvery  = 15 * time.Second
	maxRequestBytes = 20 << 20
)

// Server holds everything a request needs.
type Server struct {
	Cfg          *config.Config
	Store        *store.Store
	ServerSecret []byte
	Claude       provider.Agent
	Codex        provider.Agent
	OpenRouter   *provider.OpenRouter
	Log          *slog.Logger
	// ProviderStatus is shown on the dashboard; set by the caller at start.
	ProviderStatus func(ctx context.Context) []ProviderInfo

	mu       sync.Mutex
	inFlight map[string]int          // key id -> running requests
	locks    map[string]*sessionLock // session id -> lock

	logins     *loginLimiter // dashboard password attempts
	loginDelay time.Duration // pause after a wrong password
	dataDir    string        // AgenticID's data folder, symlinks resolved
}

type sessionLock struct{ ch chan struct{} }

// ProviderInfo is a provider's state for the dashboard.
type ProviderInfo struct {
	Name     string `json:"name"`
	Enabled  bool   `json:"enabled"`
	Version  string `json:"version,omitempty"`
	SignedIn bool   `json:"signed_in"`
	Detail   string `json:"detail,omitempty"`
}

// New builds a server from config and secrets.
func New(cfg *config.Config, st *store.Store, secret []byte, sec *config.Secrets, log *slog.Logger) *Server {
	s := &Server{Cfg: cfg, Store: st, ServerSecret: secret, Log: log,
		inFlight: map[string]int{}, locks: map[string]*sessionLock{},
		logins: newLoginLimiter(), loginDelay: 700 * time.Millisecond, dataDir: realPath(config.Home())}
	if cfg.Claude.Enabled {
		env := map[string]string{}
		if cfg.Claude.Auth == "api_key" {
			env["ANTHROPIC_API_KEY"] = sec.AnthropicAPIKey
		}
		s.Claude = &provider.Claude{Binary: orDefault(cfg.Claude.Binary, "claude"), ExtraArgs: cfg.Claude.ExtraArgs, ExtraEnv: env}
	}
	if cfg.Codex.Enabled {
		env := map[string]string{}
		if cfg.Codex.Auth == "api_key" {
			env["CODEX_API_KEY"] = sec.CodexAPIKey
		}
		var deny []string
		for _, p := range config.PrivatePaths() {
			deny = append(deny, filepath.Join(s.dataDir, filepath.Base(p)))
		}
		s.Codex = &provider.Codex{Binary: orDefault(cfg.Codex.Binary, "codex"), ExtraArgs: cfg.Codex.ExtraArgs, ExtraEnv: env,
			DenyRead: deny}
	}
	if cfg.OpenRouter.Enabled && sec.OpenRouterKey != "" {
		s.OpenRouter = &provider.OpenRouter{BaseURL: cfg.OpenRouter.BaseURL, Key: sec.OpenRouterKey}
	}
	return s
}

// realPath returns p made absolute, with symlinks resolved when it exists.
func realPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	return p
}

// within reports whether path is dir or lies inside it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func orDefault(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

// Handler returns the HTTP routes.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"status":"ok"}`)
	})
	mux.HandleFunc("GET /v1/models", s.withKey(s.handleModels))
	mux.HandleFunc("POST /v1/chat/completions", s.withKey(s.handleChat))
	mux.HandleFunc("GET /v1/sessions", s.withKey(s.handleListSessions))
	mux.HandleFunc("DELETE /v1/sessions/{id}", s.withKey(s.handleDeleteSession))
	if s.Cfg.Dashboard.Enabled {
		s.mountDashboard(mux)
	}
	return securityHeaders(hostGuard(s.Cfg.Listen, mux))
}

func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		h.ServeHTTP(w, r)
	})
}

// hostGuard blocks DNS rebinding: when the server listens on a loopback
// address, a request must name that address's port with a loopback host name
// in Host. A web page on another domain that re-points its name to 127.0.0.1
// sends its own name, and gets 421. host.docker.internal is allowed so that
// containers on Docker Desktop can reach a server on the host's loopback.
// Other listen addresses (Docker, LAN with TLS) are unchanged.
func hostGuard(listen string, h http.Handler) http.Handler {
	host, port, err := net.SplitHostPort(listen)
	if err != nil || !isLoopbackHost(host) {
		return h
	}
	allowed := map[string]bool{}
	for _, name := range []string{"127.0.0.1", "localhost", "[::1]", "host.docker.internal"} {
		allowed[name+":"+port] = true
		if port == "80" {
			allowed[name] = true
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[strings.ToLower(r.Host)] {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusMisdirectedRequest)
			io.WriteString(w, `{"error":{"message":"Unknown Host header; use http://127.0.0.1:`+port+`","type":"misdirected_request"}}`)
			return
		}
		h.ServeHTTP(w, r)
	})
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// ---- authentication ----

type authed struct {
	Key     *store.APIKey
	Profile config.Profile
}

type keyHandler func(w http.ResponseWriter, r *http.Request, a *authed)

func (s *Server) withKey(h keyHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if raw == "" || raw == r.Header.Get("Authorization") {
			raw = r.Header.Get("X-Api-Key")
		}
		id, secret, err := keys.Parse(raw)
		if err != nil {
			provider.WriteOpenAIError(w, 401, "invalid_api_key", "Missing or malformed API key. Send `Authorization: Bearer agid_sk_...`.")
			return
		}
		k, err := s.Store.GetKey(id)
		if err != nil || !keys.Equal(k.Hash, keys.Hash(s.ServerSecret, secret)) {
			provider.WriteOpenAIError(w, 401, "invalid_api_key", "Unknown API key.")
			return
		}
		if !k.Active(time.Now()) {
			provider.WriteOpenAIError(w, 401, "invalid_api_key", "This API key was revoked or has expired.")
			return
		}
		prof, ok := s.Cfg.Profiles[k.Profile]
		if !ok {
			provider.WriteOpenAIError(w, 403, "permission_denied", fmt.Sprintf("Profile %q no longer exists; edit the key's profile.", k.Profile))
			return
		}
		s.Store.TouchKey(k.ID)
		h(w, r, &authed{Key: k, Profile: prof})
	}
}

// ---- models ----

// Model is a resolved model id.
type Model struct {
	ID       string // as the client names it
	Provider string // claude-code | codex | openrouter
	Sub      string // CLI model or OpenRouter id
}

// AllModels lists every model the configuration exposes.
func (s *Server) AllModels() []Model {
	var out []Model
	if s.Claude != nil {
		out = append(out, Model{"claude-code", "claude-code", ""})
		for _, m := range s.Cfg.Claude.Models {
			out = append(out, Model{"claude-code/" + m, "claude-code", m})
		}
	}
	if s.Codex != nil {
		out = append(out, Model{"codex", "codex", ""})
		for _, m := range s.Cfg.Codex.Models {
			out = append(out, Model{"codex/" + m, "codex", m})
		}
	}
	if s.OpenRouter != nil {
		for _, m := range s.Cfg.OpenRouter.Models {
			out = append(out, Model{"openrouter/" + m, "openrouter", m})
		}
	}
	return out
}

// ResolveModel maps a client model id to a provider.
func (s *Server) ResolveModel(id string) (Model, bool) {
	for _, m := range s.AllModels() {
		if m.ID == id {
			return m, true
		}
	}
	// Claude Code and Codex accept model names not listed in the config.
	if sub, ok := strings.CutPrefix(id, "claude-code/"); ok && s.Claude != nil && sub != "" {
		return Model{id, "claude-code", sub}, true
	}
	if sub, ok := strings.CutPrefix(id, "codex/"); ok && s.Codex != nil && sub != "" {
		return Model{id, "codex", sub}, true
	}
	return Model{}, false
}

// Allowed reports whether a profile may use a model id.
func Allowed(p config.Profile, id string) bool {
	for _, pat := range p.Models {
		if pat == "*" || pat == id {
			return true
		}
		if pre, ok := strings.CutSuffix(pat, "*"); ok && strings.HasPrefix(id, pre) {
			return true
		}
	}
	return false
}

func (s *Server) handleModels(w http.ResponseWriter, r *http.Request, a *authed) {
	type entry struct {
		ID      string `json:"id"`
		Object  string `json:"object"`
		Created int64  `json:"created"`
		OwnedBy string `json:"owned_by"`
	}
	data := []entry{}
	for _, m := range s.AllModels() {
		if Allowed(a.Profile, m.ID) {
			data = append(data, entry{m.ID, "model", 0, m.Provider})
		}
	}
	writeJSON(w, 200, map[string]any{"object": "list", "data": data})
}

// ---- chat completions ----

type callLog struct {
	start time.Time
	ttft  time.Duration
	rec   store.Request
}

func (s *Server) handleChat(w http.ResponseWriter, r *http.Request, a *authed) {
	cl := &callLog{start: time.Now(), rec: store.Request{
		KeyID: a.Key.ID, KeyName: a.Key.Name, Endpoint: "chat.completions"}}
	defer s.finishLog(cl)

	body, err := io.ReadAll(io.LimitReader(r.Body, maxRequestBytes))
	if err != nil {
		s.fail(w, cl, 400, "invalid_request_error", "could not read request body")
		return
	}
	var req ChatRequest
	if err := json.Unmarshal(body, &req); err != nil {
		s.fail(w, cl, 400, "invalid_request_error", "request body is not valid JSON: "+err.Error())
		return
	}
	cl.rec.Model, cl.rec.Streamed = req.Model, req.Stream
	model, ok := s.ResolveModel(req.Model)
	if !ok {
		s.fail(w, cl, 404, "model_not_found", fmt.Sprintf("Unknown model %q. GET /v1/models lists the models this key can use.", req.Model))
		return
	}
	cl.rec.Provider = model.Provider
	if !Allowed(a.Profile, model.ID) {
		s.fail(w, cl, 403, "permission_denied", fmt.Sprintf("This key's profile %q does not allow model %q.", a.Key.Profile, model.ID))
		return
	}
	if len(req.Messages) == 0 {
		s.fail(w, cl, 400, "invalid_request_error", "messages must be a non-empty array")
		return
	}
	release, status, msg := s.acquire(a)
	if status != 0 {
		s.fail(w, cl, status, "rate_limit_exceeded", msg)
		return
	}
	defer release()

	if model.Provider == "openrouter" {
		s.chatOpenRouter(w, r, cl, body, model, req)
		return
	}
	s.chatAgent(w, r, cl, a, model, req)
}

func (s *Server) chatOpenRouter(w http.ResponseWriter, r *http.Request, cl *callLog, body []byte, model Model, req ChatRequest) {
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	delete(m, "metadata") // AgenticID-only fields stay here
	res := s.OpenRouter.Forward(r.Context(), w, m, model.Sub)
	cl.rec.Status, cl.ttft = res.Status, res.TTFT
	cl.rec.ErrorType, cl.rec.ErrorMessage = res.ErrType, res.ErrMsg
	cl.rec.InputTokens, cl.rec.OutputTokens, cl.rec.CachedTokens = res.Usage.InputTokens, res.Usage.OutputTokens, res.Usage.CachedTokens
	cl.rec.CostUSD = res.Usage.CostUSD
	if s.Cfg.LogContent {
		_, convo := splitMessages(req.Messages)
		if len(convo) > 0 {
			cl.rec.Prompt = convo[len(convo)-1].Text()
		}
		cl.rec.Response = res.Response
	}
}

func (s *Server) chatAgent(w http.ResponseWriter, r *http.Request, cl *callLog, a *authed, model Model, req ChatRequest) {
	if len(req.Tools) > 0 && string(req.Tools) != "null" && string(req.Tools) != "[]" {
		s.fail(w, cl, 400, "unsupported_parameter",
			"Client-defined tools are not supported for Claude Code and Codex models, which use their own tools. Use an openrouter/* model for function calling, or remove `tools`.")
		return
	}
	system, convo := splitMessages(req.Messages)
	if len(convo) == 0 || convo[len(convo)-1].Role != "user" {
		s.fail(w, cl, 400, "invalid_request_error", "the last message must be a user message")
		return
	}
	cwd, err := s.resolveCwd(r.Header.Get("X-Agid-Cwd"), a.Profile)
	if err != nil {
		s.fail(w, cl, 400, "invalid_request_error", err.Error())
		return
	}

	sess, status, msg := s.resolveSession(r, req, a, model, convo, cwd)
	if status != 0 {
		s.fail(w, cl, status, "invalid_request_error", msg)
		return
	}
	cl.rec.SessionID = sess.ID
	// A resumed session keeps the folder it started in: check it against the
	// key's profile as it is now, which may have been narrowed since.
	if _, err := s.resolveCwd(sess.Cwd, a.Profile); err != nil {
		s.fail(w, cl, 403, "permission_denied", fmt.Sprintf("This session's folder %s is no longer allowed by the key's profile; start a new session with `x-agid-new-session: true`.", sess.Cwd))
		return
	}
	unlock, ok := s.lockSession(r.Context(), sess.ID)
	if !ok {
		s.fail(w, cl, 409, "session_busy", "This session is already running a turn. Retry later, or start a new session with `x-agid-new-session: true`.")
		return
	}
	defer unlock()

	prompt := foldHistory(convo)
	if sess.NativeID != "" {
		prompt = convo[len(convo)-1].Text()
	}
	preq := provider.Request{
		Model: model.Sub, Prompt: prompt, System: system, ResumeID: sess.NativeID, Cwd: sess.Cwd,
		Timeout: time.Duration(a.Profile.TimeoutSeconds) * time.Second,
		Permissions: provider.Permissions{
			ClaudePermissionMode: a.Profile.ClaudePermissionMode,
			ClaudeAllowedTools:   a.Profile.ClaudeAllowedTools,
			CodexSandbox:         a.Profile.CodexSandbox,
		},
	}
	if req.ResponseFormat != nil && req.ResponseFormat.JSONSchema != nil && len(req.ResponseFormat.JSONSchema.Schema) > 0 {
		preq.JSONSchema = string(req.ResponseFormat.JSONSchema.Schema)
	}
	agent := s.Claude
	if model.Provider == "codex" {
		agent = s.Codex
	}

	w.Header().Set("X-Agid-Session", sess.ID)
	id := "chatcmpl-" + keys.RandomToken(24)
	var sw *sseWriter
	if req.Stream {
		sw = newSSE(w, id, model.ID, r.Header.Get("X-Agid-Events") == "summary")
		defer sw.stop()
	}
	// streamed is the reply text the client received; with Claude it includes
	// text written before tool calls, which the final result leaves out.
	var streamed strings.Builder
	emit := func(e provider.Event) {
		if e.Type == provider.EventDelta {
			if cl.ttft == 0 {
				cl.ttft = time.Since(cl.start)
			}
			streamed.WriteString(e.Text)
		}
		if sw != nil {
			sw.event(e)
		}
	}
	res, err := agent.Run(r.Context(), preq, emit)
	if err != nil {
		var pe *provider.Error
		typ, msg := "provider_error", err.Error()
		if errors.As(err, &pe) {
			typ, msg = pe.Type, pe.Message
		}
		if errors.Is(err, context.Canceled) {
			typ, msg = "client_closed", "the client disconnected"
		}
		code := statusFor(typ)
		cl.rec.Status, cl.rec.ErrorType, cl.rec.ErrorMessage = code, typ, msg
		if sw != nil {
			sw.fail(typ, msg)
		} else {
			provider.WriteOpenAIError(w, code, typ, msg)
		}
		return
	}

	// Update the session so the next turn resumes it.
	cost := res.Usage.CostUSD
	if res.Usage.Cumulative {
		cost = max(0, res.Usage.CostUSD-sess.CostTotal)
		sess.CostTotal = res.Usage.CostUSD
	} else {
		sess.CostTotal += cost
	}
	if res.NativeID != "" {
		sess.NativeID = res.NativeID
	}
	// Hash the reply as the client saw it, so a client that resends the
	// history finds this session again.
	reply := res.Text
	if req.Stream && streamed.Len() > 0 {
		reply = streamed.String()
	}
	full := append(append([]ChatMessage{}, convo...), ChatMessage{Role: "assistant", Content: mustJSON(reply)})
	sess.TranscriptHash = transcriptHash(full)
	sess.Turns++
	sess.LastUsedAt = time.Now()
	if err := s.Store.UpdateSession(sess); err != nil {
		s.Log.Warn("update session", "err", err)
	}

	cl.rec.Status = 200
	cl.rec.InputTokens, cl.rec.OutputTokens, cl.rec.CachedTokens = res.Usage.InputTokens, res.Usage.OutputTokens, res.Usage.CachedTokens
	cl.rec.CostUSD, cl.rec.ToolCalls = cost, res.ToolCalls
	if s.Cfg.LogContent {
		cl.rec.Prompt, cl.rec.Response = convo[len(convo)-1].Text(), res.Text
	}
	usage := newUsage(res.Usage.InputTokens, res.Usage.OutputTokens, res.Usage.CachedTokens)
	if sw != nil {
		sw.finish(usage, sess.ID)
		return
	}
	stop := "stop"
	writeJSON(w, 200, map[string]any{
		"id": id, "object": "chat.completion", "created": time.Now().Unix(), "model": model.ID,
		"choices": []map[string]any{{
			"index": 0, "finish_reason": stop,
			"message": map[string]any{"role": "assistant", "content": res.Text},
		}},
		"usage": usage,
		"agid":  map[string]any{"session_id": sess.ID, "tool_calls": res.ToolCalls},
	})
}

func statusFor(typ string) int {
	switch typ {
	case "auth_error", "not_installed":
		return 503
	case "rate_limit":
		return 429
	case "timeout":
		return 504
	case "client_closed":
		return 499
	default:
		return 502
	}
}

// resolveCwd checks the requested folder against the profile. A folder that
// is AgenticID's data folder or contains it is refused, so a run cannot read
// the secrets kept there; the default workspace inside it is fine.
func (s *Server) resolveCwd(want string, p config.Profile) (string, error) {
	dir, err := s.pickCwd(want, p)
	if err != nil {
		return "", err
	}
	if s.dataDir != "" && within(s.dataDir, realPath(dir)) {
		return "", fmt.Errorf("folder %s contains AgenticID's data folder %s, which holds its secrets; use a folder that does not contain it", dir, s.dataDir)
	}
	return dir, nil
}

func (s *Server) pickCwd(want string, p config.Profile) (string, error) {
	roots := p.Folders
	if len(roots) == 0 {
		roots = []string{s.Cfg.Workspace}
	}
	if want == "" {
		dir := roots[0]
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", fmt.Errorf("cannot create workspace %s: %v", dir, err)
		}
		return dir, nil
	}
	abs := realPath(want)
	for _, root := range roots {
		if within(abs, realPath(root)) {
			if st, err := os.Stat(abs); err != nil || !st.IsDir() {
				return "", fmt.Errorf("x-agid-cwd %q is not a folder", want)
			}
			return abs, nil
		}
	}
	return "", fmt.Errorf("x-agid-cwd %q is outside the folders this key's profile allows", want)
}

// resolveSession picks the explicit, matched or new session for a request.
func (s *Server) resolveSession(r *http.Request, req ChatRequest, a *authed, model Model, convo []ChatMessage, cwd string) (*store.Session, int, string) {
	explicit := r.Header.Get("X-Agid-Session")
	if explicit == "" {
		if v, ok := req.Metadata["session_id"].(string); ok {
			explicit = v
		}
	}
	forceNew := strings.EqualFold(r.Header.Get("X-Agid-New-Session"), "true")
	now := time.Now()
	if explicit != "" && !forceNew {
		sess, err := s.Store.GetSession(explicit)
		if err == nil {
			if sess.KeyID != a.Key.ID {
				return nil, 404, "session not found"
			}
			if sess.Provider != model.Provider {
				return nil, 400, fmt.Sprintf("session %s belongs to %s, not %s", sess.ID, sess.Provider, model.Provider)
			}
			return sess, 0, ""
		}
		if !errors.Is(err, store.ErrNotFound) {
			return nil, 500, err.Error()
		}
		// Unknown id: create a session with that name so clients can pick ids.
		if len(explicit) > 128 {
			return nil, 400, "session id too long"
		}
	} else if !forceNew && len(convo) > 1 {
		prefix := transcriptHash(convo[:len(convo)-1])
		if sess, err := s.Store.FindSessionByTranscript(a.Key.ID, model.Provider, prefix, now.Add(-sessionIdle)); err == nil {
			return sess, 0, ""
		}
	}
	id := explicit
	if id == "" || forceNew {
		id = "ses_" + keys.RandomToken(20)
	}
	sess := &store.Session{ID: id, KeyID: a.Key.ID, Provider: model.Provider, Model: model.ID, Cwd: cwd,
		CreatedAt: now, LastUsedAt: now}
	if err := s.Store.CreateSession(sess); err != nil {
		return nil, 500, "could not create session: " + err.Error()
	}
	return sess, 0, ""
}

func (s *Server) lockSession(ctx context.Context, id string) (func(), bool) {
	s.mu.Lock()
	l, ok := s.locks[id]
	if !ok {
		l = &sessionLock{ch: make(chan struct{}, 1)}
		s.locks[id] = l
	}
	s.mu.Unlock()
	t := time.NewTimer(sessionWait)
	defer t.Stop()
	select {
	case l.ch <- struct{}{}:
		return func() { <-l.ch }, true
	case <-t.C:
		return nil, false
	case <-ctx.Done():
		return nil, false
	}
}

// acquire applies the profile's concurrency and hourly limits.
func (s *Server) acquire(a *authed) (release func(), status int, msg string) {
	if a.Profile.RunsPerHour > 0 {
		n, err := s.Store.CountRecent(a.Key.ID, time.Now().Add(-time.Hour))
		if err == nil && n >= a.Profile.RunsPerHour {
			return nil, 429, fmt.Sprintf("This key reached its limit of %d requests per hour.", a.Profile.RunsPerHour)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.Profile.MaxConcurrent > 0 && s.inFlight[a.Key.ID] >= a.Profile.MaxConcurrent {
		return nil, 429, fmt.Sprintf("This key already has %d requests running, its limit.", a.Profile.MaxConcurrent)
	}
	s.inFlight[a.Key.ID]++
	return func() {
		s.mu.Lock()
		s.inFlight[a.Key.ID]--
		s.mu.Unlock()
	}, 0, ""
}

func (s *Server) fail(w http.ResponseWriter, cl *callLog, status int, typ, msg string) {
	cl.rec.Status, cl.rec.ErrorType, cl.rec.ErrorMessage = status, typ, msg
	provider.WriteOpenAIError(w, status, typ, msg)
}

func (s *Server) finishLog(cl *callLog) {
	cl.rec.TS = cl.start
	cl.rec.LatencyMS = time.Since(cl.start).Milliseconds()
	cl.rec.TTFTMS = cl.ttft.Milliseconds()
	if cl.rec.Provider == "" {
		cl.rec.Provider = "unknown"
	}
	if err := s.Store.LogRequest(&cl.rec); err != nil {
		s.Log.Warn("log request", "err", err)
	}
	s.Log.Info("request", "key", cl.rec.KeyName, "model", cl.rec.Model, "status", cl.rec.Status,
		"ms", cl.rec.LatencyMS, "error", cl.rec.ErrorType)
}

// ---- sessions API ----

func (s *Server) handleListSessions(w http.ResponseWriter, r *http.Request, a *authed) {
	list, err := s.Store.ListSessions(a.Key.ID)
	if err != nil {
		provider.WriteOpenAIError(w, 500, "server_error", err.Error())
		return
	}
	out := []map[string]any{}
	for _, x := range list {
		out = append(out, map[string]any{"id": x.ID, "provider": x.Provider, "model": x.Model, "cwd": x.Cwd,
			"turns": x.Turns, "created_at": x.CreatedAt.Unix(), "last_used_at": x.LastUsedAt.Unix()})
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i]["last_used_at"].(int64) > out[j]["last_used_at"].(int64) })
	writeJSON(w, 200, map[string]any{"object": "list", "data": out})
}

func (s *Server) handleDeleteSession(w http.ResponseWriter, r *http.Request, a *authed) {
	id := r.PathValue("id")
	sess, err := s.Store.GetSession(id)
	if err != nil || sess.KeyID != a.Key.ID {
		provider.WriteOpenAIError(w, 404, "not_found", "session not found")
		return
	}
	_ = s.Store.DeleteSession(id)
	writeJSON(w, 200, map[string]any{"id": id, "deleted": true})
}

// ---- helpers ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// StartMaintenance prunes old rows hourly until ctx ends.
func (s *Server) StartMaintenance(ctx context.Context) {
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if err := s.Store.Prune(s.Cfg.RetentionDays, sessionIdle*7); err != nil {
				s.Log.Warn("prune", "err", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}
