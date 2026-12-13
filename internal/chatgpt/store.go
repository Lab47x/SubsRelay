package chatgpt

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"
)

// Store saves the sign-in, refresh token included, in chatgpt/credential.json
// in the data folder. Only the Owner can read the file, and Runs cannot:
// chatgpt/ is on the deny list. It is not kept in the system keyring,
// because on macOS and Linux desktops any program the Owner runs, an Agent
// mode Run included, may read a keyring entry without a prompt.
type Store struct {
	Dir string // chatgpt/ in the data folder
}

func (s *Store) path() string { return filepath.Join(s.Dir, "credential.json") }

// modTime is when the record last changed, or zero when there is none.
func (s *Store) modTime() time.Time {
	fi, err := os.Stat(s.path())
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// Load reads the saved sign-in. It returns nil and no error when there is
// none.
func (s *Store) Load() (*Credential, error) {
	b, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var c Credential
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// Save writes c in one step, readable only by the Owner.
func (s *Store) Save(c *Credential) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	return writePrivate(s.path(), b)
}

// Delete removes the saved sign-in.
func (s *Store) Delete() error {
	if err := os.Remove(s.path()); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// writePrivate replaces path in one step with a file only the Owner can
// read.
func writePrivate(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-")
	if err != nil {
		return err
	}
	name := tmp.Name()
	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, 0o600)
	}
	if err == nil {
		err = os.Rename(name, path)
	}
	if err != nil {
		os.Remove(name)
	}
	return err
}
