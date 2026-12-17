package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/lab47x/agenticid/brand"
	"github.com/lab47x/agenticid/internal/dashboard"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

const (
	adminCookie = "agid_admin"
	// adminTTL is how long a dashboard sign-in lasts when other computers
	// can reach the dashboard; localTTL when only this computer can, renewed
	// as the dashboard is used, so it stays signed in like other apps.
	adminTTL = 12 * time.Hour
	localTTL = 30 * 24 * time.Hour
)

// sessionTTL is how long a dashboard sign-in made or used with r lasts. The
// long one needs a loopback listen address and a request that came straight
// from this computer: a proxy or tunnel here can make the dashboard reachable
// from other devices, and says so in a forwarding header. A header can only
// make a sign-in shorter.
func (s *Server) sessionTTL(r *http.Request) time.Duration {
	if host, _, err := net.SplitHostPort(s.Cfg.Listen); err != nil || !isLoopbackHost(host) || !direct(r) {
		return adminTTL
	}
	return localTTL
}

// direct reports whether r came straight to SubsRelay: a proxy or tunnel in
// front of it, which can make a loopback dashboard reachable from other
// devices, names the client in a forwarding header.
func direct(r *http.Request) bool {
	for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip"} {
		if r.Header.Get(h) != "" {
			return false
		}
	}
	return true
}

func (s *Server) setAdminCookie(w http.ResponseWriter, r *http.Request, tok string) {
	ttl := s.sessionTTL(r)
	http.SetCookie(w, &http.Cookie{Name: adminCookie, Value: tok, Path: "/dashboard", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil, MaxAge: int(ttl.Seconds())})
}

func (s *Server) mountDashboard(mux *http.ServeMux) {
	static, _ := fs.Sub(dashboard.Files, "static")
	fileServer := http.StripPrefix("/dashboard/", http.FileServer(http.FS(static)))
	mux.HandleFunc("GET /dashboard", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/dashboard/", http.StatusFound)
	})
	// People paste the address SubsRelay prints, or its root, into a browser:
	// send them to the dashboard. Programs get a JSON 404 that says where to go.
	toDashboard := func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.Header.Get("Accept"), "text/html") {
			http.Redirect(w, r, "/dashboard/", http.StatusFound)
			return
		}
		writeError(w, 404, "not_found", "This is SubsRelay's address for programs: they call /v1/models and /v1/chat/completions here. The dashboard is at /dashboard/.")
	}
	mux.HandleFunc("GET /{$}", toDashboard)
	mux.HandleFunc("GET /v1", toDashboard)
	mux.HandleFunc("GET /v1/{$}", toDashboard)
	mux.HandleFunc("GET /dashboard/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-store")
		fileServer.ServeHTTP(w, r)
	})
	// The shared SubsRelay tokens, fonts and mark, embedded from brand/. Files only: a folder
	// path is a 404 rather than a listing.
	brandServer := http.StripPrefix("/dashboard/brand/", http.FileServer(http.FS(brand.Files)))
	mux.HandleFunc("GET /dashboard/brand/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-cache")
		brandServer.ServeHTTP(w, r)
	})
	mux.HandleFunc("GET /dashboard/login", s.handleTokenLogin)
	mux.HandleFunc("POST /dashboard/api/login", s.handlePasswordLogin)
	mux.HandleFunc("POST /dashboard/api/logout", s.admin(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(adminCookie); err == nil {
			s.Store.DeleteAdminSession(c.Value)
		}
		http.SetCookie(w, &http.Cookie{Name: adminCookie, Value: "", Path: "/dashboard", MaxAge: -1})
		writeJSON(w, 200, map[string]any{"ok": true})
	}))
	mux.HandleFunc("GET /dashboard/api/overview", s.admin(s.apiOverview))
	mux.HandleFunc("GET /dashboard/api/usage", s.admin(s.apiUsage))
	mux.HandleFunc("GET /dashboard/api/logs", s.admin(s.apiLogs))
	mux.HandleFunc("GET /dashboard/api/keys", s.admin(s.apiKeys))
	mux.HandleFunc("POST /dashboard/api/keys", s.admin(s.apiCreateKey))
	mux.HandleFunc("POST /dashboard/api/keys/{id}/revoke", s.admin(s.apiRevokeKey))
	mux.HandleFunc("POST /dashboard/api/keys/{id}/rotate", s.admin(s.apiRotateKey))
	mux.HandleFunc("POST /dashboard/api/keys/{id}/disable", s.admin(s.apiDisableKey))
	mux.HandleFunc("POST /dashboard/api/keys/{id}/enable", s.admin(s.apiEnableKey))
	mux.HandleFunc("POST /dashboard/api/keys/{id}/scope", s.admin(s.apiKeyScope))
	mux.HandleFunc("GET /dashboard/api/providers", s.admin(s.apiProviders))
	mux.HandleFunc("POST /dashboard/api/providers/{name}/test", s.admin(s.apiTestAgent))
	mux.HandleFunc("GET /dashboard/api/start", s.admin(s.apiStart))
	mux.HandleFunc("GET /dashboard/api/link", s.admin(s.apiLinkState))
	mux.HandleFunc("POST /dashboard/api/link", s.admin(s.apiLink))
	mux.HandleFunc("GET /dashboard/api/version", s.admin(s.apiVersion))
	mux.HandleFunc("POST /dashboard/api/update", s.admin(s.apiUpdate))
	mux.HandleFunc("GET /dashboard/api/settings", s.admin(s.apiSettings))
	mux.HandleFunc("POST /dashboard/api/settings/workspace", s.admin(s.apiSetWorkspace))
	mux.HandleFunc("POST /dashboard/api/settings/password", s.admin(s.apiSetPassword))
	mux.HandleFunc("POST /dashboard/api/settings/start-at-login", s.admin(s.apiSetStartAtLogin))
	mux.HandleFunc("GET /dashboard/api/uninstall", s.admin(s.apiUninstallPlan))
	mux.HandleFunc("POST /dashboard/api/uninstall", s.admin(s.apiUninstall))
}

