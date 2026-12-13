package chatgpt

import (
	"bufio"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// LoginOptions configure a sign-in.
type LoginOptions struct {
	HostID string
	// Previous is the saved sign-in, if any: signing in again reuses its
	// client id and hints its account.
	Previous *Credential
	// Open tries to open the sign-in page in a browser.
	Open func(url string) bool
	// Say prints a line for the Owner.
	Say func(format string, args ...any)
	// Paste, if set, is read for the address the browser ended on, for a
	// machine whose browser cannot reach this one's 127.0.0.1.
	Paste     io.Reader
	Endpoints Endpoints // zero: OpenAI
	Client    *http.Client
	// Port is the first loopback port to try; 0 means 1455.
	Port int
}

// callback is what the browser brings back to the loopback address.
type callback struct {
	query url.Values
	err   error
}

// Login runs the sign-in: it opens OpenAI's page, waits for the browser to
// come back to 127.0.0.1 (or for the Owner to paste that address), trades
// the code for tokens, checks the ID token, and returns the new sign-in.
// It does not save it.
func Login(ctx context.Context, o LoginOptions) (*Credential, error) {
	ep := o.Endpoints
	if ep.Authorize == "" {
		ep = OpenAI
	}
	client := httpClient(o.Client)
	say := o.Say
	if say == nil {
		say = func(string, ...any) {}
	}
	if o.HostID == "" {
		return nil, errors.New("no host id")
	}

	port := o.Port
	if port == 0 {
		port = defaultPort
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		// Only the port may differ between sign-ins.
		if ln, err = net.Listen("tcp", "127.0.0.1:0"); err != nil {
			return nil, err
		}
	}
	defer ln.Close()
	redirect := fmt.Sprintf("http://127.0.0.1:%d%s", ln.Addr().(*net.TCPAddr).Port, callbackPath)

	verifier, state, nonce := randomString(32), randomString(24), randomString(24)
	sum := sha256.Sum256([]byte(verifier))
	clientID, reauth := newClient, false
	if p := o.Previous; p != nil && p.ClientID != "" {
		clientID, reauth = p.ClientID, true
	}
	q := url.Values{
		"client_id":             {clientID},
		"ext_agent_host_id":     {o.HostID},
		"response_type":         {"code"},
		"redirect_uri":          {redirect},
		"scope":                 {Scopes},
		"resource":              {Resource},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge_method": {"S256"},
		"code_challenge":        {b64(sum[:])},
	}
	if reauth {
		if o.Previous.IDToken != "" {
			q.Set("id_token_hint", o.Previous.IDToken)
		}
		if o.Previous.Email != "" {
			q.Set("login_hint", o.Previous.Email)
		}
	} else {
		q.Set("agent_name_hint", AppName)
	}
	authURL := ep.Authorize + "?" + q.Encode()

	got := make(chan callback, 3)
	srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != callbackPath {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		page := func(msg string) {
			fmt.Fprintf(w, "<!doctype html><title>SubsRelay</title><p style=\"font:16px system-ui;margin:3em\">%s</p>", html.EscapeString(msg))
		}
		// Any page in the Owner's browser can load this address; only the
		// answer to this sign-in may end the wait.
		if !sameState(r.URL.Query().Get("state"), state) {
			w.WriteHeader(http.StatusBadRequest)
			page("This is not the answer to the sign-in SubsRelay is waiting for. You can close this tab.")
			return
		}
		msg := "Signed in. You can close this tab and go back to the terminal."
		if e := r.URL.Query().Get("error"); e != "" {
			msg = "Sign-in did not finish (" + e + "). You can close this tab."
		}
		page(msg)
		select {
		case got <- callback{query: r.URL.Query()}:
		default:
		}
	})}
	go srv.Serve(ln)
	defer srv.Close()

	// pasteDone closes once the paste reader stops reading, so nothing is
	// left reading the terminal after Login returns.
	pasteDone := make(chan struct{})
	if o.Paste != nil {
		go func() {
			defer close(pasteDone)
			sc := bufio.NewScanner(o.Paste)
			for sc.Scan() {
				line := strings.TrimSpace(sc.Text())
				u, err := url.Parse(line)
				if err != nil || u.Query().Get("state") == "" {
					if line == "" {
						return // Enter after a browser sign-in
					}
					say("That is not the address the browser ended on; try again.")
					continue
				}
				if !sameState(u.Query().Get("state"), state) {
					say("That address is from another sign-in; paste the one from this sign-in.")
					continue
				}
				got <- callback{query: u.Query()}
				return
			}
		}()
	} else {
		close(pasteDone)
	}

	opened := o.Open != nil && o.Open(authURL)
	if opened {
		say("Your browser is opening OpenAI's sign-in page. If it does not, open this address:")
	} else {
		say("Open this address in a browser and sign in to ChatGPT:")
	}
	say("  %s", authURL)
	if o.Paste != nil {
		say("If the browser runs on another machine, it ends on a page that cannot load.")
		say("Copy that page's address (it starts with %s) and paste it here.", "http://127.0.0.1")
	}

	var cb callback
	select {
	case cb = <-got:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-pasteDone:
	default:
		say("The browser came back. Press Enter to continue.")
		select {
		case <-pasteDone:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	qs := cb.query
	if e := qs.Get("error"); e != "" {
		if e == "access_denied" {
			return nil, errors.New("sign-in was cancelled")
		}
		return nil, fmt.Errorf("sign-in failed: %s %s", e, qs.Get("error_description"))
	}
	if qs.Get("state") != state {
		return nil, errors.New("the sign-in answer does not belong to this sign-in; try again")
	}
	issued := qs.Get("client_id")
	switch {
	case !reauth && issued == "":
		return nil, errors.New("OpenAI did not register SubsRelay (no client id came back)")
	case !reauth:
		clientID = issued
	case issued != "" && issued != clientID:
		return nil, errors.New("OpenAI answered with another app's client id")
	}

	tok, err := ep.exchange(ctx, client, url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"code":          {qs.Get("code")},
		"code_verifier": {verifier},
		"redirect_uri":  {redirect},
		"resource":      {Resource},
	})
	if err != nil {
		return nil, err
	}
	if tok.IDToken == "" {
		return nil, errors.New("OpenAI sent no ID token")
	}
	claims, err := ep.verifyIDToken(ctx, client, tok.IDToken, clientID, nonce)
	if err != nil {
		return nil, err
	}
	cred := &Credential{
		Email: claims.Email, Issuer: claims.Issuer, Subject: claims.Subject,
		ClientID: clientID, HostID: o.HostID,
		IDToken: tok.IDToken, AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken,
		TokenType: tok.TokenType, ExpiresIn: tok.ExpiresIn, Scopes: tok.scopes(qs.Get("scope")), SavedAt: time.Now().UTC(),
	}
	if len(cred.Scopes) == 0 {
		// RFC 6749 section 5.1: a token answer leaves scope out only when it
		// is exactly the scope requested.
		cred.Scopes = strings.Fields(Scopes)
	}
	if !cred.HasScope(UsageScope) {
		return nil, errors.New("the sign-in did not allow SubsRelay to use your ChatGPT plan; sign in again and allow it")
	}
	if cred.AccessToken == "" || cred.RefreshToken == "" {
		return nil, errors.New("OpenAI sent no access or refresh token")
	}
	return cred, nil
}

