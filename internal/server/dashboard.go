package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/lab47x/agenticid/internal/dashboard"
	"github.com/lab47x/agenticid/internal/keys"
	"github.com/lab47x/agenticid/internal/provider"
	"github.com/lab47x/agenticid/internal/store"
)

const (
	adminCookie = "agid_admin"
	adminTTL    = 12 * time.Hour
)

// CreateKey makes a new API key and returns the full secret once.
func CreateKey(st *store.Store, secret []byte, name, profile string, expires time.Duration) (string, *store.APIKey, error) {
	id, full, err := keys.Generate()
	if err != nil {
		return "", nil, err
	}
	_, sec, _ := keys.Parse(full)
	k := &store.APIKey{ID: id, Name: name, Hash: keys.Hash(secret, sec), Profile: profile, CreatedAt: time.Now()}
	if expires > 0 {
		t := time.Now().Add(expires)
		k.ExpiresAt = &t
	}
	return full, k, st.CreateKey(k)
}

// HashPassword returns a bcrypt hash for the dashboard password.
func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func (s *Server) mountDashboard(mux *http.ServeMux) {
	static, _ := fs.Sub(dashboard.Files, "static")
	fileServer := http.StripPrefix("/dashboard/", http.FileServer(http.FS(static)))
	mux.HandleFunc("GET /dashboard", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/dashboard/", http.StatusFound)
	})
	mux.HandleFunc("GET /dashboard/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
		w.Header().Set("Cache-Control", "no-store")
		fileServer.ServeHTTP(w, r)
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
	mux.HandleFunc("GET /dashboard/api/providers", s.admin(s.apiProviders))
}

// admin requires a dashboard session, and a custom header on writes so a
// third-party page cannot submit forms on the user's behalf.
func (s *Server) admin(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(adminCookie)
		if err != nil || !s.Store.ValidAdminSession(c.Value) {
			writeJSON(w, 401, map[string]any{"error": "login required", "password_set": s.Cfg.Dashboard.PasswordHash != ""})
			return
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
	if err := s.Store.AddAdminSession(tok, adminTTL); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: adminCookie, Value: tok, Path: "/dashboard", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: r.TLS != nil, MaxAge: int(adminTTL.Seconds())})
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
	if s.Cfg.Dashboard.PasswordHash == "" ||
		bcrypt.CompareHashAndPassword([]byte(s.Cfg.Dashboard.PasswordHash), []byte(body.Password)) != nil {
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
	writeJSON(w, 200, map[string]any{"since": since.Format("2006-01-02"), "summary": sum, "series": ts})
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
	list, err := s.Store.ListKeys()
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
	for _, k := range list {
		out = append(out, map[string]any{"id": k.ID, "name": k.Name, "profile": k.Profile,
			"created_at": k.CreatedAt.Unix(), "expires_at": unix(k.ExpiresAt), "last_used_at": unix(k.LastUsedAt),
			"revoked_at": unix(k.RevokedAt), "active": k.Active(time.Now()), "prefix": keys.Prefix + k.ID + "_…"})
	}
	profiles := []map[string]any{}
	for name, p := range s.Cfg.Profiles {
		profiles = append(profiles, map[string]any{"name": name, "description": p.Description})
	}
	writeJSON(w, 200, map[string]any{"keys": out, "profiles": profiles})
}

func (s *Server) apiCreateKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name        string `json:"name"`
		Profile     string `json:"profile"`
		ExpiresDays int    `json:"expires_days"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "invalid JSON"})
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if body.Name == "" || len(body.Name) > 64 {
		writeJSON(w, 400, map[string]any{"error": "name is required (up to 64 characters)"})
		return
	}
	if _, ok := s.Cfg.Profiles[body.Profile]; !ok {
		writeJSON(w, 400, map[string]any{"error": "unknown profile"})
		return
	}
	full, k, err := CreateKey(s.Store, s.ServerSecret, body.Name, body.Profile, time.Duration(body.ExpiresDays)*24*time.Hour)
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"id": k.ID, "key": full})
}

func (s *Server) apiRevokeKey(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.RevokeKey(r.PathValue("id")); err != nil {
		code := 500
		if errors.Is(err, store.ErrNotFound) {
			code = 404
		}
		writeJSON(w, code, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *Server) apiProviders(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	var list []ProviderInfo
	if s.ProviderStatus != nil {
		list = s.ProviderStatus(ctx)
	}
	var orInfo *provider.KeyInfo
	if or := s.Providers.OpenRouter(); or != nil {
		orInfo, _ = or.CheckKey(ctx)
	}
	models := []map[string]string{}
	for _, m := range s.Providers.Models() {
		models = append(models, map[string]string{"id": m.ID, "provider": m.Provider})
	}
	writeJSON(w, 200, map[string]any{"providers": list, "openrouter_key": orInfo, "models": models,
		"listen": s.Cfg.Listen, "workspace": s.Cfg.Workspace})
}
