package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Anthropic implements Provider against the Messages API.
type Anthropic struct {
	APIKey  string
	Model   string
	BaseURL string
	Headers map[string]string
	HTTP    *http.Client
}

func NewAnthropic(apiKey, model, baseURL string, headers map[string]string) *Anthropic {
	if baseURL == "" {
		baseURL = "https://api.anthropic.com"
	}
	if model == "" {
		model = "claude-opus-4-8"
	}
	return &Anthropic{APIKey: apiKey, Model: model, BaseURL: baseURL, Headers: headers,
		HTTP: &http.Client{Timeout: 180 * time.Second}}
}

func (a *Anthropic) Name() string { return "anthropic" }

func (a *Anthropic) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	model := req.Model
	if model == "" {
		model = a.Model
	}
	maxTok := req.MaxTokens
	if maxTok == 0 {
		maxTok = 2048
	}

	body := map[string]any{
		"model":      model,
		"max_tokens": maxTok,
		"messages":   anthropicMessages(req.Messages),
	}
	if req.System != "" {
		body["system"] = req.System
	}
	if len(req.Tools) > 0 {
		var tools []map[string]any
		for _, t := range req.Tools {
			tools = append(tools, map[string]any{
				"name":         t.Name,
				"description":  t.Description,
				"input_schema": t.Parameters,
			})
		}
		body["tools"] = tools
	}

	raw, err := a.do(ctx, body)
	if err != nil {
		return ChatResponse{}, err
	}

	var parsed struct {
		Content []struct {
			Type  string          `json:"type"`
			Text  string          `json:"text"`
			ID    string          `json:"id"`
			Name  string          `json:"name"`
			Input json.RawMessage `json:"input"`
		} `json:"content"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ChatResponse{}, fmt.Errorf("anthropic decode: %w", err)
	}
	if parsed.Error != nil {
		return ChatResponse{}, fmt.Errorf("anthropic: %s", parsed.Error.Message)
	}

	var resp ChatResponse
	for _, c := range parsed.Content {
		switch c.Type {
		case "text":
			resp.Content += c.Text
		case "tool_use":
			args := map[string]any{}
			_ = json.Unmarshal(c.Input, &args)
			resp.ToolCalls = append(resp.ToolCalls, ToolCall{ID: c.ID, Name: c.Name, Arguments: args})
		}
	}
	return resp, nil
}

// anthropicMessages converts neutral messages into Anthropic content blocks.
func anthropicMessages(msgs []Message) []map[string]any {
	var out []map[string]any
	for _, m := range msgs {
		switch m.Role {
		case RoleTool:
			out = append(out, map[string]any{
				"role": "user",
				"content": []map[string]any{{
					"type":        "tool_result",
					"tool_use_id": m.ToolCallID,
					"content":     m.Content,
				}},
			})
		case RoleAssistant:
			var blocks []map[string]any
			if m.Content != "" {
				blocks = append(blocks, map[string]any{"type": "text", "text": m.Content})
			}
			for _, tc := range m.ToolCalls {
				blocks = append(blocks, map[string]any{
					"type": "tool_use", "id": tc.ID, "name": tc.Name, "input": tc.Arguments,
				})
			}
			out = append(out, map[string]any{"role": "assistant", "content": blocks})
		default: // user
			out = append(out, map[string]any{"role": "user", "content": m.Content})
		}
	}
	return out
}

func (a *Anthropic) do(ctx context.Context, body map[string]any) ([]byte, error) {
	b, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, a.BaseURL+"/v1/messages", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("content-type", "application/json")
	if a.APIKey != "" {
		httpReq.Header.Set("x-api-key", a.APIKey)
	}
	httpReq.Header.Set("anthropic-version", "2023-06-01")
	applyHeaders(a.Headers, httpReq.Header.Set)

	res, err := a.HTTP.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("anthropic http %d: %s", res.StatusCode, string(raw))
	}
	return raw, nil
}
