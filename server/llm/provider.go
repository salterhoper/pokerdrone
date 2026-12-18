// Package llm is a thin, provider-agnostic chat+tool-calling abstraction over
// Anthropic, OpenAI, and Ollama. Agents depend only on Provider.
package llm

import "context"

// Roles used across providers.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool"
)

// ToolSpec describes a callable tool exposed to the model.
type ToolSpec struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"` // JSON Schema object
}

// ToolCall is a model request to invoke a tool.
type ToolCall struct {
	ID        string         `json:"id"`
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// Message is one turn. For a tool result, set Role=tool, ToolCallID, Content.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}

// ChatRequest is a single model call.
type ChatRequest struct {
	Model     string
	System    string
	Messages  []Message
	Tools     []ToolSpec
	MaxTokens int
}

// ChatResponse is the model's reply: free text and/or tool calls.
type ChatResponse struct {
	Content   string
	ToolCalls []ToolCall
}

// Provider is implemented by each backend.
type Provider interface {
	Name() string
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)
}

// Settings selects and configures the active provider at runtime.
type Settings struct {
	Provider string `json:"provider"` // anthropic | openai | openai-compat | ollama
	Model    string `json:"model"`
	BaseURL  string `json:"base_url"`
	APIKey   string `json:"api_key"`
	// Headers are extra HTTP headers sent on every request to the provider.
	// Use them for bridges/gateways that authenticate with a session or bridge
	// token header (e.g. OpenCode) rather than a standard Authorization bearer.
	Headers map[string]string `json:"headers,omitempty"`
}

// applyHeaders sets each custom header on an outgoing request. Called by every provider.
func applyHeaders(h map[string]string, set func(k, v string)) {
	for k, v := range h {
		if k != "" {
			set(k, v)
		}
	}
}
