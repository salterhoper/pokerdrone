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

// Ollama implements Provider against a local Ollama server (/api/chat). Needs no
// API key. Tool-calling requires a recent Ollama and a tool-capable model.
type Ollama struct {
	Model   string
	BaseURL string
	Headers map[string]string
	HTTP    *http.Client
}

func NewOllama(model, baseURL string, headers map[string]string) *Ollama {
	if baseURL == "" {
		baseURL = "http://localhost:11434"
	}
	if model == "" {
		model = "llama3.1"
	}
	return &Ollama{Model: model, BaseURL: baseURL, Headers: headers, HTTP: &http.Client{Timeout: 10 * time.Minute}}
}

func (o *Ollama) Name() string { return "ollama" }

func (o *Ollama) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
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
			msgs = append(msgs, map[string]any{"role": "tool", "content": m.Content})
		case RoleAssistant:
			am := map[string]any{"role": "assistant", "content": m.Content}
			if len(m.ToolCalls) > 0 {
				var tcs []map[string]any
				for _, tc := range m.ToolCalls {
					tcs = append(tcs, map[string]any{
						"function": map[string]any{"name": tc.Name, "arguments": tc.Arguments},
					})
				}
				am["tool_calls"] = tcs
			}
			msgs = append(msgs, am)
		default:
			msgs = append(msgs, map[string]any{"role": "user", "content": m.Content})
		}
	}

	body := map[string]any{"model": model, "messages": msgs, "stream": false,
		"options": map[string]any{"num_ctx": 32768}}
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

	b, _ := json.Marshal(body)
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, o.BaseURL+"/api/chat", bytes.NewReader(b))
	if err != nil {
		return ChatResponse{}, err
	}
	httpReq.Header.Set("content-type", "application/json")
	applyHeaders(o.Headers, httpReq.Header.Set)

	res, err := o.HTTP.Do(httpReq)
	if err != nil {
		return ChatResponse{}, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 400 {
		return ChatResponse{}, fmt.Errorf("ollama http %d: %s", res.StatusCode, string(raw))
	}

	var parsed struct {
		Message struct {
			Content   string `json:"content"`
			ToolCalls []struct {
				Function struct {
					Name      string         `json:"name"`
					Arguments map[string]any `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ChatResponse{}, fmt.Errorf("ollama decode: %w", err)
	}
	if parsed.Error != "" {
		return ChatResponse{}, fmt.Errorf("ollama: %s", parsed.Error)
	}
	resp := ChatResponse{Content: parsed.Message.Content}
	for i, tc := range parsed.Message.ToolCalls {
		resp.ToolCalls = append(resp.ToolCalls, ToolCall{
			ID:        fmt.Sprintf("call_%d", i),
			Name:      tc.Function.Name,
			Arguments: tc.Function.Arguments,
		})
	}
	return resp, nil
}