// admin requires a dashboard session, and a custom header on writes so a
// third-party page cannot submit forms on the user's behalf.
func (s *Server) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(adminCookie)
		if err != nil || !s.Store.ValidAdminSession(c.Value) {
			writeJSON(w, 401, map[string]any{"error": "login required", "password_set": s.passwordHash() != ""})
			return
		}
		if ttl := s.sessionTTL(r); ttl > adminTTL && s.Store.RenewAdminSession(c.Value, ttl) {
			s.setAdminCookie(w, r, c.Value)
		}
		if r.Method != http.MethodGet && r.Header.Get("X-Agid-Dashboard") != "1" {
			writeJSON(w, 403, map[string]any{"error": "missing X-Agid-Dashboard header"})
			return
		}
		h(w, r)
	}
}

func (s *Server) startAdminSession(w http.ResponseWriter, r *http.Request) error {
	tok := keys.RandomToken(40)
	if err := s.Store.AddAdminSession(tok, s.sessionTTL(r)); err != nil {
		return err
	}
	s.setAdminCookie(w, r, tok)
	return nil
}

func (s *Server) handleTokenLogin(w http.ResponseWriter, r *http.Request) {
	ok, err := s.Store.UseLoginToken(r.URL.Query().Get("token"))
	if err != nil || !ok {
		http.Error(w, "This login link is invalid or has expired. Run `agid dashboard` for a new one.", http.StatusUnauthorized)
		return
	}
	if err := s.startAdminSession(w, r); err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	http.Redirect(w, r, "/dashboard/", http.StatusFound)
}

// loginLimiter counts dashboard password attempts across all clients (behind
// Docker or a proxy every client has the same address). Each attempt is
// counted before the password is checked, so parallel requests cannot get
// past the limit; a correct password clears the count. The one-time link
// from `agid dashboard` is not limited, so the owner is never locked out.
type loginLimiter struct {
	mu       sync.Mutex
	attempts []time.Time
	max      int
	window   time.Duration
	now      func() time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{max: 5, window: 15 * time.Minute, now: time.Now}
}

