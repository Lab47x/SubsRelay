package update

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// CheckFile is where the last check for a newer release is kept, in the
// data folder, so the menu, `agid doctor` and the dashboard share it.
const CheckFile = "update.json"

// CheckEvery is how often SubsRelay looks for a newer release.
const CheckEvery = 24 * time.Hour

// Check is the last look at the newest release.
type Check struct {
	Latest  string    `json:"latest,omitempty"` // the newest release's tag, such as "v1.0.1"; empty if never found
	Checked time.Time `json:"checked"`          // when SubsRelay last asked, found or not
}

// Available is the newer release than current that the check found, as a
// version such as "1.0.1", or "" when there is none.
func (c Check) Available(current string) string {
	if c.Latest == "" || !Newer(c.Latest, current) {
		return ""
	}
	return strings.TrimPrefix(c.Latest, "v")
}

// Due reports whether the check is old enough to ask again.
func (c Check) Due(now time.Time) bool {
	return now.Sub(c.Checked) >= CheckEvery || c.Checked.After(now)
}

// LoadCheck reads the last check from dir; a missing or unreadable file is
// no check at all.
func LoadCheck(dir string) Check {
	var c Check
	b, err := os.ReadFile(filepath.Join(dir, CheckFile))
	if err != nil || json.Unmarshal(b, &c) != nil || (c.Latest != "" && !tagRE.MatchString(c.Latest)) {
		return Check{}
	}
	return c
}

// SaveCheck writes the check to dir.
func SaveCheck(dir string, c Check) error {
	b, err := json.Marshal(c)
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, CheckFile+".tmp")
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, CheckFile))
}

// Refresh asks for the newest release and saves what it found in dir. A
// failed ask is saved too, keeping the release found before, so an offline
// computer isn't asked again until the next day.
func Refresh(ctx context.Context, client *http.Client, base, dir string) (Check, error) {
	c := LoadCheck(dir)
	tag, err := Latest(ctx, client, base)
	if err == nil {
		c.Latest = tag
	}
	c.Checked = time.Now().UTC()
	return c, errors.Join(err, SaveCheck(dir, c))
}

// Release reports whether version is a release build, which can be
// updated; a development build ("dev") can't.
func Release(version string) bool {
	_, ok := parse(version)
	return ok
}
