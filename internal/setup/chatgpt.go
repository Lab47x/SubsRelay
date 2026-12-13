package setup

import (
	"context"
	"fmt"
	"os"

	"github.com/lab47x/agenticid/internal/chatgpt"
	"github.com/lab47x/agenticid/internal/config"
	"github.com/lab47x/agenticid/internal/provider"
)

// chatgptLogin runs the sign-in and chatgptKeyring keeps its refresh
// token; tests replace them.
var (
	chatgptLogin                       = chatgpt.Login
	chatgptKeyring   chatgpt.Keyring   = chatgpt.SystemKeyring{}
	chatgptEndpoints chatgpt.Endpoints = chatgpt.OpenAI
)

// chatgptCheck checks the saved Sign in with ChatGPT and the account's
// models; tests replace it.
var chatgptCheck = func(ctx context.Context, cfg *config.Config) provider.Readiness {
	gpt := &provider.ChatGPT{Session: provider.ChatGPTSession(config.Home()), BaseURL: chatgpt.Resource, Models: cfg.ChatGPT.Models}
	return gpt.Check(ctx)
}

// setupChatGPT keeps a working saved sign-in or runs a new one. It reports
// whether ChatGPT can be turned on.
func (w *Wizard) setupChatGPT() bool {
	fmt.Println()
	say(bold.Render("ChatGPT"))
	say(dim.Render("Your programs use your ChatGPT plan (Plus or Pro) as chatgpt/<model>, with their own tools. You can cap SubsRelay's weekly share at chatgpt.com/settings/usage."))
	if c := chatgptSaved(config.Home()); c != nil && c.ClientID != "" {
		st := chatgptCheck(w.ctx, w.cfg)
		if st.SignedIn {
			say("  %s %s", okS, st.Detail)
			return true
		}
		say("  %s %s", badS, st.Detail)
	}
	cred, err := SignInChatGPT(w.ctx, config.Home(), Headless())
	if err != nil {
		say("  %s %v", badS, err)
		say("    try again later with `agid login chatgpt`")
		return false
	}
	st := chatgptCheck(w.ctx, w.cfg)
	say("  %s signed in as %s; %s", okS, cred.Email, dim.Render(st.Detail))
	return true
}

// SignInChatGPT runs Sign in with ChatGPT for SubsRelay and saves the
// sign-in in the data folder dataDir: the refresh token goes to the system
// keyring when there is one. On a machine without a browser (headless), the
// Owner can paste the address the browser ended on.
func SignInChatGPT(ctx context.Context, dataDir string, headless bool) (*chatgpt.Credential, error) {
	dir := chatgpt.Dir(dataDir)
	host, err := chatgpt.HostID(dir)
	if err != nil {
		return nil, err
	}
	store := &chatgpt.Store{Dir: dir, Keyring: chatgptKeyring}
	prev, err := store.Load()
	if err != nil {
		// The keyring cannot be read; the record still names the client
		// and the account, which is all signing in again needs.
		prev, _ = (&chatgpt.Store{Dir: dir}).Load()
	}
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
// refresh token and removes the record and the keyring entry.
func SignOutChatGPT(ctx context.Context, dataDir string) error {
	s := &chatgpt.Session{Store: &chatgpt.Store{Dir: chatgpt.Dir(dataDir), Keyring: chatgptKeyring}, Endpoints: chatgptEndpoints}
	return s.SignOut(ctx)
}

// chatgptSaved is the saved sign-in, read without the keyring, or nil.
func chatgptSaved(dataDir string) *chatgpt.Credential {
	c, _ := (&chatgpt.Store{Dir: chatgpt.Dir(dataDir)}).Load()
	return c
}
