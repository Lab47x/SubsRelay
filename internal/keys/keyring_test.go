package keys

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/store"
)

// These tests drive the keyring through its interface, with a temporary
// SQLite store and the default profiles.

type ring struct {
	*Keyring
	t     *testing.T
	clock time.Time
}

func newRing(t *testing.T) *ring {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "state.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	r := &ring{Keyring: NewKeyring(st, []byte("0123456789abcdef0123456789abcdef"), config.Default()), t: t,
		clock: time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)}
	r.now = func() time.Time { return r.clock }
	return r
}

func (r *ring) issue(name, profile string, lifetime time.Duration) (string, *store.APIKey) {
	r.t.Helper()
	full, k, err := r.Issue(name, profile, lifetime, Local)
	if err != nil {
		r.t.Fatalf("Issue(%q, %q): %v", name, profile, err)
	}
	return full, k
}

func isInvalid(err error, want string) bool {
	var inv *Invalid
	return errors.As(err, &inv) && strings.Contains(inv.Reason, want)
}

func TestIssue(t *testing.T) {
	r := newRing(t)
	full, k := r.issue("  n8n  ", "readonly", 0)
	if !strings.HasPrefix(full, Prefix+k.ID+"_") || k.Name != "n8n" || k.Profile != "readonly" || k.ExpiresAt != nil {
		t.Fatalf("issued %q %+v", full, k)
	}
	if strings.Contains(k.Hash, full[len(Prefix)+idLen+1:]) {
		t.Fatal("the key's secret is stored")
	}
	if other, _ := r.issue("n8n", "readonly", 0); other == full {
		t.Fatal("two keys are the same")
	}
	_, k = r.issue("cron", "chat-only", 90*24*time.Hour)
	if k.ExpiresAt == nil || !k.ExpiresAt.Equal(r.clock.Add(90*24*time.Hour)) {
		t.Fatalf("expires %v", k.ExpiresAt)
	}

	for _, c := range []struct {
		name, profile string
		lifetime      time.Duration
		want          string
	}{
		{"", "readonly", 0, "name of 1 to 64"},
		{"   ", "readonly", 0, "name of 1 to 64"},
		{strings.Repeat("é", 65), "readonly", 0, "name of 1 to 64"},
		{"n8n", "admin", 0, `unknown profile "admin" (known: chat-only, readonly, workspace-write)`},
		{"n8n", "readonly", -time.Hour, "negative"},
	} {
		if _, _, err := r.Issue(c.name, c.profile, c.lifetime, Local); !isInvalid(err, c.want) {
			t.Errorf("Issue(%q, %q, %v) = %v, want %q", c.name, c.profile, c.lifetime, err, c.want)
		}
	}
	if _, _, err := r.Issue(strings.Repeat("é", 64), "readonly", 0, Local); err != nil {
		t.Errorf("64 characters: %v", err)
	}
	if _, _, err := r.Issue("n8n", "readonly", 0, "everywhere"); !isInvalid(err, "local or global") {
		t.Errorf("unknown scope: %v", err)
	}
	if k.Scope != store.ScopeLocal {
		t.Errorf("scope %q, want local", k.Scope)
	}
}

