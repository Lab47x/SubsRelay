package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/proc"
)

// Model discovery is only for pickers. It never starts a turn or changes
// routing, and a broken CLI must not hide other providers or configured IDs.
type modelLister interface {
	listModels(context.Context) []string
}

type catalog struct {
	mu   sync.Mutex
	next time.Time
	ids  []string
}

func (c *catalog) get(l modelLister) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if time.Now().Before(c.next) {
		return c.ids
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if ids := l.listModels(ctx); len(ids) > 0 {
		c.ids = ids
		c.next = time.Now().Add(5 * time.Minute)
	} else {
		c.next = time.Now().Add(30 * time.Second)
	}
	return c.ids
}

// Query independent CLIs in parallel. An explicit list replaces discovery.
// Existing Claude configs contain the three built-in aliases by default.
func (r *Registry) cliModels() []Model {
	providers := []struct {
		name       string
		configured []string
		cache      *catalog
	}{
		{NameClaude, r.cfg.Claude.Models, &r.claudeModels},
		{NameCodex, r.cfg.Codex.Models, &r.codexModels},
		{NameAntigravity, r.cfg.Antigravity.Models, &r.agyModels},
	}
	lists := make([][]Model, len(providers))
	var wg sync.WaitGroup
	for i, p := range providers {
		agent := r.Agent(p.name)
		if agent == nil {
			continue
		}
		wg.Go(func() {
			ids := slices.Clone(p.configured)
			if len(ids) == 0 || (p.name == NameClaude && slices.Equal(ids, []string{"opus", "sonnet", "haiku"})) {
				if l, ok := agent.(modelLister); ok {
					ids = append(ids, p.cache.get(l)...)
				}
			}
			lists[i] = []Model{{p.name, p.name, ""}}
			seen := map[string]bool{}
			for _, id := range ids {
				id = strings.TrimSpace(id)
				if id == "" || seen[id] {
					continue
				}
				seen[id] = true
				lists[i] = append(lists[i], Model{p.name + "/" + id, p.name, id})
			}
		})
	}
	wg.Wait()
	return slices.Concat(lists...)
}

func (c *Codex) listModels(ctx context.Context) []string {
	bin, _ := c.program()
	if bin == "" {
		return nil
	}
	env, err := c.env()
	if err != nil {
		return nil
	}
	cmd := proc.Prepare(exec.CommandContext(ctx, bin, "app-server"))
	cmd.Env, cmd.Dir = env, c.SettingsDir
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil
	}
	if cmd.Start() != nil {
		return nil
	}
	defer func() { in.Close(); _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	rpc := newAppServer(in, out, func(string, json.RawMessage) {}, func(string, json.RawMessage) (any, error) {
		return nil, errors.New("model discovery cannot approve requests")
	})
	if _, err := rpc.call(ctx, "initialize", map[string]any{"clientInfo": map[string]string{"name": "agid", "version": "1"}}); err != nil {
		return nil
	}
	rpc.notify("initialized", nil)
	return codexCatalog(ctx, rpc.call)
}

func codexCatalog(ctx context.Context, call func(context.Context, string, any) (json.RawMessage, error)) []string {
	params := map[string]any{"limit": 100, "includeHidden": false}
	seen := map[string]bool{}
	var ids []string
	for len(seen) < 100 {
		raw, err := call(ctx, "model/list", params)
		var page struct {
			Data []struct {
				ID, Model string
				Hidden    bool
			}
			NextCursor string
		}
		if err != nil || json.Unmarshal(raw, &page) != nil {
			return nil
		}
		for _, m := range page.Data {
			if m.Hidden {
				continue
			}
			id := m.Model
			if id == "" {
				id = m.ID
			}
			if id != "" {
				ids = append(ids, id)
			}
		}
		if page.NextCursor == "" || seen[page.NextCursor] {
			break
		}
		seen[page.NextCursor] = true
		params["cursor"] = page.NextCursor
	}
	return ids
}

// Claude Code reports the model picker in its SDK initialization reply.
// Send no user message and do not load the project's MCP servers.
func (c *Claude) listModels(ctx context.Context) []string {
	bin, _ := c.program()
	if bin == "" {
		return nil
	}
	env, err := c.env()
	if err != nil {
		return nil
	}
	cmd := proc.Prepare(exec.CommandContext(ctx, bin, "-p", "--verbose", "--input-format", "stream-json", "--output-format", "stream-json", "--restricted", "--strict-mcp-config"))
	cmd.Dir, cmd.Env = c.SettingsDir, env
	cmd.Stdin = strings.NewReader(`{"type":"control_request","request_id":"catalog","request":{"subtype":"initialize"}}` + "\n")
	out, err := cmd.StdoutPipe()
	if err != nil || cmd.Start() != nil {
		return nil
	}
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	sc := bufio.NewScanner(out)
	sc.Buffer(nil, 2<<20)
	for sc.Scan() {
		var msg struct {
			Type     string
			Response struct {
				ID       string `json:"request_id"`
				Response struct {
					Models []struct{ Value, ResolvedModel string }
				}
			}
		}
		if json.Unmarshal(sc.Bytes(), &msg) != nil || msg.Type != "control_response" || msg.Response.ID != "catalog" {
			continue
		}
		var ids []string
		for _, m := range msg.Response.Response.Models {
			if m.Value != "" && m.Value != "default" {
				ids = append(ids, m.Value)
			}
			if m.ResolvedModel != "" {
				ids = append(ids, m.ResolvedModel)
			}
		}
		return ids
	}
	return nil
}

func (a *Antigravity) listModels(ctx context.Context) []string {
	if a.goos() == "darwin" {
		return nil
	}
	bin, _ := a.program()
	if bin == "" {
		return nil
	}
	env, err := a.prepare()
	if err != nil {
		return nil
	}
	if ok, _ := antigravitySignedIn(ctx, bin, env); !ok {
		return nil
	}
	cmd := proc.Prepare(exec.CommandContext(ctx, bin, "models"))
	cmd.Dir, cmd.Env = a.workspace(), append(env, "NO_COLOR=1")
	cmd.WaitDelay = time.Second
	b, err := cmd.Output()
	if err != nil {
		return nil
	}
	return agyModels(string(b))
}

// agy models is a human-readable listing. Ignore headings and descriptions.
var agyID = regexp.MustCompile(`^[a-z0-9]+([.-][a-z0-9]+)+$`)

func agyModels(text string) []string {
	var ids []string
	for line := range strings.SplitSeq(text, "\n") {
		fields := strings.Fields(strings.TrimLeft(line, " \t-*•│"))
		if len(fields) == 0 {
			continue
		}
		id := strings.Trim(fields[0], "`|│")
		if agyID.MatchString(id) {
			ids = append(ids, id)
		}
	}
	return ids
}
