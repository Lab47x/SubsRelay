package chatgpt

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/zalando/go-keyring"
)

// Keyring is where the refresh token goes when the machine has one: the
// macOS keychain, Windows Credential Manager, or the Secret Service on
// Linux desktops.
type Keyring interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

// SystemKeyring is the operating system's keyring.
type SystemKeyring struct{}

func (SystemKeyring) Get(service, user string) (string, error) { return keyring.Get(service, user) }
func (SystemKeyring) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}
func (SystemKeyring) Delete(service, user string) error { return keyring.Delete(service, user) }

// keyringService names SubsRelay's keyring entries; the user is the host id,
// so two data folders on one machine keep separate sign-ins.
const keyringService = "SubsRelay Sign in with ChatGPT"

// Store saves the credential record in the data folder and the refresh
// token in the keyring. Without a keyring (a server or container), the
// refresh token stays in the record, which only the Owner can read.
type Store struct {
	Dir     string  // chatgpt/ in the data folder
	Keyring Keyring // nil: no keyring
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
	if c.InKeyring {
		if s.Keyring == nil {
			return &c, nil // the record is there; its refresh token is not reachable
		}
		rt, err := s.Keyring.Get(keyringService, c.HostID)
		if err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return nil, fmt.Errorf("reading the ChatGPT refresh token from the system keyring: %w", err)
		}
		c.RefreshToken = rt
	}
	return &c, nil
}

// Save writes c, the refresh token to the keyring when it takes it.
func (s *Store) Save(c *Credential) error {
	rec := *c
	rec.InKeyring = false
	if s.Keyring != nil && rec.RefreshToken != "" && rec.HostID != "" {
		if err := s.Keyring.Set(keyringService, rec.HostID, rec.RefreshToken); err == nil {
			rec.RefreshToken, rec.InKeyring = "", true
		}
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	if err := writePrivate(s.path(), b); err != nil {
		return err
	}
	c.InKeyring = rec.InKeyring
	return nil
}

// Delete removes the saved sign-in.
func (s *Store) Delete() error {
	c, _ := s.Load()
	if c != nil && c.InKeyring && s.Keyring != nil {
		if err := s.Keyring.Delete(keyringService, c.HostID); err != nil && !errors.Is(err, keyring.ErrNotFound) {
			return err
		}
	}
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