// allow records an attempt and reports whether it may go ahead.
func (l *loginLimiter) allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	kept := l.attempts[:0]
	for _, t := range l.attempts {
		if now.Sub(t) < l.window {
			kept = append(kept, t)
		}
	}
	l.attempts = kept
	if len(l.attempts) >= l.max {
		return false
	}
	l.attempts = append(l.attempts, now)
	return true
}

func (l *loginLimiter) reset() {
	l.mu.Lock()
	l.attempts = nil
	l.mu.Unlock()
}

func (s *Server) handlePasswordLogin(w http.ResponseWriter, r *http.Request) {
	if !s.logins.allow() {
		writeJSON(w, 429, map[string]any{"error": "too many attempts; try again later or run agid dashboard"})
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body)
	if !dashboard.CheckPassword(s.passwordHash(), body.Password) {
		time.Sleep(s.loginDelay)
		writeJSON(w, 401, map[string]any{"error": "wrong password"})
		return
	}
	s.logins.reset()
	if err := s.startAdminSession(w, r); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func sinceDays(r *http.Request) time.Time {
	d, _ := strconv.Atoi(r.URL.Query().Get("days"))
	if d <= 0 || d > 365 {
		d = 30
	}
	y, m, day := time.Now().Date()
	return time.Date(y, m, day, 0, 0, 0, 0, time.Local).AddDate(0, 0, -(d - 1))
}

func (s *Server) apiOverview(w http.ResponseWriter, r *http.Request) {
	since := sinceDays(r)
	sum, err := s.Store.Summary(since)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	ts, err := s.Store.Timeseries(since)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	if ts == nil {
		ts = []store.Point{}
	}
	out := map[string]any{"since": since.Format("2006-01-02"), "summary": sum, "series": ts}
	if s.Account != nil {
		st := s.Account.Status()
		st.Service, st.Machine = "", "" // the dashboard has no use for them
		out["account"] = st
	}
	writeJSON(w, 200, out)
}

func (s *Server) apiUsage(w http.ResponseWriter, r *http.Request) {
	by := r.URL.Query().Get("by")
	if by != "model" {
		by = "key"
	}
	g, err := s.Store.UsageBy(by, sinceDays(r))
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	if g == nil {
		g = []store.Group{}
	}
	writeJSON(w, 200, map[string]any{"by": by, "rows": g})
}

func (s *Server) apiLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	rows, err := s.Store.Logs(store.LogFilter{KeyID: q.Get("key"), Provider: q.Get("provider"), Model: q.Get("model"),
		ErrorsOnly: q.Get("errors") == "1", Limit: limit, Offset: offset})
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	if rows == nil {
		rows = []store.LogRow{}
	}
	writeJSON(w, 200, map[string]any{"rows": rows})
}

func (s *Server) apiKeys(w http.ResponseWriter, r *http.Request) {
	list, err := s.Keys.List()
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	out := []map[string]any{}
	unix := func(t *time.Time) any {
		if t == nil {
			return nil
		}
		return t.Unix()
	}
	now := time.Now()
	for _, k := range list {
		out = append(out, map[string]any{"id": k.ID, "name": k.Name, "profile": k.Profile, "scope": k.Scope,
			"created_at": k.CreatedAt.Unix(), "expires_at": unix(k.ExpiresAt), "last_used_at": unix(k.LastUsedAt),
			"revoked_at": unix(k.RevokedAt), "disabled_at": unix(k.DisabledAt), "active": k.Active(now),
			"status": k.Status(now), "prefix": keys.Prefix + k.ID + "_…"})
	}
	profiles := []map[string]any{}
	for name, p := range s.Cfg.Profiles {
		profiles = append(profiles, map[string]any{"name": name, "description": p.Description})
	}
	writeJSON(w, 200, map[string]any{"keys": out, "profiles": profiles, "cloud": s.cloudPlan()})
}

