package setup

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/chatgpt"
	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
)

// fakeChatGPTLogin replaces the browser sign-in with one that hands back a
// sign-in for the client OpenAI "registered", and records what it was given.
func fakeChatGPTLogin(t *testing.T) *[]chatgpt.LoginOptions {
	var seen []chatgpt.LoginOptions
	oldLogin, oldKeyring := chatgptLogin, chatgptKeyring
	chatgptKeyring = nil
	chatgptLogin = func(ctx context.Context, o chatgpt.LoginOptions) (*chatgpt.Credential, error) {
		seen = append(seen, o)
		if o.HostID == "" {
			return nil, errors.New("no host id")
		}
		return &chatgpt.Credential{Email: "owner@example.com", Subject: "user-1", ClientID: "oaiapp_1", HostID: o.HostID,
			AccessToken: "at", RefreshToken: "rt", ExpiresIn: 3600, SavedAt: time.Now().UTC()}, nil
	}
	t.Cleanup(func() { chatgptLogin, chatgptKeyring = oldLogin, oldKeyring })
	return &seen
}

func TestSignInChatGPTSavesAndReuses(t *testing.T) {
	home := filepath.Join(t.TempDir(), ".agenticid")
	seen := fakeChatGPTLogin(t)
	cred, err := SignInChatGPT(context.Background(), home, true)
	if err != nil {
		t.Fatal(err)
	}
	if cred.Email != "owner@example.com" || cred.InKeyring {
		t.Fatalf("cred = %+v", cred)
	}
	first := (*seen)[0]
	if first.Previous != nil || first.Paste == nil || !strings.HasPrefix(first.HostID, "urn:uuid:") {
		t.Fatalf("first sign-in options: previous %v, paste %v, host %q", first.Previous, first.Paste, first.HostID)
	}
	fi, err := os.Stat(filepath.Join(home, "chatgpt", "credential.json"))
	if err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600) {
		t.Fatalf("saved record: %v %v", fi, err)
	}
	saved := chatgptSaved(home)
	if saved == nil || saved.RefreshToken != "rt" || saved.ClientID != "oaiapp_1" {
		t.Fatalf("saved %+v", saved)
	}

	// Signing in again names the saved client and account, and keeps the
	// host id; a machine with a browser gets no paste prompt.
	if _, err := SignInChatGPT(context.Background(), home, false); err != nil {
		t.Fatal(err)
	}
	again := (*seen)[1]
	if again.Previous == nil || again.Previous.ClientID != "oaiapp_1" || again.HostID != first.HostID || again.Paste != nil {
		t.Fatalf("second sign-in options: %+v", again)
	}

	var revoked []string
	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			fmt.Fprintf(w, `{"issuer":"x","jwks_uri":"http://%s/jwks","revocation_endpoint":"http://%s/revoke"}`, r.Host, r.Host)
		case "/revoke":
			r.ParseForm()
			revoked = append(revoked, r.Form.Get("token")+" "+r.Form.Get("client_id"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer auth.Close()
	old := chatgptEndpoints
	chatgptEndpoints = chatgpt.Endpoints{Token: auth.URL + "/token", Discovery: auth.URL + "/.well-known/openid-configuration"}
	defer func() { chatgptEndpoints = old }()
	if err := SignOutChatGPT(context.Background(), home); err != nil {
		t.Fatal(err)
	}
	if chatgptSaved(home) != nil || len(revoked) != 1 || revoked[0] != "rt oaiapp_1" {
		t.Fatalf("after sign-out: saved %v, revoked %v", chatgptSaved(home), revoked)
	}
}

func TestNonInteractiveChatGPT(t *testing.T) {
	home := t.TempDir()
	t.Setenv("AGID_HOME", filepath.Join(home, ".agenticid"))
	t.Setenv("AGID_WORKSPACE", filepath.Join(home, "ws"))
	t.Setenv("AGID_INSTALL", "")
	t.Setenv("AGID_PROVIDERS", "chatgpt")
	t.Setenv("AGID_SOURCES", "")
	oldFind, oldCheck := findSources, chatgptCheck
	findSources = func(context.Context) []provider.FoundSource { return nil }
	t.Cleanup(func() { findSources, chatgptCheck = oldFind, oldCheck })

	// Not signed in: setup cannot sign in without a browser, so it says how.
	chatgptCheck = func(context.Context, *config.Config) provider.Readiness {
		return provider.Readiness{Name: provider.NameChatGPT, Detail: "not signed in: run `agid login chatgpt`"}
	}
	w := &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err == nil || !strings.Contains(err.Error(), "agid login chatgpt") {
		t.Fatalf("err = %v, want a hint to sign in", err)
	}

	chatgptCheck = func(context.Context, *config.Config) provider.Readiness {
		return provider.Readiness{Name: provider.NameChatGPT, SignedIn: true, Ready: true, Detail: "signed in as owner@example.com, 3 models"}
	}
	w = &Wizard{ctx: context.Background(), cfg: config.Default(), sec: &config.Secrets{}}
	if err := w.runNonInteractive(); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.ChatGPT.Enabled || strings.Join(cfg.EnabledProviders(), ",") != "chatgpt" {
		t.Fatalf("providers %v", cfg.EnabledProviders())
	}
}
