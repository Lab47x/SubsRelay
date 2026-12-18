package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// ChatRequest is the subset of the OpenAI Chat Completions request that
// AgenticID reads. The raw body is kept for OpenRouter pass-through.
type ChatRequest struct {
	Model          string          `json:"model"`
	Messages       []ChatMessage   `json:"messages"`
	Stream         bool            `json:"stream"`
	Tools          json.RawMessage `json:"tools"`
	ToolChoice     json.RawMessage `json:"tool_choice"`
	ResponseFormat *struct {
		Type       string `json:"type"`
		JSONSchema *struct {
			Schema json.RawMessage `json:"schema"`
		} `json:"json_schema"`
	} `json:"response_format"`
	Metadata map[string]any `json:"metadata"`
	User     string         `json:"user"`
}

// ChatMessage holds content as a string or an array of parts.
type ChatMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
	// ToolCalls are an assistant message's calls to client tools.
	ToolCalls []ChatToolCall `json:"tool_calls,omitempty"`
	// ToolCallID names the call a tool message answers.
	ToolCallID string `json:"tool_call_id,omitempty"`
}

// ChatToolCall is a call to a client tool, in OpenAI's format.
type ChatToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// Text flattens message content to plain text. Non-text parts become a short
// placeholder, since the CLIs take text prompts.
func (m ChatMessage) Text() string {
	if len(m.Content) == 0 || string(m.Content) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(m.Content, &s) == nil {
		return s
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(m.Content, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			switch p.Type {
			case "text", "input_text":
				if b.Len() > 0 {
					b.WriteString("\n")
				}
				b.WriteString(p.Text)
			default:
				if b.Len() > 0 {
					b.WriteString("\n")
				}
				b.WriteString("[" + p.Type + " omitted]")
			}
		}
		return b.String()
	}
	return string(m.Content)
}

// splitMessages separates system/developer text from the conversation. It
// leaves out notes a client added for its own user, not for the model.
func splitMessages(msgs []ChatMessage) (system string, convo []ChatMessage) {
	var sys []string
	for _, m := range msgs {
		switch {
		case m.Role == "system" || m.Role == "developer":
			if t := m.Text(); t != "" {
				sys = append(sys, t)
			}
		case isDroidProviderNote(m):
		default:
			convo = append(convo, m)
		}
	}
	return strings.Join(sys, "\n\n"), convo
}

// isDroidProviderNote reports whether m is the note Factory's Droid puts at
// the start of a conversation when a custom model's name looks like a
// Claude or OpenAI model but its provider is the Chat Completions one, as
// every SubsRelay model is: 'Error: Your custom model "claude-code/..."
// appears to be a Claude/Anthropic model, but is configured with provider
// "generic-chat-completion-api". ...'. Droid sends it to the model as a
// user message, where it reads as an error the user made.
func isDroidProviderNote(m ChatMessage) bool {
	if m.Role != "user" {
		return false
	}
	t := m.Text()
	return strings.HasPrefix(t, `Error: Your custom model "`) && strings.Contains(t, `" appears to be `) &&
		strings.Contains(t, `model, but is configured with provider "`) && strings.Contains(t, "docs.factory.ai/")
}

// transcriptHash is a stable hash of a conversation's roles and texts, and
// of its calls to client tools.
func transcriptHash(convo []ChatMessage) string {
	if len(convo) == 0 {
		return ""
	}
	h := sha256.New()
	for _, m := range convo {
		role := m.Role
		if role == "tool" || role == "function" {
			role = "user"
		}
		fmt.Fprintf(h, "%s\x00%s", role, strings.TrimSpace(m.Text()))
		for _, c := range m.ToolCalls {
			fmt.Fprintf(h, "\x02%s\x00%s", c.Function.Name, c.Function.Arguments)
		}
		fmt.Fprint(h, "\x01")
	}
	return hex.EncodeToString(h.Sum(nil))
}

// foldHistory turns earlier turns plus the new message into one prompt, for a
// fresh agent session that has not seen the history.
func foldHistory(convo []ChatMessage) string {
	if len(convo) == 1 {
		return convo[0].Text()
	}
	var b strings.Builder
	b.WriteString("Here is the conversation so far:\n\n")
	for _, m := range convo[:len(convo)-1] {
		writeTurn(&b, m)
	}
	last := convo[len(convo)-1]
	if last.Role == "tool" || last.Role == "function" {
		writeTurn(&b, last)
		b.WriteString("Continue from the tool results above.")
		return b.String()
	}
	b.WriteString("Reply to the latest user message:\n\n")
	b.WriteString(last.Text())
	return b.String()
}

// writeTurn writes one earlier message for foldHistory, with any client
// tool calls it made.
func writeTurn(b *strings.Builder, m ChatMessage) {
	name := "User"
	if m.Role == "assistant" {
		name = "Assistant"
	} else if m.Role == "tool" || m.Role == "function" {
		name = "Tool result"
	}
	text := m.Text()
	for _, c := range m.ToolCalls {
		if text != "" {
			text += "\n"
		}
		text += fmt.Sprintf("[called the tool %s with %s]", c.Function.Name, c.Function.Arguments)
	}
	fmt.Fprintf(b, "<%s>\n%s\n</%s>\n\n", name, text, name)
}

type chunk struct {
	ID      string         `json:"id"`
	Object  string         `json:"object"`
	Created int64          `json:"created"`
	Model   string         `json:"model"`
	Choices []chunkChoice  `json:"choices"`
	Usage   *openAIUsage   `json:"usage,omitempty"`
	AgID    map[string]any `json:"agid,omitempty"`
}

type chunkChoice struct {
	Index        int            `json:"index"`
	Delta        map[string]any `json:"delta"`
	FinishReason *string        `json:"finish_reason"`
}

type openAIUsage struct {
	PromptTokens     int64 `json:"prompt_tokens"`
	CompletionTokens int64 `json:"completion_tokens"`
	TotalTokens      int64 `json:"total_tokens"`
	PromptDetails    *struct {
		CachedTokens int64 `json:"cached_tokens"`
	} `json:"prompt_tokens_details,omitempty"`
}

func newUsage(in, out, cached int64) *openAIUsage {
	u := &openAIUsage{PromptTokens: in, CompletionTokens: out, TotalTokens: in + out}
	if cached > 0 {
		u.PromptDetails = &struct {
			CachedTokens int64 `json:"cached_tokens"`
		}{cached}
	}
	return u
}
