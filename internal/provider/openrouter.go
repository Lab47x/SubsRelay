package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenRouter forwards OpenAI-format chat requests to OpenRouter with the
// user's own OpenRouter key.
type OpenRouter struct {
	BaseURL string
	Key     string
	Client  *http.Client
}

func (o *OpenRouter) client() *http.Client {
	if o.Client != nil {
		return o.Client
	}
	return &http.Client{Timeout: 0}
}

// ForwardResult describes a forwarded call for the request log. When ErrType
// is set, nothing was written to the client: the caller reports the error in
// its own format.
type ForwardResult struct {
	Status   int
	Usage    Usage
	TTFT     time.Duration
	ErrType  string
	ErrMsg   string
	Response string
}

// Forward sends body (an OpenAI chat request) with its model replaced by
// upstreamModel, and writes OpenRouter's answer to w, streaming if asked.
// Failures before the answer starts are returned, not written.
func (o *OpenRouter) Forward(ctx context.Context, w http.ResponseWriter, body map[string]any, upstreamModel string) ForwardResult {
	body["usage"] = map[string]any{"include": true}
	up := upstream{label: "OpenRouter", baseURL: o.BaseURL, key: o.Key, client: o.client(),
		headers: map[string]string{"X-Title": "SubsRelay"}}
	return up.forward(ctx, w, body, upstreamModel)
}

// upstream is an OpenAI-compatible chat completions API that AgenticID
// passes requests through to: OpenRouter or a Local model source.
type upstream struct {
	label   string // the name in error messages, such as "OpenRouter"
	baseURL string // ends before /chat/completions
	key     string // sent as a bearer token when set
	client  *http.Client
	headers map[string]string
}

// forward sends body with its model replaced by model, and writes the
// answer to w, streaming if asked. Failures before the answer starts are
// returned, not written.
func (u upstream) forward(ctx context.Context, w http.ResponseWriter, body map[string]any, model string) ForwardResult {
	start := time.Now()
	body["model"] = model
	stream, _ := body["stream"].(bool)
	buf, _ := json.Marshal(body)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(u.baseURL, "/")+"/chat/completions", bytes.NewReader(buf))
	if err != nil {
		return failed(500, "provider_error", err.Error())
	}
	if u.key != "" {
		req.Header.Set("Authorization", "Bearer "+u.key)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range u.headers {
		req.Header.Set(k, v)
	}
	resp, err := u.client.Do(req)
	if err != nil {
		return failed(502, "provider_error", u.label+" request failed: "+err.Error())
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		msg := extractErrorMessage(b)
		t := "provider_error"
		switch resp.StatusCode {
		case 401, 403:
			t = "auth_error"
		case 402:
			t = "insufficient_credits"
		case 404:
			t = "model_not_found"
		case 429:
			t = "rate_limit"
		}
		return failed(resp.StatusCode, t, u.label+": "+msg)
	}

	res := ForwardResult{Status: resp.StatusCode}
	if !stream {
		b, err := io.ReadAll(resp.Body)
		if err != nil {
			return failed(502, "provider_error", err.Error())
		}
		res.TTFT = time.Since(start)
		var parsed struct {
			Choices []struct {
				Message struct {
					Content string `json:"content"`
				} `json:"message"`
			} `json:"choices"`
			Usage *orUsage `json:"usage"`
		}
		if json.Unmarshal(b, &parsed) == nil {
			res.Usage = parsed.Usage.toUsage()
			if len(parsed.Choices) > 0 {
				res.Response = parsed.Choices[0].Message.Content
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(resp.StatusCode)
		w.Write(b)
		return res
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fl, _ := w.(http.Flusher)
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 8*1024*1024)
	var text strings.Builder
	for sc.Scan() {
		line := sc.Text()
		// OpenRouter sends ": OPENROUTER PROCESSING" comments; pass them on as keepalives.
		io.WriteString(w, line+"\n")
		if fl != nil && line == "" {
			fl.Flush()
		}
		data, ok := strings.CutPrefix(line, "data: ")
		if !ok || data == "[DONE]" {
			continue
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *orUsage `json:"usage"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil {
			continue
		}
		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
			if res.TTFT == 0 {
				res.TTFT = time.Since(start)
			}
			text.WriteString(chunk.Choices[0].Delta.Content)
		}
		if chunk.Usage != nil {
			res.Usage = chunk.Usage.toUsage()
		}
	}
	if fl != nil {
		fl.Flush()
	}
	res.Response = text.String()
	return res
}

func failed(status int, typ, msg string) ForwardResult {
	return ForwardResult{Status: status, ErrType: typ, ErrMsg: msg}
}

type orUsage struct {
	PromptTokens        int64   `json:"prompt_tokens"`
	CompletionTokens    int64   `json:"completion_tokens"`
	Cost                float64 `json:"cost"`
	PromptTokensDetails *struct {
		CachedTokens int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
}

func (u *orUsage) toUsage() Usage {
	if u == nil {
		return Usage{}
	}
	x := Usage{InputTokens: u.PromptTokens, OutputTokens: u.CompletionTokens, CostUSD: u.Cost}
	if u.PromptTokensDetails != nil {
		x.CachedTokens = u.PromptTokensDetails.CachedTokens
	}
	return x
}

func extractErrorMessage(b []byte) string {
	var e struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(b, &e) == nil && e.Error.Message != "" {
		return e.Error.Message
	}
	s := strings.TrimSpace(string(b))
	if len(s) > 300 {
		s = s[:300]
	}
	return s
}

// ORModel is an entry of OpenRouter's model list.
type ORModel struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	ContextLength int    `json:"context_length"`
	Pricing       struct {
		Prompt     string `json:"prompt"`
		Completion string `json:"completion"`
	} `json:"pricing"`
}

// ListModels fetches OpenRouter's public model list.
func (o *OpenRouter) ListModels(ctx context.Context) ([]ORModel, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(o.BaseURL, "/")+"/models", nil)
	if o.Key != "" {
		req.Header.Set("Authorization", "Bearer "+o.Key)
	}
	resp, err := o.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("OpenRouter /models: HTTP %d", resp.StatusCode)
	}
	var out struct {
		Data []ORModel `json:"data"`
	}
	return out.Data, json.NewDecoder(resp.Body).Decode(&out)
}

// KeyInfo is OpenRouter's description of an API key.
type KeyInfo struct {
	Label      string   `json:"label"`
	Usage      float64  `json:"usage"`
	Limit      *float64 `json:"limit"`
	IsFreeTier bool     `json:"is_free_tier"`
}

// CheckKey validates the key and returns its usage and limit.
func (o *OpenRouter) CheckKey(ctx context.Context) (*KeyInfo, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimRight(o.BaseURL, "/")+"/key", nil)
	req.Header.Set("Authorization", "Bearer "+o.Key)
	resp, err := o.client().Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("OpenRouter rejected the key (HTTP %d): %s", resp.StatusCode, extractErrorMessage(b))
	}
	var out struct {
		Data KeyInfo `json:"data"`
	}
	return &out.Data, json.NewDecoder(resp.Body).Decode(&out)
}
