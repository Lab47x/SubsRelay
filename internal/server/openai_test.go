package server

import (
	"encoding/json"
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
