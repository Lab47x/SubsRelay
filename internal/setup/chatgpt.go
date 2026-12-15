package setup

import (
	"context"
	"fmt"
	"os"

	"github.com/charmbracelet/huh"

	"github.com/lab47x/agenticid/internal/chatgpt"
	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
)

// chatgptLogin runs the sign-in at chatgptEndpoints; tests replace them.
var (
	chatgptLogin                       = chatgpt.Login
	chatgptEndpoints chatgpt.Endpoints = chatgpt.OpenAI
)

// chatgptCheck checks the saved Sign in with ChatGPT and the account's
// models; tests replace it.
var chatgptCheck = func(ctx context.Context, cfg *config.Config) provider.Readiness {
	gpt := &provider.ChatGPT{Session: provider.ChatGPTSession(config.Home()), BaseURL: chatgpt.Resource, Models: cfg.ChatGPT.Models}
	return gpt.Check(ctx)
}

// setupChatGPT keeps a working saved sign-in or, if the Owner agrees, runs a
// new one.
func (w *Wizard) setupChatGPT() outcome {
	fmt.Println()
	say(bold.Render("ChatGPT"))
	say(dim.Render("Your programs use your ChatGPT plan (Plus or Pro) as chatgpt/<model>, with their own tools. You can cap SubsRelay's weekly share at chatgpt.com/settings/usage."))
	if c := chatgptSaved(config.Home()); c != nil && c.ClientID != "" {
		st := chatgptCheck(w.ctx, w.cfg)
		if st.SignedIn {
			say("  %s %s", okS, st.Detail)
			return on
		}
		say("  %s %s", badS, st.Detail)
	}
	hint := "Your browser will open OpenAI's sign-in page."
	if Headless() {
		hint = "No browser here: open the address it prints on any device, sign in, and paste back the address your browser ends on."
	}
	switch choose("Sign in with ChatGPT for SubsRelay now?", hint, "",
		huh.NewOption("Sign in now", "yes"), huh.NewOption("Not now", "no")) {
	case goBack:
		return back
	case "yes":
	default:
		say("  %s ChatGPT is not signed in for SubsRelay, so it stays off. Run `agid login chatgpt` later.", badS)
		return off
	}
	cred, err := SignInChatGPT(w.ctx, config.Home(), Headless())
	if err != nil {
		say("  %s %v", badS, err)
		say("    try again later with `agid login chatgpt`")
		return off
	}
	st := chatgptCheck(w.ctx, w.cfg)
	say("  %s signed in as %s; %s", okS, cred.Email, dim.Render(st.Detail))
	return on
}

// SignInChatGPT runs Sign in with ChatGPT for SubsRelay and saves the
// sign-in, refresh token included, in the data folder dataDir. On a machine
// without a browser (headless), the Owner can paste the address the browser
// ended on.
func SignInChatGPT(ctx context.Context, dataDir string, headless bool) (*chatgpt.Credential, error) {
	dir := chatgpt.Dir(dataDir)
	host, err := chatgpt.HostID(dir)
	if err != nil {
		return nil, err
	}
	store := &chatgpt.Store{Dir: dir}
	prev, _ := store.Load() // an unreadable record just means a first sign-in
	opts := chatgpt.LoginOptions{HostID: host, Previous: prev, Open: OpenBrowser, Say: say, Endpoints: chatgptEndpoints}
	if headless {
		opts.Paste = os.Stdin
	}
	cred, err := chatgptLogin(ctx, opts)
	if err != nil {
		return nil, err
	}
	if err := store.Save(cred); err != nil {
		return nil, err
	}
	return cred, nil
}

// SignOutChatGPT ends the saved sign-in: it asks OpenAI to revoke the
// refresh token and removes the record.
func SignOutChatGPT(ctx context.Context, dataDir string) error {
	s := &chatgpt.Session{Store: &chatgpt.Store{Dir: chatgpt.Dir(dataDir)}, Endpoints: chatgptEndpoints}
	return s.SignOut(ctx)
}

// chatgptSaved is the saved sign-in, or nil.
func chatgptSaved(dataDir string) *chatgpt.Credential {
	c, _ := (&chatgpt.Store{Dir: chatgpt.Dir(dataDir)}).Load()
	return c
}
