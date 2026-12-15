package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/lab47x/agenticid/internal/uninstall"
)

// The dashboard's Uninstall, on the Settings page: SubsRelay removing itself
// from this computer, everything or only the program, as `agid uninstall`
// does. It runs inside the SubsRelay that answers, so it goes in two steps:
// the request stops starting at login, removes the shortcut and (for
// everything) unlinks the account, and answers; then Finish stops this
// server and, once it has stopped, deletes the files.

// Uninstall lets the dashboard remove SubsRelay.
type Uninstall struct {
	// New finds what there is to remove now.
	New func() (*uninstall.Uninstaller, error)
	// Finish is called once the answer is sent: it stops this server and
	// then removes the files for mode m.
	Finish func(u *uninstall.Uninstaller, m uninstall.Mode)
}

// apiUninstallPlan says what each kind of uninstall removes and keeps here.
func (s *Server) apiUninstallPlan(w http.ResponseWriter, r *http.Request) {
	if s.Uninstall == nil {
		writeJSON(w, 200, map[string]any{"available": false})
		return
	}
	u, err := s.Uninstall.New()
	if err != nil {
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	writeJSON(w, 200, map[string]any{
		"available":                   true,
		"local":                       s.localOnly() && direct(r),
		"data_dir":                    u.DataDir,
		string(uninstall.Everything):  u.Summary(uninstall.Everything),
		string(uninstall.ProgramOnly): u.Summary(uninstall.ProgramOnly),
	})
}

// apiUninstall removes SubsRelay. Only a dashboard that this computer alone
// can reach may: on a LAN address, or behind a proxy or tunnel that says so
// in a forwarding header, a guessed or leaked dashboard password would
// otherwise let anyone there delete it. There, `agid uninstall` does.
func (s *Server) apiUninstall(w http.ResponseWriter, r *http.Request) {
	if s.Uninstall == nil {
		writeJSON(w, 404, map[string]any{"error": "SubsRelay can't be uninstalled from here"})
		return
	}
	if !s.localOnly() || !direct(r) {
		writeJSON(w, 403, map[string]any{"error": "This dashboard can be reached from other devices, so uninstall SubsRelay on this computer: run agid uninstall"})
		return
	}
	var body struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&body); err != nil {
		writeJSON(w, 400, map[string]any{"error": "bad request body"})
		return
	}
	mode, err := uninstall.ParseMode(body.Mode)
	if err != nil {
		writeJSON(w, 400, map[string]any{"error": err.Error()})
		return
	}
	if !s.uninstalling.CompareAndSwap(false, true) {
		writeJSON(w, 409, map[string]any{"error": "SubsRelay is already being uninstalled"})
		return
	}
	// Update now could put the program back, or restart it, while it goes.
	// Each sets its own flag before it reads the other's, so of two at once
	// at least one sees the other.
	if s.updating.Load() {
		s.uninstalling.Store(false)
		writeJSON(w, 409, map[string]any{"error": "SubsRelay is updating. Try again once it has restarted."})
		return
	}
	u, err := s.Uninstall.New()
	if err != nil {
		s.uninstalling.Store(false)
		writeJSON(w, 500, map[string]any{"error": err.Error()})
		return
	}
	// Not the request's context: unlinking should finish even if the page is closed.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), time.Minute)
	defer cancel()
	rep := u.Detach(ctx, mode, true)
	if rep.Failed() {
		// Nothing is deleted while, say, the logon task is still there to start a deleted program.
		s.uninstalling.Store(false)
		s.Log.Warn("uninstall from the dashboard stopped", "mode", mode, "steps", rep.Steps)
		writeJSON(w, 500, map[string]any{"error": "SubsRelay couldn't be uninstalled: see the steps below. Nothing was deleted; try again, or run agid uninstall on this computer.",
			"steps": rep.Steps})
		return
	}
	s.Log.Info("uninstalling SubsRelay from the dashboard; stopping", "mode", mode)
	writeJSON(w, 200, map[string]any{"steps": rep.Steps, "data_dir": u.DataDir, "program": u.Program})
	if f, ok := w.(http.Flusher); ok {
		f.Flush()
	}
	go s.Uninstall.Finish(u, mode)
}
