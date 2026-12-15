package server

import (
	"context"
	"net/http"
	"time"
)

// Release is the running SubsRelay's version and how to update it, for the
// dashboard's update notice.
type Release struct {
	Version string        // the running version, such as "1.0.0"
	Newer   func() string // a newer release's version, such as "1.0.1", or ""; nil finds none
	Command string        // what updates it, such as "agid update"
	// Update installs the newest release over the running program, for the
	// dashboard's Update now; nil where it can't, as in Docker or a
	// development build.
	Update func(context.Context) (Updated, error)
}

// Updated is the release Update installed.
type Updated struct {
	Version string // such as "1.0.1"
	// Restart stops this SubsRelay, once its answer is sent, so that the
	// background service starts the new program; nil when nothing would
	// start it again, as when it runs in a terminal.
	Restart func()
}

// updateTimeout bounds Update now's download and install.
const updateTimeout = 5 * time.Minute

// apiVersion tells the dashboard which SubsRelay runs, whether a newer
// release is out, and whether Update now can install it.
func (s *Server) apiVersion(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"version": s.Release.Version, "update": "", "can_update": s.Release.Update != nil}
	if s.Release.Newer != nil {
		if v := s.Release.Newer(); v != "" {
			out["update"], out["command"] = v, s.Release.Command
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// apiUpdate is the dashboard's Update now: it installs the newest release
// and restarts SubsRelay on it. The answer comes before the restart; the
// dashboard then waits for the new version to answer. One update runs at a
// time.
func (s *Server) apiUpdate(w http.ResponseWriter, r *http.Request) {
	if s.Release.Update == nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "SubsRelay can't update itself here. Run: " + s.Release.Command})
		return
	}
	if !s.updating.CompareAndSwap(false, true) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "SubsRelay is already updating."})
		return
	}
	if s.uninstalling.Load() {
		s.updating.Store(false)
		writeJSON(w, http.StatusConflict, map[string]any{"error": "SubsRelay is being uninstalled."})
		return
	}
	// Closing the page doesn't stop a download half way.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), updateTimeout)
	defer cancel()
	u, err := s.Release.Update(ctx)
	if err != nil {
		s.updating.Store(false)
		s.Log.Warn("dashboard update failed", "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": err.Error()})
		return
	}
	s.Log.Info("SubsRelay updated from the dashboard", "from", s.Release.Version, "to", u.Version, "restarting", u.Restart != nil)
	writeJSON(w, http.StatusOK, map[string]any{"version": u.Version, "restarting": u.Restart != nil})
	if u.Restart == nil {
		s.updating.Store(false)
		return
	}
	// Send the answer before stopping. Stopping waits for this request to
	// end, and from here on no other update starts.
	_ = http.NewResponseController(w).Flush()
	u.Restart()
}
