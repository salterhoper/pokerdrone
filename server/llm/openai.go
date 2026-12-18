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

// OpenAI implements Provider against the Chat Completions API. It also backs the
// "openai-compat" provider for OpenAI-compatible gateways and bridges (e.g.
// OpenCode, LiteLLM, OpenRouter, vLLM, LM Studio): set BaseURL and Headers, and
// leave APIKey empty to omit the Authorization bearer so a session/bridge-token
// header can authenticate instead.
type OpenAI struct {
	APIKey       string
	Model        string
	BaseURL      string
	Headers      map[string]string
	AuthOptional bool // when true, omit Authorization if APIKey is empty
	name         string
	HTTP         *http.Client
}

func NewOpenAI(apiKey, model, baseURL string) *OpenAI {
	if baseURL == "" {
		baseURL = "https://api.openai.com/v1"
	}
	if model == "" {
		model = "gpt-4o"
	}
	return &OpenAI{APIKey: apiKey, Model: model, BaseURL: baseURL, name: "openai",
		HTTP: &http.Client{Timeout: 180 * time.Second}}
}

// NewOpenAICompat builds an OpenAI-compatible client where auth may come from a
// custom header instead of a bearer token.
func NewOpenAICompat(apiKey, model, baseURL string, headers map[string]string) *OpenAI {
	if model == "" {
		model = "default"
	}
	return &OpenAI{APIKey: apiKey, Model: model, BaseURL: baseURL, Headers: headers,
		AuthOptional: true, name: "openai-compat", HTTP: &http.Client{Timeout: 180 * time.Second}}
}

func (o *OpenAI) Name() string {
	if o.name != "" {
		return o.name
	}
	return "openai"
}

func (o *OpenAI) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	model := req.Model
	if model == "" {
		model = o.Model
	}

	msgs := make([]map[string]any, 0, len(req.Messages)+1)
	if req.System != "" {
		msgs = append(msgs, map[string]any{"role": "system", "content": req.System})
	}
	for _, m := range req.Messages {
		switch m.Role {
		case RoleTool:
			msgs = append(msgs, map[string]any{"role": "tool", "tool_call_id": m.ToolCallID, "content": m.Content})
		case RoleAssistant:
			am := map[string]any{"role": "assistant", "content": m.Content}
			if len(m.ToolCalls) > 0 {
				var tcs []map[string]any
				for _, tc := range m.ToolCalls {
					argsB, _ := json.Marshal(tc.Arguments)
					tcs = append(tcs, map[string]any{
						"id": tc.ID, "type": "function",
						"function": map[string]any{"name": tc.Name, "arguments": string(argsB)},
					})
				}
				am["tool_calls"] = tcs
				am["content"] = nil
			}
			msgs = append(msgs, am)
		default:
			msgs = append(msgs, map[string]any{"role": "user", "content": m.Content})
		}
	}

	body := map[string]any{"model": model, "messages": msgs}
	if req.MaxTokens > 0 {
		body["max_tokens"] = req.MaxTokens
	}
	if len(req.Tools) > 0 {
		var tools []map[string]any
		for _, t := range req.Tools {
			tools = append(tools, map[string]any{
				"type": "function",
				"function": map[string]any{
					"name": t.Name, "description": t.Description, "parameters": t.Parameters,
				},
			})
		}
		body["tools"] = tools
	}

	raw, err := o.do(ctx, body)
	if err != nil {
		return ChatResponse{}, err
	}

	var parsed struct {
		Choices []struct {
			Message struct {
				Content   string `json:"content"`
				ToolCalls []struct {
					ID       string `json:"id"`
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ChatResponse{}, fmt.Errorf("openai decode: %w", err)
	}
	if parsed.Error != nil {
		return ChatResponse{}, fmt.Errorf("openai: %s", parsed.Error.Message)
	}
	if len(parsed.Choices) == 0 {
		return ChatResponse{}, fmt.Errorf("openai: no choices")
	}
	msg := parsed.Choices[0].Message
	resp := ChatResponse{Content: msg.Content}
	for _, tc := range msg.ToolCalls {
		args := map[string]any{}
		_ = json.Unmarshal([]byte(tc.Function.Arguments), &args)
		resp.ToolCalls = append(resp.ToolCalls, ToolCall{ID: tc.ID, Name: tc.Function.Name, Arguments: args})
	}
	return resp, nil
}

func (o *OpenAI) do(ctx context.Context, body map[string]any) ([]byte, error) {
	b, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.BaseURL+"/chat/completions", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("content-type", "application/json")
	if o.APIKey != "" || !o.AuthOptional {
		httpReq.Header.Set("authorization", "Bearer "+o.APIKey)
	}
	applyHeaders(o.Headers, httpReq.Header.Set)

	res, err := o.HTTP.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 400 {
		return nil, fmt.Errorf("openai http %d: %s", res.StatusCode, string(raw))
	}
	return raw, nil
}
