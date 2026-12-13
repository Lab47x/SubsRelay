package provider

import (
	"encoding/json"
	"fmt"
	"strings"
)

// chatgptNamespace groups the client's tools: requests on a ChatGPT plan
// take function tools only inside a namespace.
const chatgptNamespace = "client"

// chatIn is the part of an OpenAI chat request the ChatGPT route reads.
type chatIn struct {
	Model    string `json:"model"`
	Messages []struct {
		Role       string          `json:"role"`
		Content    json.RawMessage `json:"content"`
		ToolCallID string          `json:"tool_call_id"`
		ToolCalls  []struct {
			ID       string `json:"id"`
			Function struct {
				Name      string `json:"name"`
				Arguments string `json:"arguments"`
			} `json:"function"`
		} `json:"tool_calls"`
	} `json:"messages"`
	Stream        bool `json:"stream"`
	StreamOptions *struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options"`
	Tools []struct {
		Type     string `json:"type"`
		Function struct {
			Name        string          `json:"name"`
			Description string          `json:"description"`
			Parameters  json.RawMessage `json:"parameters"`
			Strict      *bool           `json:"strict"`
		} `json:"function"`
	} `json:"tools"`
	ToolChoice        json.RawMessage `json:"tool_choice"`
	ParallelToolCalls *bool           `json:"parallel_tool_calls"`
	ReasoningEffort   string          `json:"reasoning_effort"`
	ResponseFormat    *struct {
		Type       string `json:"type"`
		JSONSchema *struct {
			Name   string          `json:"name"`
			Schema json.RawMessage `json:"schema"`
			Strict *bool           `json:"strict"`
		} `json:"json_schema"`
	} `json:"response_format"`
}

// part is one piece of chat message content.
type part struct {
	Type     string `json:"type"`
	Text     string `json:"text"`
	ImageURL *struct {
		URL    string `json:"url"`
		Detail string `json:"detail"`
	} `json:"image_url"`
	File *struct {
		FileData string `json:"file_data"`
		FileID   string `json:"file_id"`
		Filename string `json:"filename"`
	} `json:"file"`
}

// parts reads chat content: a string, an array of parts, or null.
func parts(raw json.RawMessage) ([]part, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return []part{{Type: "text", Text: s}}, nil
	}
	var ps []part
	if err := json.Unmarshal(raw, &ps); err != nil {
		return nil, fmt.Errorf("message content must be a string or an array of parts")
	}
	return ps, nil
}