// cloudPlan reports whether this Machine's Plan includes Cloud, where a
// global key works. Until then the dashboard leaves global keys out.
func (s *Server) cloudPlan() bool {
	if s.Account == nil {
		return false
	}
	p := s.Account.Status().Plan
	return p == "cloud" || p == "business"
}

// newKey is what the dashboard shows once for a new key: the key, the address
// programs call, and the models its profile allows.
func (s *Server) newKey(full string, k *store.APIKey) map[string]any {
	models := []string{}
	if prof, ok := s.Cfg.Profiles[k.Profile]; ok {
		for _, m := range pickerModels(s.Providers.Models(), &prof) {
			models = append(models, m.ID)
		}
	}
	return map[string]any{"id": k.ID, "key": full, "base_url": s.Cfg.BaseURL(), "models": models}
}

func (s *Server) apiCreateKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Profile     string `json:"profile"`
		ExpiresDays int    `json:"expires_days"`
		Scope       string `json:"scope"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid JSON"})
		return
	}
	if body.Scope == "" {
		body.Scope = string(keys.Local)
	}
	full, k, err := s.Keys.Issue(body.Name, body.Profile, time.Duration(body.ExpiresDays)*24*time.Hour, keys.Scope(body.Scope))
	if err != nil {
		keyError(w, err)
		return
	}
	writeJSON(w, 200, s.newKey(full, k))
}

func (s *Server) apiRevokeKey(w http.ResponseWriter, r *http.Request) {
	if err := s.Keys.Revoke(r.PathValue("id")); err != nil {
		keyError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) apiDisableKey(w http.ResponseWriter, r *http.Request) {
	s.keyChange(w, s.Keys.Disable(r.PathValue("id")))
}

func (s *Server) apiEnableKey(w http.ResponseWriter, r *http.Request) {
	s.keyChange(w, s.Keys.Enable(r.PathValue("id")))
}

func (s *Server) apiKeyScope(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Scope string `json:"scope"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid JSON"})
		return
	}
	s.keyChange(w, s.Keys.SetScope(r.PathValue("id"), keys.Scope(body.Scope)))
}

// keyChange answers a change to a key.
func (s *Server) keyChange(w http.ResponseWriter, err error) {
	if err != nil {
		keyError(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) apiRotateKey(w http.ResponseWriter, r *http.Request) {
	full, k, err := s.Keys.Rotate(r.PathValue("id"))
	if err != nil {
		keyError(w, err)
		return
	}
	writeJSON(w, 200, s.newKey(full, k))
}

// keyError writes a keyring refusal for the dashboard.
func keyError(w http.ResponseWriter, err error) {
	var inv *keys.Invalid
	switch {
	case errors.As(err, &inv):
		writeJSON(w, 400, map[string]any{"error": inv.Reason})
	case errors.Is(err, keys.ErrUnknown):
		writeJSON(w, 404, map[string]any{"error": "no such key"})
	default:
		writeJSON(w, 500, map[string]any{"error": err.Error()})
	}
}

func (s *Server) apiProviders(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	list := s.Providers.Status(ctx)
	var orInfo *provider.KeyInfo
	if or := s.Providers.OpenRouter(); or != nil {
		orInfo, _ = or.CheckKey(ctx)
	}
	catalog, err := s.Providers.Catalog(r.Context())
	if err != nil {
		for i, p := range list {
			if p.Name == provider.NameCodex && p.Ready {
				list[i].Detail = err.Error()
				if err != provider.ErrCodexCatalog {
					list[i].SignedIn, list[i].Ready = false, false
					list[i].CheckFailed = err != provider.ErrCodexSignIn
				}
			}
		}
	}
	models := []map[string]string{}
	for _, m := range pickerModels(catalog, nil) {
		models = append(models, map[string]string{"id": m.ID, "provider": m.Provider})
	}
	writeJSON(w, 200, map[string]any{"providers": list, "openrouter_key": orInfo, "models": models,
		"listen": s.Cfg.Listen, "workspace": s.Policy.Workspace()})
}
