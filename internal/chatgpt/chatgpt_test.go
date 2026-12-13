package chatgpt

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zalando/go-keyring"
)

// fakeAuth is OpenAI's sign-in service as far as SubsRelay uses it.
type fakeAuth struct {
	t   *testing.T
	srv *httptest.Server
	key *rsa.PrivateKey

	mu         sync.Mutex
	challenges map[string]string // code -> code_challenge
	nonces     map[string]string // code -> nonce
	clients    map[string]string // code -> client id
	refresh    map[string]bool   // live refresh tokens
	refreshes  atomic.Int32
	revoked    []string
	failNext   string // OAuth error code for the next refresh
	scope      string
	idKey      *rsa.PrivateKey // signs ID tokens; key unless a test swaps it
	expiresIn  int64
	email      string
}

func newFakeAuth(t *testing.T) *fakeAuth {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeAuth{t: t, key: key, idKey: key, challenges: map[string]string{}, nonces: map[string]string{},
		clients: map[string]string{}, refresh: map[string]bool{}, scope: Scopes, expiresIn: 3600, email: "owner@example.test"}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeAuth) endpoints() Endpoints {
	return Endpoints{Issuer: f.srv.URL, Authorize: f.srv.URL + "/authorize", Token: f.srv.URL + "/token",
		Discovery: f.srv.URL + "/.well-known/openid-configuration"}
}

func (f *fakeAuth) serve(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/.well-known/openid-configuration":
		json.NewEncoder(w).Encode(map[string]string{"jwks_uri": f.srv.URL + "/jwks", "revocation_endpoint": f.srv.URL + "/revoke"})
	case "/jwks":
		json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "RSA", "kid": "k1", "alg": "RS256", "n": b64(f.key.N.Bytes()), "e": b64(big.NewInt(int64(f.key.E)).Bytes())}}})
	case "/token":
		r.ParseForm()
		f.token(w, r.PostForm)
	case "/revoke":
		r.ParseForm()
		f.mu.Lock()
		f.revoked = append(f.revoked, r.PostForm.Get("token"))
		f.mu.Unlock()
	default:
		http.NotFound(w, r)
	}
}

func (f *fakeAuth) idToken(clientID, nonce string) string {
	header := b64([]byte(`{"alg":"RS256","kid":"k1","typ":"JWT"}`))
	claims, _ := json.Marshal(map[string]any{"iss": f.srv.URL, "sub": "user-123", "aud": clientID,
		"exp": time.Now().Add(time.Hour).Unix(), "nonce": nonce, "email": f.email})
	signed := header + "." + b64(claims)
	h := sha256.Sum256([]byte(signed))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, f.idKey, crypto.SHA256, h[:])
	return signed + "." + b64(sig)
}

func (f *fakeAuth) token(w http.ResponseWriter, form url.Values) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fail := func(code string) {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(map[string]string{"error": code})
	}
	if form.Get("resource") != Resource {
		fail("invalid_target")
		return
	}
	var clientID, nonce string
	switch form.Get("grant_type") {
	case "authorization_code":
		code := form.Get("code")
		sum := sha256.Sum256([]byte(form.Get("code_verifier")))
		if f.challenges[code] == "" || b64(sum[:]) != f.challenges[code] || form.Get("client_id") != f.clients[code] {
			fail("invalid_grant")
			return
		}
		clientID, nonce = f.clients[code], f.nonces[code]
		delete(f.challenges, code)
	case "refresh_token":
		f.refreshes.Add(1)
		if f.failNext != "" {
			code := f.failNext
			f.failNext = ""
			if code == "server" {
				http.Error(w, "down", http.StatusServiceUnavailable)
				return
			}
			fail(code)
			return
		}
		rt := form.Get("refresh_token")
		if !f.refresh[rt] {
			fail("refresh_token_reused")
			return
		}
		delete(f.refresh, rt) // rotation
		clientID = form.Get("client_id")
	default:
		fail("unsupported_grant_type")
		return
	}
	rt := "rt-" + randomString(8)
	f.refresh[rt] = true
	json.NewEncoder(w).Encode(map[string]any{"access_token": "at-" + randomString(8), "refresh_token": rt,
		"id_token": f.idToken(clientID, nonce), "token_type": "Bearer", "expires_in": f.expiresIn, "scope": f.scope})
}