// toResponses turns an OpenAI chat request into a Responses request that a
// ChatGPT plan accepts: streamed, not stored, the whole conversation in
// input, system messages as instructions, tools in a namespace. Settings
// the plan refuses, such as temperature or max_tokens, are left out.
func toResponses(body []byte, model string) (map[string]any, *chatIn, error) {
	var in chatIn
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, nil, err
	}
	var instructions []string
	var input []any
	for i, m := range in.Messages {
		ps, err := parts(m.Content)
		if err != nil {
			return nil, nil, fmt.Errorf("messages[%d]: %w", i, err)
		}
		switch m.Role {
		case "system", "developer":
			var text []string
			for _, p := range ps {
				if p.Type == "text" {
					text = append(text, p.Text)
				}
			}
			instructions = append(instructions, strings.Join(text, "\n"))
		case "user":
			content, err := inputContent(ps)
			if err != nil {
				return nil, nil, fmt.Errorf("messages[%d]: %w", i, err)
			}
			input = append(input, map[string]any{"type": "message", "role": "user", "content": content})
		case "assistant":
			var content []any
			for _, p := range ps {
				if p.Type == "text" && p.Text != "" {
					content = append(content, map[string]any{"type": "output_text", "text": p.Text})
				}
			}
			if len(content) > 0 {
				input = append(input, map[string]any{"type": "message", "role": "assistant", "content": content})
			}
			for _, tc := range m.ToolCalls {
				args := tc.Function.Arguments
				if args == "" {
					args = "{}"
				}
				input = append(input, map[string]any{"type": "function_call", "call_id": tc.ID,
					"namespace": chatgptNamespace, "name": tc.Function.Name, "arguments": args})
			}
		case "tool":
			var text []string
			for _, p := range ps {
				if p.Type == "text" {
					text = append(text, p.Text)
				}
			}
			input = append(input, map[string]any{"type": "function_call_output", "call_id": m.ToolCallID,
				"output": strings.Join(text, "\n")})
		default:
			return nil, nil, fmt.Errorf("messages[%d]: unknown role %q", i, m.Role)
		}
	}
	out := map[string]any{"model": model, "input": input, "store": false, "stream": true}
	if len(instructions) > 0 {
		out["instructions"] = strings.Join(instructions, "\n\n")
	}
	if len(in.Tools) > 0 {
		var fns []any
		for _, t := range in.Tools {
			if t.Type != "function" {
				return nil, nil, fmt.Errorf("tools of type %q are not supported on a ChatGPT plan", t.Type)
			}
			fn := map[string]any{"type": "function", "name": t.Function.Name}
			if t.Function.Description != "" {
				fn["description"] = t.Function.Description
			}
			if len(t.Function.Parameters) > 0 {
				fn["parameters"] = t.Function.Parameters
			}
			if t.Function.Strict != nil {
				fn["strict"] = *t.Function.Strict
			}
			fns = append(fns, fn)
		}
		out["tools"] = []any{map[string]any{"type": "namespace", "name": chatgptNamespace,
			"description": "Tools of the application that sent this request.", "tools": fns}}
		if tc := toolChoice(in.ToolChoice); tc != nil {
			out["tool_choice"] = tc
		}
		if in.ParallelToolCalls != nil {
			out["parallel_tool_calls"] = *in.ParallelToolCalls
		}
	}
	if e := in.ReasoningEffort; e != "" {
		out["reasoning"] = map[string]any{"effort": e}
	}
	if rf := in.ResponseFormat; rf != nil {
		switch rf.Type {
		case "json_object":
			out["text"] = map[string]any{"format": map[string]any{"type": "json_object"}}
		case "json_schema":
			if rf.JSONSchema != nil {
				f := map[string]any{"type": "json_schema", "name": rf.JSONSchema.Name, "schema": rf.JSONSchema.Schema}
				if f["name"] == "" {
					f["name"] = "response"
				}
				if rf.JSONSchema.Strict != nil {
					f["strict"] = *rf.JSONSchema.Strict
				}
				out["text"] = map[string]any{"format": f}
			}
		}
	}
	return out, &in, nil
}

// inputContent turns a user message's parts into Responses input content.
func inputContent(ps []part) ([]any, error) {
	var out []any
	for _, p := range ps {
		switch p.Type {
		case "text":
			out = append(out, map[string]any{"type": "input_text", "text": p.Text})
		case "image_url":
			if p.ImageURL == nil {
				return nil, fmt.Errorf("image_url part without a url")
			}
			img := map[string]any{"type": "input_image", "image_url": p.ImageURL.URL}
			if p.ImageURL.Detail != "" {
				img["detail"] = p.ImageURL.Detail
			}
			out = append(out, img)
		case "file":
			if p.File == nil {
				return nil, fmt.Errorf("file part without a file")
			}
			f := map[string]any{"type": "input_file"}
			if p.File.FileData != "" {
				f["file_data"] = p.File.FileData
			}
			if p.File.FileID != "" {
				f["file_id"] = p.File.FileID
			}
			if p.File.Filename != "" {
				f["filename"] = p.File.Filename
			}
			out = append(out, f)
		default:
			return nil, fmt.Errorf("content parts of type %q are not supported on a ChatGPT plan", p.Type)
		}
	}
	return out, nil
}

// toolChoice turns a chat tool_choice into the Responses form.
func toolChoice(raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s // auto, none, required
	}
	var named struct {
		Function struct {
			Name string `json:"name"`
		} `json:"function"`
	}
	if json.Unmarshal(raw, &named) == nil && named.Function.Name != "" {
		return map[string]any{"type": "function", "name": named.Function.Name}
	}
	return nil
}

// toolName is the client's name for a tool the model called: without the
// namespace, however the answer spells it.
func toolName(name string) string {
	for _, sep := range []string{".", "__", "/", ":"} {
		if rest, ok := strings.CutPrefix(name, chatgptNamespace+sep); ok {
			return rest
		}
	}
	return name
}
