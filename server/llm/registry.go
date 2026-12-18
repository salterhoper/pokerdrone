package llm

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// Build constructs a Provider from Settings.
func Build(s Settings) (Provider, error) {
	switch strings.ToLower(s.Provider) {
	case "", "anthropic":
		if s.APIKey == "" && len(s.Headers) == 0 {
			return nil, fmt.Errorf("anthropic requires an API key (or custom auth headers)")
		}
		return NewAnthropic(s.APIKey, s.Model, s.BaseURL, s.Headers), nil
	case "openai":
		if s.APIKey == "" {
			return nil, fmt.Errorf("openai requires an API key")
		}
		o := NewOpenAI(s.APIKey, s.Model, s.BaseURL)
		o.Headers = s.Headers
		return o, nil
	case "openai-compat", "custom":
		if s.BaseURL == "" {
			return nil, fmt.Errorf("openai-compat requires a base_url")
		}
		if s.APIKey == "" && len(s.Headers) == 0 {
			return nil, fmt.Errorf("openai-compat requires an API key or at least one auth header")
		}
		return NewOpenAICompat(s.APIKey, s.Model, s.BaseURL, s.Headers), nil
	case "ollama":
		return NewOllama(s.Model, s.BaseURL, s.Headers), nil
	default:
		return nil, fmt.Errorf("unknown provider %q", s.Provider)
	}
}

// Registry holds the live provider and lets it be swapped at runtime (e.g. via
// the /api/config/llm endpoint) without restarting the engine.
type Registry struct {
	mu       sync.RWMutex
	settings Settings
	provider Provider
}

func NewRegistry(s Settings) (*Registry, error) {
	p, err := Build(s)
	if err != nil {
		return nil, err
	}
	// Do not retain the key in the exposed settings copy.
	return &Registry{settings: redact(s), provider: p}, nil
}

// Provider returns the current provider (safe for concurrent use).
func (r *Registry) Provider() Provider {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.provider
}

// Settings returns the current settings with the API key redacted.
func (r *Registry) Settings() Settings {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.settings
}

// Set validates and swaps the active provider.
func (r *Registry) Set(s Settings) error {
	p, err := Build(s)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.provider = p
	r.settings = redact(s)
	return nil
}

func redact(s Settings) Settings {
	s.APIKey = ""
	if len(s.Headers) > 0 {
		keys := make(map[string]string, len(s.Headers))
		for k := range s.Headers {
			keys[k] = "" // keep header names visible, hide secret values
		}
		s.Headers = keys
	}
	return s
}

// A compile-time check that all providers satisfy Provider.
var (
	_ Provider = (*Anthropic)(nil)
	_ Provider = (*OpenAI)(nil)
	_ Provider = (*Ollama)(nil)
)

var _ = context.Background
