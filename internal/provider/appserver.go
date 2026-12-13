package provider

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"sync"
)

// appServer is a JSON-RPC connection to `codex app-server` over its stdin
// and stdout: one JSON message per line.
type appServer struct {
	w   io.Writer
	wmu sync.Mutex

	mu      sync.Mutex
	nextID  int
	pending map[string]chan rpcReply

	// onNotify gets each notification; onRequest answers each request the
	// server sends (it may block: each runs on its own goroutine).
	onNotify  func(method string, params json.RawMessage)
	onRequest func(method string, params json.RawMessage) (any, error)
	dead      chan struct{} // closed when the server's output ends
}

type rpcReply struct {
	Result json.RawMessage
	Err    string
}

func newAppServer(w io.Writer, r io.Reader, onNotify func(string, json.RawMessage), onRequest func(string, json.RawMessage) (any, error)) *appServer {
	c := &appServer{w: w, pending: map[string]chan rpcReply{}, onNotify: onNotify, onRequest: onRequest, dead: make(chan struct{})}
	go c.read(r)
	return c
}

func (c *appServer) send(v any) {
	b, _ := json.Marshal(v)
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_, _ = c.w.Write(append(b, '\n'))
}

// call sends a request and waits for its answer.
func (c *appServer) call(ctx context.Context, method string, params any) (json.RawMessage, error) {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	ch := make(chan rpcReply, 1)
	c.pending[fmt.Sprint(id)] = ch
	c.mu.Unlock()
	c.send(map[string]any{"id": id, "method": method, "params": params})
	select {
	case r := <-ch:
		if r.Err != "" {
			return nil, fmt.Errorf("%s: %s", method, r.Err)
		}
		return r.Result, nil
	case <-c.dead:
		return nil, fmt.Errorf("%s: codex app-server exited", method)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *appServer) notify(method string, params any) {
	m := map[string]any{"method": method}
	if params != nil {
		m["params"] = params
	}
	c.send(m)
}

func (c *appServer) read(r io.Reader) {
	defer close(c.dead)
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 64<<20)
	for sc.Scan() {
		var m struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if json.Unmarshal(sc.Bytes(), &m) != nil {
			continue
		}
		switch {
		case m.Method != "" && len(m.ID) > 0: // a request from the server
			go func(id json.RawMessage, method string, params json.RawMessage) {
				res, err := c.onRequest(method, params)
				if err != nil {
					c.send(map[string]any{"id": id, "error": map[string]any{"code": -32000, "message": err.Error()}})
					return
				}
				c.send(map[string]any{"id": id, "result": res})
			}(m.ID, m.Method, m.Params)
		case m.Method != "":
			c.onNotify(m.Method, m.Params)
		default:
			key := strings.Trim(string(m.ID), `"`)
			c.mu.Lock()
			ch := c.pending[key]
			delete(c.pending, key)
			c.mu.Unlock()
			if ch != nil {
				rep := rpcReply{Result: m.Result}
				if len(m.Error) > 0 && string(m.Error) != "null" {
					var e struct {
						Message string `json:"message"`
					}
					if json.Unmarshal(m.Error, &e) == nil && e.Message != "" {
						rep.Err = e.Message
					} else {
						rep.Err = string(m.Error)
					}
				}
				ch <- rep
			}
		}
	}
}
