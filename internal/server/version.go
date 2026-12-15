package server

import "net/http"

// Release is the running SubsRelay's version and how to update it, for the
// dashboard's update notice.
type Release struct {
	Version string        // the running version, such as "1.0.0"
	Newer   func() string // a newer release's version, such as "1.0.1", or ""; nil finds none
	Command string        // what updates it, such as "agid update"
}

// apiVersion tells the dashboard which SubsRelay runs and whether a newer
// release is out.
func (s *Server) apiVersion(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"version": s.Release.Version, "update": ""}
	if s.Release.Newer != nil {
		if v := s.Release.Newer(); v != "" {
			out["update"], out["command"] = v, s.Release.Command
		}
	}
	writeJSON(w, http.StatusOK, out)
}