func TestAuthenticate(t *testing.T) {
	r := newRing(t)
	full, k := r.issue("n8n", "readonly", time.Hour)

	got, prof, err := r.Authenticate(full, Direct)
	if err != nil || got.ID != k.ID || prof.CodexSandbox != "read-only" {
		t.Fatalf("Authenticate = %+v, %+v, %v", got, prof, err)
	}
	if again, _ := r.st.GetKey(k.ID); again.LastUsedAt == nil {
		t.Fatal("use not recorded")
	}

	wrongSecret := full[:len(full)-1] + map[bool]string{true: "B", false: "A"}[strings.HasSuffix(full, "A")]
	otherServer := NewKeyring(r.st, []byte("another server secret, 32 bytes!"), config.Default())
	for _, c := range []struct {
		name string
		k    *Keyring
		raw  string
		want error
	}{
		{"empty", r.Keyring, "", ErrMalformed},
		{"not a key", r.Keyring, "sk-123", ErrMalformed},
		{"prefix only", r.Keyring, Prefix, ErrMalformed},
		{"too long", r.Keyring, full + "x", ErrMalformed},
		{"unknown id", r.Keyring, Prefix + "zzzzzzzz" + full[len(Prefix)+idLen:], ErrUnknown},
		{"wrong secret", r.Keyring, wrongSecret, ErrUnknown},
		{"another server's secret", otherServer, full, ErrUnknown},
	} {
		if _, _, err := c.k.Authenticate(c.raw, Direct); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}

	r.clock = r.clock.Add(2 * time.Hour)
	if _, _, err := r.Authenticate(full, Direct); !errors.Is(err, ErrInactive) {
		t.Fatalf("expired: %v", err)
	}

	full, k = r.issue("n8n", "readonly", 0)
	delete(r.cfg.Profiles, "readonly")
	if got, _, err := r.Authenticate(full, Direct); !errors.Is(err, ErrNoProfile) || got == nil || got.Profile != "readonly" {
		t.Fatalf("profile removed: %+v, %v", got, err)
	}
	if err := r.Revoke(k.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Authenticate(full, Direct); !errors.Is(err, ErrInactive) {
		t.Fatalf("revoked: %v", err)
	}
}

func TestRotate(t *testing.T) {
	r := newRing(t)
	oldFull, old := r.issue("n8n", "workspace-write", 30*24*time.Hour)
	r.clock = r.clock.Add(time.Hour)
	full, k, err := r.Rotate(old.ID)
	if err != nil {
		t.Fatal(err)
	}
	if k.ID == old.ID || k.Name != "n8n" || k.Profile != "workspace-write" || !k.ExpiresAt.Equal(r.clock.Add(30*24*time.Hour)) {
		t.Fatalf("rotated key %+v", k)
	}
	if _, _, err := r.Authenticate(full, Direct); err != nil {
		t.Fatalf("new key: %v", err)
	}
	if _, _, err := r.Authenticate(oldFull, Direct); !errors.Is(err, ErrInactive) {
		t.Fatalf("old key after rotate: %v", err)
	}
	if _, _, err := r.Rotate(old.ID); !isInvalid(err, "was revoked") {
		t.Fatalf("rotating a revoked key: %v", err)
	}
	if _, _, err := r.Rotate("nope"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("rotating an unknown key: %v", err)
	}

	// An expired key can be rotated; one whose profile is gone cannot.
	_, short := r.issue("cron", "readonly", time.Minute)
	r.clock = r.clock.Add(time.Hour)
	if _, _, err := r.Rotate(short.ID); err != nil {
		t.Fatalf("rotating an expired key: %v", err)
	}
	_, k = r.issue("cron", "readonly", 0)
	delete(r.cfg.Profiles, "readonly")
	if _, _, err := r.Rotate(k.ID); !isInvalid(err, "unknown profile") {
		t.Fatalf("rotating a key whose profile is gone: %v", err)
	}
	if list, _ := r.List(); len(list) != 5 {
		t.Fatalf("%d keys, want 5", len(list))
	}
}

func TestRevoke(t *testing.T) {
	r := newRing(t)
	_, k := r.issue("n8n", "readonly", 0)
	if err := r.Revoke(k.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.Revoke(k.ID); err != nil {
		t.Fatalf("revoking twice: %v", err)
	}
	if err := r.Revoke("nope"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("revoking an unknown key: %v", err)
	}
}

func TestScopeAndEntrance(t *testing.T) {
	r := newRing(t)
	local, lk := r.issue("n8n", "readonly", 0)
	global, gk, err := r.Issue("phone", "readonly", 0, Global)
	if err != nil || gk.Scope != store.ScopeGlobal {
		t.Fatalf("global key %+v, %v", gk, err)
	}
	for _, c := range []struct {
		name string
		raw  string
		via  Entrance
		want error
	}{
		{"local key, direct", local, Direct, nil},
		{"local key, through Cloud", local, ViaCloud, ErrLocalOnly},
		{"global key, direct", global, Direct, nil},
		{"global key, through Cloud", global, ViaCloud, nil},
	} {
		if _, _, err := r.Authenticate(c.raw, c.via); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", c.name, err, c.want)
		}
	}
	if err := r.SetScope(lk.ID, Global); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Authenticate(local, ViaCloud); err != nil {
		t.Fatalf("after making it global: %v", err)
	}
	if err := r.SetScope(lk.ID, "Local "); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Authenticate(local, ViaCloud); !errors.Is(err, ErrLocalOnly) {
		t.Fatalf("after making it local again: %v", err)
	}
	if err := r.SetScope(lk.ID, "cloud"); !isInvalid(err, "local or global") {
		t.Fatalf("unknown scope: %v", err)
	}
	if err := r.SetScope("nope", Global); !errors.Is(err, ErrUnknown) {
		t.Fatalf("unknown key: %v", err)
	}
}

func TestDisable(t *testing.T) {
	r := newRing(t)
	full, k := r.issue("n8n", "readonly", 0)
	if err := r.Disable(k.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Authenticate(full, Direct); !errors.Is(err, ErrDisabled) {
		t.Fatalf("disabled: %v", err)
	}
	if err := r.Disable(k.ID); err != nil {
		t.Fatalf("disabling twice: %v", err)
	}

	// The replacement of a disabled key starts disabled, with its scope.
	if err := r.SetScope(k.ID, Global); err != nil {
		t.Fatal(err)
	}
	full, k, err := r.Rotate(k.ID)
	if err != nil {
		t.Fatal(err)
	}
	if k.Scope != store.ScopeGlobal || k.DisabledAt == nil {
		t.Fatalf("rotated key %+v", k)
	}
	if _, _, err := r.Authenticate(full, Direct); !errors.Is(err, ErrDisabled) {
		t.Fatalf("rotated disabled key: %v", err)
	}
	if err := r.Enable(k.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.Authenticate(full, ViaCloud); err != nil {
		t.Fatalf("enabled: %v", err)
	}

	if err := r.Revoke(k.ID); err != nil {
		t.Fatal(err)
	}
	if err := r.Enable(k.ID); !isInvalid(err, "was revoked") {
		t.Fatalf("enabling a revoked key: %v", err)
	}
	if err := r.Disable("nope"); !errors.Is(err, ErrUnknown) {
		t.Fatalf("disabling an unknown key: %v", err)
	}
}
