package server

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/lab47x/agenticid/internal/account"
	"github.com/lab47x/agenticid/internal/checkin"
	"github.com/lab47x/agenticid/internal/config"
)

// TestRunsNeedALinkedMachine checks that with a build that trusts a machine
// service key, a Run needs a linked Machine and nothing more: Free has no run
// allowance, so only the key's own limits refuse Runs after that.
func TestRunsNeedALinkedMachine(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	t.Setenv("AGID_ACCOUNT_KEYS", base64.StdEncoding.EncodeToString(pub))
	e := newEnv(t, func(c *config.Config) {
		p := c.Profiles["readonly"]
		p.RunsPerHour = 3
		c.Profiles["readonly"] = p
	})
	dir := filepath.Join(e.dir, "account")
	acct, err := account.Open(dir, "test")
	if err != nil {
		t.Fatal(err)
	}
	e.srv.Account = acct
	chat := map[string]any{"model": "claude-code", "messages": msgs("user", "hi")}
	call := func() (int, string) {
		r := e.do("POST", "/v1/chat/completions", e.key, chat, nil)
		b, _ := io.ReadAll(r.Body)
		r.Body.Close()
		for _, h := range []string{"X-Agid-Runs-Left", "X-Agid-Plan-Warning"} {
			if r.Header.Get(h) != "" {
				t.Errorf("response has %s", h)
			}
		}
		return r.StatusCode, string(b)
	}

	code, body := call()
	if code != 403 || !strings.Contains(body, "account_required") || !strings.Contains(body, "agid link") {
		t.Fatalf("unlinked machine: %d %s", code, body)
	}
	if len(e.claude.reqs) != 0 {
		t.Fatal("an unlinked machine ran a request")
	}

	// Link it, as `agid link` leaves the file, on Free.
	signed, _ := checkin.Sign(priv, checkin.Statement{Version: 1, Machine: "m-1", Account: "abu-4821", Plan: checkin.Free,
		Issued: time.Now().UTC(), CheckinIn: 21600})
	b, _ := json.Marshal(map[string]any{"service": "https://machines.example", "machine": "m-1", "token": "agid_mt_x",
		"plan": signed})
	os.MkdirAll(dir, 0o700)
	if err := os.WriteFile(filepath.Join(dir, "machine.json"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 3; i++ {
		if code, body := call(); code != 200 {
			t.Fatalf("run %d: %d %s", i, code, body)
		}
	}
	// The key's hourly limit (3) still applies.
	if code, body := call(); code != 429 || !strings.Contains(body, "rate_limit_exceeded") {
		t.Fatalf("over the key's hourly limit: %d %s", code, body)
	}
}