// sameState reports whether a callback's state is this sign-in's.
func sameState(got, want string) bool {
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

// tokens is the token endpoint's answer.
type tokens struct {
	AccessToken  string          `json:"access_token"`
	RefreshToken string          `json:"refresh_token"`
	IDToken      string          `json:"id_token"`
	TokenType    string          `json:"token_type"`
	ExpiresIn    int64           `json:"expires_in"`
	Scope        json.RawMessage `json:"scope"`
}

// scopes are the granted scopes: from the answer (a string or a list),
// else from the callback.
func (t tokens) scopes(fallback string) []string {
	var s string
	if json.Unmarshal(t.Scope, &s) == nil && s != "" {
		return strings.Fields(s)
	}
	var list []string
	if json.Unmarshal(t.Scope, &list) == nil && len(list) > 0 {
		return list
	}
	return strings.Fields(fallback)
}

// tokenError is an OAuth error answer.
type tokenError struct {
	Status int
	Code   string `json:"error"`
	Desc   string `json:"error_description"`
}

func (e *tokenError) Error() string {
	if e.Desc != "" {
		return fmt.Sprintf("OpenAI sign-in: %s (%s)", e.Code, e.Desc)
	}
	if e.Code != "" {
		return "OpenAI sign-in: " + e.Code
	}
	return fmt.Sprintf("OpenAI sign-in: HTTP %d", e.Status)
}

func (e Endpoints) exchange(ctx context.Context, c *http.Client, form url.Values) (tokens, error) {
	var t tokens
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.Token, strings.NewReader(form.Encode()))
	if err != nil {
		return t, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.Do(req)
	if err != nil {
		return t, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return t, err
	}
	if resp.StatusCode != http.StatusOK {
		te := &tokenError{Status: resp.StatusCode}
		_ = json.Unmarshal(b, te)
		return t, te
	}
	if err := json.Unmarshal(b, &t); err != nil {
		return t, fmt.Errorf("OpenAI sign-in answer: %w", err)
	}
	return t, nil
}
