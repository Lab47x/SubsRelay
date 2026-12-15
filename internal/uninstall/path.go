package uninstall

import (
	"path/filepath"
	"strings"
)

// withoutDir is a Windows PATH value with every entry that names dir taken
// out, comparing them as Windows does: ignoring case and a trailing
// backslash, after expanding variables such as %USERPROFILE% with expand.
// It reports whether anything was taken out.
func withoutDir(path, dir string, expand func(string) string) (string, bool) {
	norm := func(p string) string {
		p = strings.TrimSpace(strings.Trim(strings.TrimSpace(p), `"`))
		p = strings.TrimRight(expand(p), `\/`)
		return strings.ToLower(filepath.Clean(p))
	}
	want := norm(dir)
	var keep []string
	changed := false
	for _, e := range strings.Split(path, ";") {
		if strings.TrimSpace(e) != "" && norm(e) == want {
			changed = true
			continue
		}
		keep = append(keep, e)
	}
	return strings.Join(keep, ";"), changed
}
