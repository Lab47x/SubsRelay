package server

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/account"
	"github.com/lab47x/agenticid/internal/checkin"
	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
)

// The dashboard's Get started page: what is left to set up on this Machine,
// linking it to the Owner's Account from the browser, and a test prompt for
// each agent.

// linking is the dashboard's link to the Account while the Owner approves it
// in the portal. One runs at a time.
type linking struct {
	mu      sync.Mutex
	running bool
	link    *checkin.Link // what to open and the code to compare, while running
	err     string        // why the last attempt ended without a link
}

// linkService is the machine service the dashboard links through; tests
// replace it.
var linkService = account.DefaultService

// apiStart reports what the Get started page shows: the agents, the link to
// the Account and the number of keys that still work.
func (s *Server) apiStart(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	agents := []map[string]any{}
	for _, p := range s.Providers.Status(ctx) {
		agents = append(agents, map[string]any{"name": p.Name, "enabled": p.Enabled, "ready": p.Ready,
			"detail": p.Detail, "testable": p.Enabled && p.Ready && s.Providers.Agent(p.Name) != nil})
	}
	list, err := s.Keys.List()
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	active, used, now := 0, false, time.Now()
	for _, k := range list {
		if k.Active(now) {
			active++
			used = used || k.LastUsedAt != nil
		}
	}
	// used: an app has called SubsRelay with one of the keys.
	out := map[string]any{"agents": agents, "keys": active, "used": used, "base_url": s.Cfg.BaseURL(), "link": s.linkState()}
	if s.Account != nil && s.Account.Enforced() {
		out["account"] = s.Account.Status()
	}
	writeJSON(w, 200, out)
}

// apiLinkState answers only the link and the Account, which is all the page
// asks every few seconds while a link waits for approval: /start runs every
// agent's checks.
func (s *Server) apiLinkState(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"link": s.linkState()}
	if s.Account != nil && s.Account.Enforced() {
		out["account"] = s.Account.Status()
	}
	writeJSON(w, 200, out)
}

func (s *Server) linkState() map[string]any {
	s.linking.mu.Lock()
	defer s.linking.mu.Unlock()
	st := map[string]any{"running": s.linking.running, "error": s.linking.err}
	if l := s.linking.link; l != nil {
		st["url"], st["code"], st["expires"] = l.URL, l.Code, l.Expires.Unix()
	}
	return st
}

// apiLink starts linking this Machine to the Owner's Account, as `agid link`
// does, and answers with the portal address and the code to compare there.
// The link finishes in the background once the Owner approves it; the page
// asks GET /link until it shows. A link already waiting is answered again.
func (s *Server) apiLink(w http.ResponseWriter, r *http.Request) {
	if s.Account == nil || !s.Account.Enforced() {
		writeJSON(w, 400, map[string]any{"error": "this build of SubsRelay needs no account"})
		return
	}
	if s.Account.Status().Linked {
		writeJSON(w, 409, map[string]any{"error": "this machine is already linked"})
		return
	}
	s.linking.mu.Lock()
	if s.linking.running {
		s.linking.mu.Unlock()
		writeJSON(w, 200, s.linkState())
		return
	}
	s.linking.running, s.linking.link, s.linking.err = true, nil, ""
	s.linking.mu.Unlock()

	shown := make(chan struct{})
	done := make(chan struct{})
	name, _ := os.Hostname()
	go func() {
		defer close(done)
		// Not the request's context: the Owner approves after this answer is sent.
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		_, err := s.Account.Link(ctx, linkService(), strings.TrimSpace(name), func(l checkin.Link) {
			s.linking.mu.Lock()
			s.linking.link = &l
			s.linking.mu.Unlock()
			close(shown)
		})
		s.linking.mu.Lock()
		defer s.linking.mu.Unlock()
		s.linking.running, s.linking.link = false, nil
		if err != nil && !errors.Is(err, account.ErrLinked) {
			s.linking.err = strings.ReplaceAll(err.Error(), "run `agid link` again", "try again")
			s.Log.Warn("dashboard link failed", "err", err)
		}
	}()
	select {
	case <-shown:
		writeJSON(w, 200, s.linkState())
	case <-done:
		st := s.linkState()
		if st["error"] == "" {
			writeJSON(w, 200, st)
			return
		}
		writeJSON(w, 502, map[string]any{"error": st["error"]})
	case <-r.Context().Done():
	}
}

// apiTestAgent sends one short prompt to an agent, with the readonly
// profile's limits, as setup's test does.
func (s *Server) apiTestAgent(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	a := s.Providers.Agent(name)
	if a == nil {
		writeJSON(w, 404, map[string]any{"error": name + " is not set up"})
		return
	}
	prof, ok := s.Cfg.Profiles["readonly"]
	if !ok {
		prof = config.DefaultProfiles()["readonly"]
	}
	grant, err := s.Policy.Grant(prof, "", "")
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	start := time.Now()
	res, err := a.Run(ctx, provider.Request{Prompt: "Reply with exactly one word: ready", Grant: grant}, func(provider.Event) {})
	if err != nil {
		writeJSON(w, 200, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true, "reply": strings.TrimSpace(res.Text),
		"seconds": time.Since(start).Round(100 * time.Millisecond).Seconds()})
}