// browser plays the Owner's browser: it checks the sign-in page's address
// and comes back to the loopback address the way OpenAI does.
func (f *fakeAuth) browser(t *testing.T, check func(q url.Values), answer func(q url.Values) url.Values) func(string) bool {
	return func(authURL string) bool {
		u, err := url.Parse(authURL)
		if err != nil || !strings.HasPrefix(authURL, f.srv.URL+"/authorize?") {
			t.Errorf("sign-in address %q", authURL)
			return false
		}
		q := u.Query()
		if check != nil {
			check(q)
		}
		code := "code-" + randomString(6)
		clientID := q.Get("client_id")
		issued := ""
		if clientID == newClient {
			clientID, issued = "oaiapp_test", "oaiapp_test"
		}
		f.mu.Lock()
		f.challenges[code], f.nonces[code], f.clients[code] = q.Get("code_challenge"), q.Get("nonce"), clientID
		f.mu.Unlock()
		back := url.Values{"code": {code}, "state": {q.Get("state")}, "scope": {Scopes}}
		if issued != "" {
			back.Set("client_id", issued)
		}
		if answer != nil {
			back = answer(back)
		}
		go func() {
			resp, err := http.Get(q.Get("redirect_uri") + "?" + back.Encode())
			if err == nil {
				io.Copy(io.Discard, resp.Body)
				resp.Body.Close()
			}
		}()
		return true
	}
}

func login(t *testing.T, f *fakeAuth, o LoginOptions) (*Credential, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	o.Endpoints, o.HostID, o.Port = f.endpoints(), "urn:uuid:00000000-0000-4000-8000-000000000000", 1 // port 1 is usually refused, which tries the fallback
	return Login(ctx, o)
}

func TestFirstSignIn(t *testing.T) {
	f := newFakeAuth(t)
	var said []string
	cred, err := login(t, f, LoginOptions{
		Say: func(format string, args ...any) { said = append(said, fmt.Sprintf(format, args...)) },
		Open: f.browser(t, func(q url.Values) {
			want := map[string]string{"client_id": newClient, "agent_name_hint": AppName, "response_type": "code",
				"scope": Scopes, "resource": Resource, "code_challenge_method": "S256",
				"ext_agent_host_id": "urn:uuid:00000000-0000-4000-8000-000000000000"}
			for k, v := range want {
				if q.Get(k) != v {
					t.Errorf("%s = %q, want %q", k, q.Get(k), v)
				}
			}
			if !strings.HasPrefix(q.Get("redirect_uri"), "http://127.0.0.1:") || !strings.HasSuffix(q.Get("redirect_uri"), "/auth/callback") {
				t.Errorf("redirect_uri %q", q.Get("redirect_uri"))
			}
			if q.Get("id_token_hint") != "" || q.Get("state") == "" || q.Get("nonce") == "" || len(q.Get("code_challenge")) != 43 {
				t.Errorf("query %v", q)
			}
		}, nil),
	})
	if err != nil {
		t.Fatal(err)
	}
	if cred.ClientID != "oaiapp_test" || cred.Subject != "user-123" || cred.Email != "owner@example.test" ||
		cred.Issuer != f.srv.URL || !cred.HasScope(UsageScope) || !cred.SignedIn() || cred.ExpiresIn != 3600 {
		t.Fatalf("credential %+v", cred)
	}
	if !strings.Contains(strings.Join(said, "\n"), "browser is opening") {
		t.Errorf("said %q", said)
	}
}

func TestSignInAgain(t *testing.T) {
	f := newFakeAuth(t)
	prev := &Credential{ClientID: "oaiapp_test", IDToken: "old.id.token", Email: "owner@example.test"}
	cred, err := login(t, f, LoginOptions{Previous: prev, Open: f.browser(t, func(q url.Values) {
		if q.Get("client_id") != "oaiapp_test" || q.Get("agent_name_hint") != "" ||
			q.Get("id_token_hint") != "old.id.token" || q.Get("login_hint") != "owner@example.test" {
			t.Errorf("reauthorization query %v", q)
		}
	}, nil)})
	if err != nil || cred.ClientID != "oaiapp_test" {
		t.Fatalf("%+v %v", cred, err)
	}
}

