package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/lab47x/agenticid/internal/chatgpt"
	"github.com/lab47x/agenticid/internal/keys"
)

// NameChatGPT is the provider for the Owner's ChatGPT plan through Sign in
// with ChatGPT: chatgpt/<model>, a plain model with the client's tools.
const NameChatGPT = "chatgpt"

// ChatGPT sends chat requests to OpenAI's Responses API with the access
// token of the Owner's Sign in with ChatGPT, so they use the Owner's Plus or
// Pro plan. It adapts each request to the plan's rules (see toResponses) and
// turns the answer back into a chat completion.
type ChatGPT struct {
	Session *chatgpt.Session
	BaseURL string // https://api.openai.com/v1
	Client  *http.Client
	// Models limits the models offered; empty offers what the account lists.
	Models []string

	mu       sync.Mutex
	listed   []string
	listedAt time.Time
}

const chatgptListTTL = 5 * time.Minute

func (c *ChatGPT) client() *http.Client {
	if c.Client != nil {
		return c.Client
	}
	return &http.Client{}
}

// chatgptErrors map the plan's error codes to what the client gets.
var chatgptErrors = map[string]struct {
	status int
	typ    string
	msg    string
}{
	"subscription_sharing_usage_limit_exceeded": {429, "rate_limit", "Your ChatGPT plan's usage limit for this app is reached. See https://chatgpt.com/settings/usage."},
	"subscription_sharing_usage_unavailable":    {503, "provider_error", "ChatGPT plan usage is unavailable right now; try again later."},
	"subscription_sharing_user_unavailable":     {503, "provider_error", "ChatGPT is unavailable for this account right now; try again later."},
	"subscription_sharing_user_not_eligible":    {403, "permission_denied", "This ChatGPT account cannot use its plan in other apps (it needs Plus or Pro)."},
	"subscription_sharing_invalid_user":         {401, "auth_error", "ChatGPT did not accept the sign-in. If you disconnected SubsRelay in ChatGPT, run `agid login chatgpt`."},
	"subscription_sharing_route_not_supported":  {502, "provider_error", "ChatGPT refused the request route."},
	"chatpass_v2_scope_not_authorized":          {401, "auth_error", "The ChatGPT sign-in does not allow plan use. Run `agid login chatgpt` and allow it."},
}

// chatgptError reads an error answer: {"error":{...}} or {"detail":"..."}.
func chatgptError(status int, b []byte) ForwardResult {
	var e struct {
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
			Param   string `json:"param"`
		} `json:"error"`
		Detail string `json:"detail"`
	}
	_ = json.Unmarshal(b, &e)
	code, msg, param := "", strings.TrimSpace(e.Detail), ""
	if e.Error != nil {
		code, msg, param = e.Error.Code, e.Error.Message, e.Error.Param
	}
	if m, ok := chatgptErrors[code]; ok {
		return failed(m.status, m.typ, m.msg)
	}
	if msg == "" {
		msg = http.StatusText(status)
	}
	switch {
	case code == "subscription_sharing_unsupported_capability":
		if param != "" {
			msg = fmt.Sprintf("%s (%s is not supported on a ChatGPT plan)", msg, param)
		}
		return failed(400, "invalid_request_error", "ChatGPT: "+msg)
	case code == "model_not_found" || status == 404:
		return failed(404, "model_not_found", "ChatGPT: "+msg)
	case status == 401:
		return failed(401, "auth_error", "ChatGPT did not accept the sign-in ("+msg+"). Run `agid login chatgpt`.")
	case status == 400:
		return failed(400, "invalid_request_error", "ChatGPT: "+msg)
	case status == 429:
		return failed(429, "rate_limit", "ChatGPT: "+msg)
	case status == 403:
		return failed(403, "permission_denied", "ChatGPT: "+msg)
	}
	if status < 500 {
		status = 502
	}
	return failed(status, "provider_error", "ChatGPT: "+msg)
}

// Forward answers an OpenAI chat request (body) on the ChatGPT model
// upstreamModel and writes a chat completion to w, streamed if asked.
// Failures before the answer starts are returned, not written.
func (c *ChatGPT) Forward(ctx context.Context, w http.ResponseWriter, body map[string]any, upstreamModel string) ForwardResult {
	start := time.Now()
	raw, _ := json.Marshal(body)
	req, in, err := toResponses(raw, upstreamModel)
	if err != nil {
		return failed(400, "invalid_request_error", err.Error())
	}
	buf, _ := json.Marshal(req)
	resp, res := c.post(ctx, buf)
	if resp == nil {
		return res
	}
	defer resp.Body.Close()
	tr := &chatgptStream{w: w, in: in, model: in.Model, start: start, id: "chatcmpl-" + keys.RandomToken(24)}
	return tr.run(resp.Body)
}

