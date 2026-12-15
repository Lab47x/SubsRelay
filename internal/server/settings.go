package server

import (
	"encoding/json"
	"net"
	"net/http"
	"sync"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/dashboard"
	"github.com/lab47x/agenticid/internal/policy"
)

// The dashboard's Settings page: the working folder, who can reach the API
// (shown; changed in config.toml), the dashboard password and starting at
// login. A change to config.toml is written first and then used at once.

// settingsLock guards the settings the dashboard can change while the server
// runs. The working folder has its own lock in the policy, which reads it on
// every run.
type settingsLock struct {
	save sync.Mutex   // one change of config.toml at a time
	pw   sync.RWMutex // guards Cfg.Dashboard.PasswordHash
}

// passwordHash is the dashboard password's hash, or "" when none is set.
func (s *Server) passwordHash() string {
	s.settings.pw.RLock()
	defer s.settings.pw.RUnlock()
	return s.Cfg.Dashboard.PasswordHash
}

// saveConfig changes config.toml as it is on disk, not the server's copy:
// that copy can hold flags given to `agid serve`, such as --listen.
func (s *Server) saveConfig(change func(*config.Config)) error {
	c, err := config.Load()
	if err != nil {
		return err
	}
	change(c)
	return c.Save()
}

// localOnly reports whether the server listens on this computer only, so that
// only programs on it can reach the dashboard.
func (s *Server) localOnly() bool {
	host, _, _ := net.SplitHostPort(s.Cfg.Listen)
	return host == "127.0.0.1" || host == "localhost" || host == "::1"
}

func (s *Server) apiSettings(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]any{
		"workspace":      s.Policy.Workspace(),
		"listen":         s.Cfg.Listen,
		"local":          s.localOnly(),
		"config_file":    config.Path("config.toml"),
		"password_set":   s.passwordHash() != "",
		"start_at_login": s.startAtLogin(),
	})
}

// startAtLogin reports whether SubsRelay starts at login, for the page.
func (s *Server) startAtLogin() map[string]any {
	if s.Startup == nil {
		return map[string]any{"available": false}
	}
	on, err := s.Startup.StartsAtLogin()
	st := map[string]any{"available": true, "on": on}
	if err != nil {
		st["error"] = err.Error()
	}
	return st
}

// apiSetStartAtLogin turns starting at login on or off. SubsRelay keeps
// running either way.
func (s *Server) apiSetStartAtLogin(w http.ResponseWriter, r *http.Request) {
	if s.Startup == nil {
		writeJSON(w, 404, map[string]any{"error": "starting at login can't be set on this system"})
		return
	}
	var body struct {
		On *bool `json:"on"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil || body.On == nil {
		writeJSON(w, 400, map[string]any{"error": "bad request body"})
		return
	}
	s.settings.save.Lock()
	defer s.settings.save.Unlock()
	if err := s.Startup.SetStartAtLogin(*body.On); err != nil {
		writeJSON(w, 500, map[string]any{"error": "Could not change starting at login: " + err.Error()})
		return
	}
	s.Log.Info("start at login changed in the dashboard", "on", *body.On)
	writeJSON(w, 200, s.startAtLogin())
}

// apiSetWorkspace changes the working folder. Runs that start afterwards use
// it; sessions started in the old one can no longer continue, unless a key's
// profile names that folder.
//
// Only a dashboard that this computer alone can reach may change it: on a LAN
// address, a guessed or leaked dashboard password would otherwise let runs
// write to any of the user's folders. There it is changed in config.toml.
func (s *Server) apiSetWorkspace(w http.ResponseWriter, r *http.Request) {
	if !s.localOnly() {
		writeJSON(w, 403, map[string]any{"error": "SubsRelay can be reached from other computers, so change the working folder in " +
			config.Path("config.toml") + " on this computer, then restart SubsRelay"})
		return
	}
	var body struct {
		Workspace string `json:"workspace"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "bad request body"})
		return
	}
	s.settings.save.Lock()
	defer s.settings.save.Unlock()
	if err := s.Policy.CheckFolder(body.Workspace); err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	// Check it first, then save, then use it: SetWorkspace gives the folder as stored.
	dir := policy.CleanFolder(body.Workspace)
	if err := s.saveConfig(func(c *config.Config) { c.Workspace = dir }); err != nil {
		writeJSON(w, 500, map[string]any{"error": "could not save config.toml: " + err.Error()})
		return
	}
	if _, err := s.Policy.SetWorkspace(dir); err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	s.Log.Info("working folder changed in the dashboard", "workspace", dir)
	writeJSON(w, 200, map[string]any{"workspace": dir})
}

// apiSetPassword sets, changes or removes the dashboard password. When one is
// set, it must be given first; wrong guesses count against the same limit as
// sign-ins. Every other dashboard session is signed out.
func (s *Server) apiSetPassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current  string `json:"current"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "bad request body"})
		return
	}
	if body.Password != "" && (len(body.Password) < minPassword || len(body.Password) > maxPassword) {
		writeJSON(w, 400, map[string]any{"error": "use a password of 8 to 72 characters"})
		return
	}
	s.settings.save.Lock()
	defer s.settings.save.Unlock()
	if old := s.passwordHash(); old != "" {
		if !s.logins.allow() {
			writeJSON(w, 429, map[string]any{"error": "too many attempts; try again in 15 minutes"})
			return
		}
		if !dashboard.CheckPassword(old, body.Current) {
			writeJSON(w, 403, map[string]any{"error": "the current password is wrong"})
			return
		}
		s.logins.reset()
	}
	hash := ""
	if body.Password != "" {
		h, err := dashboard.HashPassword(body.Password)
		if err != nil {
			writeJSON(w, 500, map[string]any{"error": err.Error()})
			return
		}
		hash = h
	}
	if err := s.saveConfig(func(c *config.Config) { c.Dashboard.PasswordHash = hash }); err != nil {
		writeJSON(w, 500, map[string]any{"error": "could not save config.toml: " + err.Error()})
		return
	}
	s.settings.pw.Lock()
	s.Cfg.Dashboard.PasswordHash = hash
	s.settings.pw.Unlock()
	if c, err := r.Cookie(adminCookie); err == nil {
		if err := s.Store.DeleteOtherAdminSessions(c.Value); err != nil {
			s.Log.Warn("could not sign out other dashboard sessions", "err", err)
		}
	}
	s.Log.Info("dashboard password changed in the dashboard", "set", hash != "")
	writeJSON(w, 200, map[string]any{"password_set": hash != ""})
}

// A dashboard password set in the dashboard has 8 to 72 bytes: bcrypt uses
// no more than 72.
const (
	minPassword = 8
	maxPassword = 72
)