func TestSignInRefusals(t *testing.T) {
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	for _, c := range []struct {
		name   string
		prev   *Credential
		setup  func(f *fakeAuth)
		answer func(q url.Values) url.Values
		want   string
	}{
		{name: "cancelled", answer: func(url.Values) url.Values { return url.Values{"error": {"access_denied"}} }, want: "cancelled"},
		{name: "other state", answer: func(q url.Values) url.Values { q.Set("state", "x"); return q }, want: "does not belong"},
		{name: "no client id", answer: func(q url.Values) url.Values { q.Del("client_id"); return q }, want: "did not register"},
		{name: "another client id", prev: &Credential{ClientID: "oaiapp_test"},
			answer: func(q url.Values) url.Values { q.Set("client_id", "oaiapp_other"); return q }, want: "another app"},
		{name: "code spent", answer: func(q url.Values) url.Values { q.Set("code", "nope"); return q }, want: "invalid_grant"},
		{name: "forged ID token", setup: func(f *fakeAuth) { f.idKey = other }, want: "signature"},
		{name: "plan use not allowed", setup: func(f *fakeAuth) { f.scope = "openid profile email offline_access" }, want: "did not allow"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeAuth(t)
			if c.setup != nil {
				c.setup(f)
			}
			_, err := login(t, f, LoginOptions{Previous: c.prev, Open: f.browser(t, nil, c.answer)})
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("err = %v, want %q", err, c.want)
			}
		})
	}
}

func TestSignInByPastingTheAddress(t *testing.T) {
	f := newFakeAuth(t)
	pr, pw := io.Pipe()
	var authURL string
	opened := make(chan struct{})
	go func() {
		<-opened
		u, _ := url.Parse(authURL)
		q := u.Query()
		code := "code-paste"
		f.mu.Lock()
		f.challenges[code], f.nonces[code], f.clients[code] = q.Get("code_challenge"), q.Get("nonce"), "oaiapp_test"
		f.mu.Unlock()
		back := url.Values{"code": {code}, "state": {q.Get("state")}, "client_id": {"oaiapp_test"}}
		fmt.Fprintln(pw, "not an address")
		fmt.Fprintln(pw, "http://127.0.0.1:1455/auth/callback?"+back.Encode())
	}()
	cred, err := login(t, f, LoginOptions{Paste: pr, Open: func(u string) bool {
		authURL = u
		close(opened)
		return false // no browser here
	}})
	if err != nil || cred.ClientID != "oaiapp_test" {
		t.Fatalf("%+v %v", cred, err)
	}
}

// fakeKeyring is a keyring in memory.
type fakeKeyring struct {
	mu   sync.Mutex
	m    map[string]string
	fail bool
}

func (k *fakeKeyring) Get(s, u string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	v, ok := k.m[s+"/"+u]
	if !ok {
		return "", keyring.ErrNotFound
	}
	return v, nil
}

func (k *fakeKeyring) Set(s, u, v string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.fail {
		return errors.New("no keyring here")
	}
	k.m[s+"/"+u] = v
	return nil
}

func (k *fakeKeyring) Delete(s, u string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	if _, ok := k.m[s+"/"+u]; !ok {
		return keyring.ErrNotFound
	}
	delete(k.m, s+"/"+u)
	return nil
}

func TestStore(t *testing.T) {
	cred := &Credential{ClientID: "oaiapp_test", HostID: "urn:uuid:x", AccessToken: "at", RefreshToken: "rt-secret",
		ExpiresIn: 3600, SavedAt: time.Now().UTC()}
	t.Run("keyring", func(t *testing.T) {
		kr := &fakeKeyring{m: map[string]string{}}
		s := &Store{Dir: t.TempDir(), Keyring: kr}
		c := *cred
		if err := s.Save(&c); err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(s.path())
		if strings.Contains(string(b), "rt-secret") || !c.InKeyring || c.RefreshToken != "rt-secret" {
			t.Fatalf("file %s, in keyring %v", b, c.InKeyring)
		}
		got, err := s.Load()
		if err != nil || got.RefreshToken != "rt-secret" || got.AccessToken != "at" {
			t.Fatalf("load %+v %v", got, err)
		}
		if err := s.Delete(); err != nil || len(kr.m) != 0 {
			t.Fatalf("delete: %v, keyring %v", err, kr.m)
		}
		if got, err := s.Load(); got != nil || err != nil {
			t.Fatalf("after delete %+v %v", got, err)
		}
	})
	t.Run("no keyring", func(t *testing.T) {
		s := &Store{Dir: t.TempDir(), Keyring: &fakeKeyring{m: map[string]string{}, fail: true}}
		c := *cred
		if err := s.Save(&c); err != nil {
			t.Fatal(err)
		}
		fi, _ := os.Stat(s.path())
		b, _ := os.ReadFile(s.path())
		// Windows has no Unix modes; the data folder's own ACL covers it there.
		if c.InKeyring || !strings.Contains(string(b), "rt-secret") || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
			t.Fatalf("file %s mode %v", b, fi.Mode())
		}
		if got, _ := s.Load(); got.RefreshToken != "rt-secret" {
			t.Fatalf("load %+v", got)
		}
	})
}

