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
	"math"
	"net"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/lab47x/agenticid/internal/account"
	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/limits"
	"github.com/lab47x/agenticid/internal/policy"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

const (
	keepaliveEvery  = 15 * time.Second
	maxRequestBytes = 20 << 20
)

// Server holds everything a request needs.
type Server struct {
	Cfg       *config.Config
	Store     *store.Store
	Keys      *keys.Keyring
	Policy    *policy.Policy
	Providers *provider.Registry
	Log       *slog.Logger
	// Account refuses Runs while the Machine is not linked; nil requires no Account.
	Account *account.Account
	// Startup turns starting SubsRelay at login on and off; nil when this
	// system has no such setting, as in Docker.
	Startup Startup
	// Release is the running version and the update notice.
	Release Release
	// Uninstall removes SubsRelay from the dashboard; nil where it can't,
	// as in Docker.
	Uninstall *Uninstall

	sessions *sessions
	limits   *limits.Limiter
	toolRuns *pausedRuns // Runs waiting for a client's tool results

	logins     *loginLimiter // dashboard password attempts
	loginDelay time.Duration // pause after a wrong password
	linking    linking       // the dashboard's link to the Account, while it waits for approval
	settings   settingsLock  // the settings the dashboard changes while the server runs

	// instance tells this process apart from the SubsRelay it replaces in a
	// restart: /healthz reports it, so a restart can wait for the new one.
	instance string
	// updating is set while the dashboard's Update now runs, and for good
	// once it has restarted SubsRelay.
	updating atomic.Bool
	// uninstalling is set once the dashboard's Uninstall has begun.
	uninstalling atomic.Bool
}

// Options are what a server is built from.
type Options struct {
	Config    *config.Config
	Store     *store.Store
	Secret    []byte             // the server secret that hashes API keys
	Policy    *policy.Policy     // what agent runs may touch
	Providers *provider.Registry // the providers and their model ids
	Log       *slog.Logger
	Account   *account.Account // the Machine's link to its Account; nil for none
	Startup   Startup          // starting at login; nil where it can't be set
	Release   Release          // the running version and how to update it
	Uninstall *Uninstall       // removing SubsRelay from the dashboard; nil where it can't
}

// Startup turns starting SubsRelay in the background at login on and off.
// Neither starts nor stops the SubsRelay that is running.
type Startup interface {
	StartsAtLogin() (bool, error)
	SetStartAtLogin(on bool) error
}

// New builds a server.
func New(o Options) *Server {
	return &Server{Cfg: o.Config, Store: o.Store, Keys: keys.NewKeyring(o.Store, o.Secret, o.Config), Policy: o.Policy, Providers: o.Providers, Log: o.Log,
		Account: o.Account, Startup: o.Startup, Release: o.Release, Uninstall: o.Uninstall,
		sessions: newSessions(o.Store, o.Policy), limits: limits.New(o.Store.RunStarts), toolRuns: newPausedRuns(),
		logins: newLoginLimiter(), loginDelay: 700 * time.Millisecond, instance: keys.RandomToken(12)}
}

// Handler returns the HTTP routes for requests that reach the Machine
// directly: the API, the health check and the dashboard.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"status":"ok","instance":"`+s.instance+`"}`)
	})
	s.mountAPI(mux, keys.Direct)
	if s.Cfg.Dashboard.Enabled {
		s.mountDashboard(mux)
	}
	return securityHeaders(hostGuard(s.Cfg.Listen, mux))
}

// CloudHandler returns the routes for requests that come through Cloud:
// the API only, never the dashboard, and only for Global keys.
func (s *Server) CloudHandler() http.Handler {
	mux := http.NewServeMux()
	s.mountAPI(mux, keys.ViaCloud)
	return securityHeaders(mux)
}

