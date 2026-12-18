package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func textMessage(role, text string) ChatMessage {
	b, _ := json.Marshal(text)
	return ChatMessage{Role: role, Content: b}
}

// TestSplitMessagesDropsDroidProviderNote checks that the provider note
// Factory's Droid adds for its user does not reach the model.
func TestSplitMessagesDropsDroidProviderNote(t *testing.T) {
	notes := []string{
		`Error: Your custom model "claude-code/claude-opus-5-5" appears to be a Claude/Anthropic model, but is configured with provider "generic-chat-completion-api". For Claude models (Haiku, Sonnet, Opus), use "provider": "anthropic". See https://docs.factory.ai/cli/byok/overview for details.`,
		`Error: Your custom model "codex/gpt-5.5" appears to be an OpenAI model, but is configured with provider "generic-chat-completion-api". For GPT-5+, GPT-4o, o-series, and Codex models, use "provider": "openai" (Responses API). See https://docs.factory.ai/cli/byok/overview for details.`,
	}
	for _, note := range notes {
		system, convo := splitMessages([]ChatMessage{
			textMessage("system", "You are Droid."), textMessage("user", note), textMessage("user", "List the files here")})
		if system != "You are Droid." || len(convo) != 1 || convo[0].Text() != "List the files here" {
			t.Errorf("system %q, convo %+v", system, convo)
		}
	}
	// Sent with the request in one message, only the note is left out.
	parts, _ := json.Marshal([]map[string]any{{"type": "text", "text": notes[0]}, {"type": "text", "text": "List the files here"}})
	_, convo := splitMessages([]ChatMessage{{Role: "user", Content: parts}})
	if len(convo) != 1 || convo[0].Text() != "List the files here" {
		t.Errorf("note and request in parts: %+v", convo)
	}
	// In one text, the message stays whole: only a text that is the note
	// is left out.
	if _, convo := splitMessages([]ChatMessage{textMessage("user", notes[0]+"\n\nList the files here")}); len(convo) != 1 ||
		!strings.HasSuffix(convo[0].Text(), "List the files here") {
		t.Errorf("note and request in one text: %+v", convo)
	}
	// The same words from the user, or from the assistant, stay.
	for _, m := range []ChatMessage{
		textMessage("user", `Why does Droid say: Error: Your custom model "x" appears to be a Claude/Anthropic model?`),
		textMessage("assistant", notes[0]),
	} {
		if _, convo := splitMessages([]ChatMessage{m}); len(convo) != 1 {
			t.Errorf("dropped %+v", m)
		}
	}
}