func TestHostID(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "chatgpt")
	a, err := HostID(dir)
	if err != nil || !strings.HasPrefix(a, "urn:uuid:") || len(a) != len("urn:uuid:")+36 || a[len("urn:uuid:")+14] != '4' {
		t.Fatalf("%q %v", a, err)
	}
	if b, _ := HostID(dir); b != a {
		t.Fatalf("host id changed: %q then %q", a, b)
	}
}

// signedIn saves a sign-in from the fake and returns a session on it.
func signedIn(t *testing.T, f *fakeAuth) (*Session, *Store) {
	t.Helper()
	cred, err := login(t, f, LoginOptions{Open: f.browser(t, nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	st := &Store{Dir: t.TempDir(), Keyring: &fakeKeyring{m: map[string]string{}}}
	if err := st.Save(cred); err != nil {
		t.Fatal(err)
	}
	return &Session{Store: st, Endpoints: f.endpoints()}, st
}

func TestSessionRefreshes(t *testing.T) {
	ctx := context.Background()
	f := newFakeAuth(t)
	s, st := signedIn(t, f)
	first, err := s.Token(ctx)
	if err != nil || f.refreshes.Load() != 0 {
		t.Fatalf("%q %v, %d refreshes", first, err, f.refreshes.Load())
	}

	// Close to expiry, many requests at once refresh once.
	s.mu.Lock()
	s.cred.SavedAt = time.Now().Add(-59 * time.Minute)
	s.mu.Unlock()
	var wg sync.WaitGroup
	tokens := make([]string, 8)
	for i := range tokens {
		wg.Add(1)
		go func() {
			defer wg.Done()
			tokens[i], _ = s.Token(ctx)
		}()
	}
	wg.Wait()
	if f.refreshes.Load() != 1 || tokens[0] == first || tokens[0] != tokens[7] {
		t.Fatalf("%d refreshes, tokens %v", f.refreshes.Load(), tokens)
	}
	// The rotated refresh token was saved.
	saved, _ := st.Load()
	if saved.AccessToken != tokens[0] || !f.refresh[saved.RefreshToken] {
		t.Fatalf("saved %+v", saved)
	}

	// A refused token is refreshed once, however many requests saw it refused.
	if err := s.Refresh(ctx, tokens[0]); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(ctx, tokens[0]); err != nil || f.refreshes.Load() != 2 {
		t.Fatalf("%v, %d refreshes", err, f.refreshes.Load())
	}

	// A temporary failure keeps the sign-in.
	f.failNext = "server"
	if err := s.Refresh(ctx, s.cred.AccessToken); err == nil || errors.Is(err, ErrSignedOut) {
		t.Fatalf("temporary failure: %v", err)
	}
	if c, _ := s.Credential(); !c.SignedIn() {
		t.Fatal("a temporary failure signed out")
	}

	// A revoked grant signs out but keeps the account for signing in again.
	f.failNext = "invalid_grant"
	if err := s.Refresh(ctx, s.cred.AccessToken); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("revoked: %v", err)
	}
	if _, err := s.Token(ctx); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("token after revoke: %v", err)
	}
	saved, _ = st.Load()
	if saved.SignedIn() || saved.ClientID != "oaiapp_test" || saved.Email == "" {
		t.Fatalf("saved after revoke %+v", saved)
	}
}

func TestSessionSeesNewSignIn(t *testing.T) {
	ctx := context.Background()
	f := newFakeAuth(t)
	s, st := signedIn(t, f)
	before, _ := s.Token(ctx)
	time.Sleep(10 * time.Millisecond) // a visibly newer file
	cred, err := login(t, f, LoginOptions{Open: f.browser(t, nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Save(cred); err != nil {
		t.Fatal(err)
	}
	if after, _ := s.Token(ctx); after == before || after != cred.AccessToken {
		t.Fatalf("still on the old sign-in: %q", after)
	}
}

func TestSignOut(t *testing.T) {
	f := newFakeAuth(t)
	s, st := signedIn(t, f)
	c, _ := s.Credential()
	if err := s.SignOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.revoked) != 1 || f.revoked[0] != c.RefreshToken {
		t.Fatalf("revoked %v", f.revoked)
	}
	if got, _ := st.Load(); got != nil {
		t.Fatal("sign-in still saved")
	}
	if _, err := s.Token(context.Background()); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("token after sign-out: %v", err)
	}
}