func (s *Server) mountAPI(mux *http.ServeMux, via keys.Entrance) {
	mux.HandleFunc("GET /v1/models", s.withKey(via, s.handleModels))
	mux.HandleFunc("POST /v1/chat/completions", s.withKey(via, s.handleChat))
	mux.HandleFunc("GET /v1/sessions", s.withKey(via, s.handleListSessions))
	mux.HandleFunc("DELETE /v1/sessions/{id}", s.withKey(via, s.handleDeleteSession))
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

func (s *Server) withKey(via keys.Entrance, h keyHandler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimSpace(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if raw == "" || raw == r.Header.Get("Authorization") {
			raw = r.Header.Get("X-Api-Key")
		}
		k, prof, err := s.Keys.Authenticate(raw, via)
		switch {
		case errors.Is(err, keys.ErrMalformed):
			writeError(w, 401, "invalid_api_key", "Missing or malformed API key. Send `Authorization: Bearer agid_sk_...`.")
			return
		case errors.Is(err, keys.ErrUnknown):
			writeError(w, 401, "invalid_api_key", "Unknown API key.")
			return
		case errors.Is(err, keys.ErrInactive):
			writeError(w, 401, "invalid_api_key", "This API key was revoked or has expired.")
			return
		case errors.Is(err, keys.ErrDisabled):
			writeError(w, 401, "invalid_api_key", "This API key is disabled. Its owner can enable it again.")
			return
		case errors.Is(err, keys.ErrLocalOnly):
			writeError(w, 403, "permission_denied", "This API key works only on the machine itself, not through Cloud. Its owner can make it a global key.")
			return
		case errors.Is(err, keys.ErrNoProfile):
			writeError(w, 403, "permission_denied", fmt.Sprintf("Profile %q no longer exists; edit the key's profile.", k.Profile))
			return
		case err != nil:
			writeError(w, 500, "server_error", err.Error())
			return
		}
		h(w, r, &authed{Key: k, Profile: prof})
	}
}

// ---- models ----

// pickerModels prefers named models over the CLI's default shortcut. Filter
// first so a key restricted to the shortcut can still discover it. The owner
// dashboard passes nil to see all providers. Resolve still accepts shortcuts.
func pickerModels(models []provider.Model, profile *config.Profile) []provider.Model {
	allowed := models[:0]
	named := make(map[string]bool)
	for _, m := range models {
		if profile != nil && !policy.AllowsModel(*profile, m.ID) {
			continue
		}
		allowed = append(allowed, m)
		if m.Sub != "" {
			named[m.Provider] = true
		}
	}
	return slices.DeleteFunc(allowed, func(m provider.Model) bool {
		return m.Sub == "" && named[m.Provider]
	})
}

// A model-list failure must not reveal configured providers to a key that
// cannot select them. Allow both exact names and the usual prefix patterns.
func mayUseCodex(profile config.Profile) bool {
	if policy.AllowsModel(profile, provider.NameCodex) {
		return true
	}
	for _, id := range profile.Models {
		if strings.HasPrefix(id, provider.NameCodex+"/") {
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
	models, err := s.Providers.Catalog(r.Context())
	models = pickerModels(models, &a.Profile)
	if err != nil && mayUseCodex(a.Profile) {
		// This is an upstream issue, not a bad SubsRelay key. Keep healthy
		// providers selectable and surface the recovery step to the caller.
		if len(models) == 0 {
			writeError(w, http.StatusServiceUnavailable, "provider_unavailable", err.Error())
			return
		}
		w.Header().Set("X-SubsRelay-Codex-Warning", err.Error())
	}
	data := []entry{}
	// Global keys can use each of the listed models with client tools.
	for _, m := range models {
		data = append(data, entry{m.ID, "model", 0, m.Provider})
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
	model, ok := s.Providers.Resolve(req.Model)
	if !ok {
		s.fail(w, cl, 404, "model_not_found", fmt.Sprintf("Unknown model %q. GET /v1/models lists the models this key can use.", req.Model))
		return
	}
	cl.rec.Provider = model.Provider
	if !policy.AllowsModel(a.Profile, model.ID) {
		s.fail(w, cl, 403, "permission_denied", fmt.Sprintf("This key's profile %q does not allow model %q.", a.Key.Profile, model.ID))
		return
	}
	if why := globalRefusal(a, model, usesClientTools(req)); why != "" {
		s.fail(w, cl, 403, "permission_denied", why)
		return
	}
	if len(req.Messages) == 0 {
		s.fail(w, cl, 400, "invalid_request_error", "messages must be a non-empty array")
		return
	}
	if model.Provider == provider.NameOpenRouter {
		s.chatForward(w, r, cl, a, body, model, req, s.Providers.OpenRouter())
		return
	}
	if src := s.Providers.Local(model.Provider); src != nil {
		s.chatForward(w, r, cl, a, body, model, req, src)
		return
	}
	if model.Provider == provider.NameChatGPT && s.Providers.ChatGPT() != nil {
		s.chatForward(w, r, cl, a, body, model, req, s.Providers.ChatGPT())
		return
	}
	s.chatAgent(w, r, cl, a, model, req)
}

// globalRefusal says why the key may not run this model, or "" when it may.
// A global key can be used from anywhere, so until Runs get sandboxes it
// reaches only Runs that stay off the disk outside the Run folder: chat-only
// models, Claude Code without a command tool, and client-tool Runs, which
// offer the model only the caller's tools (Claude Code with --tools "",
// Codex with its shell and other built-ins turned off). Codex Agent mode
// runs commands, which can read any file the Owner can, so it is refused.
// The rule is about the key, so it holds on every entrance, not only Cloud.
func globalRefusal(a *authed, model provider.Model, clientTools bool) string {
	if keys.Scope(a.Key.Scope) != keys.Global || clientTools {
		return ""
	}
	switch model.Provider {
	case provider.NameCodex:
		return fmt.Sprintf("Global keys cannot use Codex (%q) without client tools: its commands can read files outside the run folder. Send `tools`, or use a local key.", model.ID)
	case provider.NameClaude:
		if t, ok := policy.CommandTool(a.Profile); ok {
			return fmt.Sprintf("Global keys cannot use Claude Code under profile %q, which lets it run %s: commands can read files outside the run folder. Send `tools`, use a local key, or use a profile without command tools.", a.Key.Profile, t)
		}
	}
	return ""
}

// startRun checks the Machine's link to its Account and then the key's
// limits, once the request has passed every other check. When either refuses
// it, it writes the error and returns false.
func (s *Server) startRun(w http.ResponseWriter, cl *callLog, a *authed) (release func(), ok bool) {
	if s.Account != nil {
		if err := s.Account.Allow(); err != nil {
			var r *account.Refusal
			if errors.As(err, &r) {
				s.fail(w, cl, r.Status, r.Type, r.Message)
			} else {
				s.fail(w, cl, 500, "server_error", err.Error())
			}
			return nil, false
		}
	}
	release, err := s.limits.Start(a.Key.ID, limits.Limits{MaxConcurrent: a.Profile.MaxConcurrent, RunsPerHour: a.Profile.RunsPerHour})
	if err != nil {
		var ex *limits.Exceeded
		if errors.As(err, &ex) && ex.RetryAfter > 0 {
			w.Header().Set("Retry-After", strconv.Itoa(int(math.Ceil(ex.RetryAfter.Seconds()))))
		}
		s.fail(w, cl, 429, "rate_limit_exceeded", err.Error())
		return nil, false
	}
	cl.rec.Started = true
	return release, true
}

// forwarder is a provider that AgenticID passes the client's request
// through to: OpenRouter, a Local model source, or the ChatGPT plan (which
// translates it).
type forwarder interface {
	Forward(ctx context.Context, w http.ResponseWriter, body map[string]any, model string) provider.ForwardResult
}

// chatForward passes the raw request through, so the provider sees fields
// AgenticID does not read, such as tools.
func (s *Server) chatForward(w http.ResponseWriter, r *http.Request, cl *callLog, a *authed, body []byte, model provider.Model, req ChatRequest, fw forwarder) {
	release, ok := s.startRun(w, cl, a)
	if !ok {
		return
	}
	defer release()
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	delete(m, "metadata") // AgenticID-only fields stay here
	res := fw.Forward(r.Context(), w, m, model.Sub)
	if res.ErrType != "" {
		s.fail(w, cl, res.Status, res.ErrType, res.ErrMsg)
		return
	}
	cl.rec.Status, cl.ttft = res.Status, res.TTFT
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

func (s *Server) chatAgent(w http.ResponseWriter, r *http.Request, cl *callLog, a *authed, model provider.Model, req ChatRequest) {
	if usesClientTools(req) {
		s.chatTools(w, r, cl, a, model, req)
		return
	}
	system, convo := splitMessages(req.Messages)
	if len(convo) == 0 || convo[len(convo)-1].Role != "user" {
		s.fail(w, cl, 400, "invalid_request_error", "the last message must be a user message")
		return
	}
	t, err := s.sessions.begin(r.Context(), turnAsk{
		KeyID: a.Key.ID, Profile: a.Profile, Provider: model.Provider, Model: model.ID, Convo: convo,
		SessionID: requestedSession(r, req), ForceNew: strings.EqualFold(r.Header.Get("X-Agid-New-Session"), "true"),
		Folder: r.Header.Get("X-Agid-Cwd"),
	})
	if err != nil {
		s.reject(w, cl, err)
		return
	}
	defer t.end()
	cl.rec.SessionID = t.ID()
	release, ok := s.startRun(w, cl, a)
	if !ok {
		return
	}
	defer release()

	preq := provider.Request{Model: model.Sub, Prompt: t.Prompt, System: system, ResumeID: t.ResumeID, Grant: t.Grant}
	if req.ResponseFormat != nil && req.ResponseFormat.JSONSchema != nil && len(req.ResponseFormat.JSONSchema.Schema) > 0 {
		preq.JSONSchema = string(req.ResponseFormat.JSONSchema.Schema)
	}
	agent := s.Providers.Agent(model.Provider)

	w.Header().Set("X-Agid-Session", t.ID())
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
			writeError(w, code, typ, msg)
		}
		return
	}

	// Record the reply as the client saw it, so a client that resends the
	// history finds this session again.
	reply := res.Text
	if req.Stream && streamed.Len() > 0 {
		reply = streamed.String()
	}
	cost, err := t.commit(res, reply)
	if err != nil {
		s.Log.Warn("record session turn", "session", t.ID(), "err", err)
	}

	cl.rec.Status = 200
	cl.rec.InputTokens, cl.rec.OutputTokens, cl.rec.CachedTokens = res.Usage.InputTokens, res.Usage.OutputTokens, res.Usage.CachedTokens
	cl.rec.CostUSD, cl.rec.ToolCalls = cost, res.ToolCalls
	if s.Cfg.LogContent {
		cl.rec.Prompt, cl.rec.Response = convo[len(convo)-1].Text(), res.Text
	}
	usage := newUsage(res.Usage.InputTokens, res.Usage.OutputTokens, res.Usage.CachedTokens)
	if sw != nil {
		sw.finish(usage, t.ID())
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
		"agid":  map[string]any{"session_id": t.ID(), "tool_calls": res.ToolCalls},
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

// reject reports a turn that could not begin. A resumed session whose folder
// the profile no longer allows is a permission error; the run policy's other
// refusals are bad requests.
func (s *Server) reject(w http.ResponseWriter, cl *callLog, err error) {
	var ae *apiError
	var d *policy.Denied
	switch {
	case errors.As(err, &ae):
		s.fail(w, cl, ae.Status, ae.Type, ae.Message)
	case errors.As(err, &d) && d.Kind == policy.Revoked:
		s.fail(w, cl, 403, "permission_denied", d.Message)
	case errors.As(err, &d):
		s.fail(w, cl, 400, "invalid_request_error", d.Message)
	default:
		s.fail(w, cl, 500, "server_error", err.Error())
	}
}

// requestedSession is the session the client named, in the x-agid-session
// header or in metadata.session_id.
func requestedSession(r *http.Request, req ChatRequest) string {
	if id := r.Header.Get("X-Agid-Session"); id != "" {
		return id
	}
	id, _ := req.Metadata["session_id"].(string)
	return id
}

func (s *Server) fail(w http.ResponseWriter, cl *callLog, status int, typ, msg string) {
	cl.rec.Status, cl.rec.ErrorType, cl.rec.ErrorMessage = status, typ, msg
	writeError(w, status, typ, msg)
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
		writeError(w, 500, "server_error", err.Error())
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
		writeError(w, 404, "not_found", "session not found")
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

// writeError writes an OpenAI-style error body.
func writeError(w http.ResponseWriter, status int, typ, msg string) {
	writeJSON(w, status, map[string]any{"error": map[string]any{"message": msg, "type": typ, "code": typ}})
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