// post sends a Responses request, refreshing the sign-in once if OpenAI
// refuses the access token. It returns the open answer, or nil and the
// failure.
func (c *ChatGPT) post(ctx context.Context, buf []byte) (*http.Response, ForwardResult) {
	if c.Session == nil {
		return nil, failed(401, "auth_error", chatgpt.ErrSignedOut.Error())
	}
	for attempt := 0; ; attempt++ {
		token, err := c.Session.Token(ctx)
		if err != nil {
			if errors.Is(err, chatgpt.ErrSignedOut) {
				return nil, failed(401, "auth_error", err.Error())
			}
			return nil, failed(502, "provider_error", err.Error())
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/responses", bytes.NewReader(buf))
		if err != nil {
			return nil, failed(500, "provider_error", err.Error())
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		resp, err := c.client().Do(req)
		if err != nil {
			return nil, failed(502, "provider_error", "ChatGPT request failed: "+err.Error())
		}
		if resp.StatusCode == http.StatusOK {
			return resp, ForwardResult{}
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		if resp.StatusCode == http.StatusUnauthorized && attempt == 0 {
			if err := c.Session.Refresh(ctx, token); err == nil {
				continue
			}
		}
		return nil, chatgptError(resp.StatusCode, b)
	}
}

// chatgptStream turns Responses stream events into a chat completion.
type chatgptStream struct {
	w     http.ResponseWriter
	in    *chatIn
	model string
	id    string
	start time.Time

	res     ForwardResult
	started bool // the answer's headers are written
	created int64
	text    strings.Builder
	calls   []*chatgptCall
	finish  string
	usage   *chatgptUsage
}

type chatgptCall struct {
	itemID, callID, name string
	args                 strings.Builder
}

type chatgptUsage struct {
	InputTokens        int64 `json:"input_tokens"`
	OutputTokens       int64 `json:"output_tokens"`
	TotalTokens        int64 `json:"total_tokens"`
	InputTokensDetails *struct {
		CachedTokens int64 `json:"cached_tokens"`
	} `json:"input_tokens_details"`
}

type chatgptItem struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Namespace string `json:"namespace"`
	Arguments string `json:"arguments"`
}

type chatgptEvent struct {
	Type     string       `json:"type"`
	Delta    string       `json:"delta"`
	ItemID   string       `json:"item_id"`
	Item     *chatgptItem `json:"item"`
	Code     string       `json:"code"`
	Message  string       `json:"message"`
	Response *struct {
		Status            string        `json:"status"`
		Usage             *chatgptUsage `json:"usage"`
		IncompleteDetails *struct {
			Reason string `json:"reason"`
		} `json:"incomplete_details"`
		Error *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"response"`
}

func (s *chatgptStream) run(body io.Reader) ForwardResult {
	s.created = time.Now().Unix()
	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 64*1024), 16*1024*1024)
	for sc.Scan() {
		data, ok := strings.CutPrefix(sc.Text(), "data:")
		if !ok {
			continue
		}
		data = strings.TrimSpace(data)
		if data == "" || data == "[DONE]" {
			continue
		}
		var ev chatgptEvent
		if json.Unmarshal([]byte(data), &ev) != nil {
			continue
		}
		if done, fail := s.event(ev); fail != nil {
			return s.fail(*fail)
		} else if done {
			return s.finishOK()
		}
	}
	msg := "the ChatGPT answer ended early"
	if err := sc.Err(); err != nil {
		msg += ": " + err.Error()
	}
	return s.fail(failed(502, "provider_error", msg))
}

// event handles one stream event. It reports whether the answer is
// complete, or the failure that ended it.
func (s *chatgptStream) event(ev chatgptEvent) (bool, *ForwardResult) {
	switch ev.Type {
	case "response.output_text.delta":
		if ev.Delta == "" {
			return false, nil
		}
		s.text.WriteString(ev.Delta)
		s.chunk(map[string]any{"content": ev.Delta})
	case "response.output_item.added", "response.output_item.done":
		it := ev.Item
		if it == nil || it.Type != "function_call" {
			return false, nil
		}
		call := s.call(it.ID)
		if call == nil {
			call = &chatgptCall{itemID: it.ID, callID: it.CallID, name: toolName(it.Name)}
			s.calls = append(s.calls, call)
			s.chunk(map[string]any{"tool_calls": []any{map[string]any{"index": len(s.calls) - 1, "id": call.callID,
				"type": "function", "function": map[string]any{"name": call.name, "arguments": ""}}}})
		}
		if ev.Type == "response.output_item.done" && len(it.Arguments) > call.args.Len() {
			// Arguments that came whole rather than as deltas.
			s.args(call, it.Arguments[call.args.Len():])
		}
	case "response.function_call_arguments.delta":
		if call := s.call(ev.ItemID); call != nil && ev.Delta != "" {
			s.args(call, ev.Delta)
		}
	case "response.completed", "response.incomplete":
		if r := ev.Response; r != nil {
			s.usage = r.Usage
			if r.IncompleteDetails != nil || ev.Type == "response.incomplete" {
				s.finish = "length"
				if r.IncompleteDetails != nil && r.IncompleteDetails.Reason == "content_filter" {
					s.finish = "content_filter"
				}
			}
		}
		return true, nil
	case "response.failed":
		code, msg := "", "the ChatGPT answer failed"
		if ev.Response != nil && ev.Response.Error != nil {
			code, msg = ev.Response.Error.Code, ev.Response.Error.Message
		}
		f := chatgptError(502, mustJSON(map[string]any{"error": map[string]string{"code": code, "message": msg}}))
		return false, &f
	case "error":
		f := chatgptError(502, mustJSON(map[string]any{"error": map[string]string{"code": ev.Code, "message": ev.Message}}))
		return false, &f
	}
	return false, nil
}

func (s *chatgptStream) call(itemID string) *chatgptCall {
	for _, c := range s.calls {
		if c.itemID == itemID {
			return c
		}
	}
	return nil
}

func (s *chatgptStream) args(call *chatgptCall, delta string) {
	call.args.WriteString(delta)
	for i, c := range s.calls {
		if c == call {
			s.chunk(map[string]any{"tool_calls": []any{map[string]any{"index": i, "function": map[string]any{"arguments": delta}}}})
		}
	}
}

// chunk streams a delta to a streaming client; others get the whole answer
// at the end.
func (s *chatgptStream) chunk(delta map[string]any) {
	if s.res.TTFT == 0 {
		s.res.TTFT = time.Since(s.start)
	}
	if !s.in.Stream {
		return
	}
	if !s.started {
		s.started = true
		h := s.w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Accel-Buffering", "no")
		s.w.WriteHeader(http.StatusOK)
		s.write(map[string]any{"role": "assistant", "content": ""}, nil)
	}
	s.write(delta, nil)
}

func (s *chatgptStream) write(delta map[string]any, finish *string) {
	c := map[string]any{"id": s.id, "object": "chat.completion.chunk", "created": s.created, "model": s.model,
		"choices": []any{map[string]any{"index": 0, "delta": delta, "finish_reason": finish}}}
	s.sse(c)
}

func (s *chatgptStream) sse(v any) {
	io.WriteString(s.w, "data: "+string(mustJSON(v))+"\n\n")
	if fl, ok := s.w.(http.Flusher); ok {
		fl.Flush()
	}
}

func (s *chatgptStream) usageOut() map[string]any {
	u := s.usage
	if u == nil {
		return nil
	}
	out := map[string]any{"prompt_tokens": u.InputTokens, "completion_tokens": u.OutputTokens,
		"total_tokens": u.InputTokens + u.OutputTokens}
	if u.InputTokensDetails != nil {
		out["prompt_tokens_details"] = map[string]any{"cached_tokens": u.InputTokensDetails.CachedTokens}
	}
	return out
}

// finishOK ends a complete answer.
func (s *chatgptStream) finishOK() ForwardResult {
	finish := s.finish
	if finish == "" {
		finish = "stop"
		if len(s.calls) > 0 {
			finish = "tool_calls"
		}
	}
	s.res.Status = http.StatusOK
	s.res.Response = s.text.String()
	if u := s.usage; u != nil {
		s.res.Usage = Usage{InputTokens: u.InputTokens, OutputTokens: u.OutputTokens}
		if u.InputTokensDetails != nil {
			s.res.Usage.CachedTokens = u.InputTokensDetails.CachedTokens
		}
	}
	if s.in.Stream {
		if !s.started {
			s.chunk(map[string]any{}) // an empty answer still gets its role and end
		}
		s.write(map[string]any{}, &finish)
		if s.in.StreamOptions != nil && s.in.StreamOptions.IncludeUsage && s.usage != nil {
			s.sse(map[string]any{"id": s.id, "object": "chat.completion.chunk", "created": s.created, "model": s.model,
				"choices": []any{}, "usage": s.usageOut()})
		}
		io.WriteString(s.w, "data: [DONE]\n\n")
		return s.res
	}
	msg := map[string]any{"role": "assistant", "content": nil}
	if s.text.Len() > 0 || len(s.calls) == 0 {
		msg["content"] = s.text.String()
	}
	if len(s.calls) > 0 {
		var calls []any
		for _, c := range s.calls {
			calls = append(calls, map[string]any{"id": c.callID, "type": "function",
				"function": map[string]any{"name": c.name, "arguments": c.args.String()}})
		}
		msg["tool_calls"] = calls
	}
	out := map[string]any{"id": s.id, "object": "chat.completion", "created": s.created, "model": s.model,
		"choices": []any{map[string]any{"index": 0, "message": msg, "finish_reason": finish}}}
	if u := s.usageOut(); u != nil {
		out["usage"] = u
	}
	s.w.Header().Set("Content-Type", "application/json")
	s.w.WriteHeader(http.StatusOK)
	s.w.Write(mustJSON(out))
	return s.res
}

// fail ends a failed answer: returned to the caller when nothing was
// written yet, otherwise sent as an error event on the open stream.
func (s *chatgptStream) fail(f ForwardResult) ForwardResult {
	if !s.started {
		return f
	}
	s.sse(map[string]any{"error": map[string]any{"message": f.ErrMsg, "type": f.ErrType, "code": f.Status}})
	io.WriteString(s.w, "data: [DONE]\n\n")
	s.res.Status = f.Status
	s.res.Response = s.text.String()
	return s.res
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

// ListModels asks OpenAI which models the signed-in account offers.
func (c *ChatGPT) ListModels(ctx context.Context) ([]string, error) {
	if c.Session == nil {
		return nil, chatgpt.ErrSignedOut
	}
	token, err := c.Session.Token(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(c.BaseURL, "/")+"/models", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := c.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		f := chatgptError(resp.StatusCode, b)
		return nil, errors.New(f.ErrMsg)
	}
	var list struct {
		Models []struct {
			Slug       string `json:"slug"`
			Visibility string `json:"visibility"`
		} `json:"models"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, fmt.Errorf("ChatGPT model list: %w", err)
	}
	var out []string
	for _, m := range list.Models {
		if m.Visibility == "list" && m.Slug != "" {
			out = append(out, m.Slug)
		}
	}
	return out, nil
}

// Offered are the models to list: the configured ones, or else what the
// account offers.
func (c *ChatGPT) Offered(ctx context.Context) []string {
	if len(c.Models) > 0 {
		return c.Models
	}
	m, _ := c.list(ctx)
	return m
}

// list is ListModels, asked at most every few minutes. After a failure it
// returns the last list it had, with the error.
func (c *ChatGPT) list(ctx context.Context) ([]string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.listedAt.IsZero() && time.Since(c.listedAt) < chatgptListTTL {
		return c.listed, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	m, err := c.ListModels(ctx)
	if err != nil {
		return c.listed, err
	}
	c.listed, c.listedAt = m, time.Now()
	return m, nil
}

// Check reports whether ChatGPT is signed in and offers models.
func (c *ChatGPT) Check(ctx context.Context) Readiness {
	r := Readiness{Name: NameChatGPT}
	cred, err := c.sessionCred()
	switch {
	case err != nil:
		r.Detail = err.Error()
		return r
	case !cred.SignedIn():
		r.Detail = "not signed in: run `agid login chatgpt`"
		return r
	}
	r.SignedIn = true
	models, err := c.list(ctx)
	if err != nil {
		r.Detail = "signed in as " + cred.Email + ", but: " + err.Error()
		return r
	}
	r.Detail = fmt.Sprintf("signed in as %s, %d models", cred.Email, len(models))
	if len(c.Models) > 0 {
		r.Detail = fmt.Sprintf("signed in as %s, %d models offered", cred.Email, len(c.Models))
	}
	r.Ready = true
	return r
}

func (c *ChatGPT) sessionCred() (*chatgpt.Credential, error) {
	if c.Session == nil {
		return nil, nil
	}
	return c.Session.Credential()
}
