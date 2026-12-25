// Package config loads PokerDrone configuration from a JSON file with
// environment-variable overrides. Precedence: env vars > config.json > defaults.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Config is the full server configuration.
type Config struct {
	Addr      string         `json:"addr"`       // listen address, e.g. ":8787"
	JWTSecret string         `json:"jwt_secret"` // signing secret for JWT; auto-generated if empty
	Database  DatabaseConfig `json:"database"`
	LLM       LLMConfig      `json:"llm"`
	Agents    AgentsConfig   `json:"agents"`
	Push      PushConfig     `json:"push"`
}

// PushConfig configures Firebase Cloud Messaging. When FCMCredentials is empty,
// push is disabled and the server still works (clients fall back to SSE).
type PushConfig struct {
	FCMCredentials string `json:"fcm_credentials"` // path to a service-account JSON file
}

// DatabaseConfig holds PostgreSQL connection settings. If DSN is set it wins.
type DatabaseConfig struct {
	DSN      string `json:"dsn"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	DBName   string `json:"dbname"`
	SSLMode  string `json:"sslmode"`
}

// LLMConfig is the default/bootstrap LLM provider. It can be overridden at
// runtime through the /api/config/llm endpoint (stored in the app_config table).
type LLMConfig struct {
	Provider string            `json:"provider"` // anthropic | openai | openai-compat | ollama
	Model    string            `json:"model"`
	BaseURL  string            `json:"base_url"` // optional override (Ollama / proxies / gateways)
	APIKey   string            `json:"api_key"`  // provider key; Ollama needs none
	Headers  map[string]string `json:"headers"`  // extra headers (e.g. a session/bridge token)
}

// AgentsConfig controls engine concurrency.
type AgentsConfig struct {
	Workers int `json:"workers"` // concurrent worker goroutines per task
}

// DSNString returns a libpq-style DSN, preferring an explicit DSN.
func (d DatabaseConfig) DSNString() string {
	if strings.TrimSpace(d.DSN) != "" {
		return d.DSN
	}
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s",
		d.Host, d.Port, d.User, d.Password, d.DBName, d.SSLMode)
}

func defaults() Config {
	return Config{
		Addr: ":8787",
		Database: DatabaseConfig{
			Host: "127.0.0.1", Port: 5432, User: "pocket",
			Password: "pocket", DBName: "pocket", SSLMode: "disable",
		},
		LLM:    LLMConfig{Provider: "anthropic", Model: "claude-opus-4-8"},
		Agents: AgentsConfig{Workers: 3},
	}
}

// Load reads config from the path in PA_CONFIG (default ./config.json if present),
// then applies environment overrides. A missing file is not an error.
func Load() (Config, error) {
	cfg := defaults()

	path := os.Getenv("PA_CONFIG")
	if path == "" {
		path = "config.json"
	}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &cfg); err != nil {
			return cfg, fmt.Errorf("parse %s: %w", path, err)
		}
	} else if !os.IsNotExist(err) {
		return cfg, fmt.Errorf("read %s: %w", path, err)
	}

	applyEnv(&cfg)
	return cfg, nil
}

func applyEnv(cfg *Config) {
	if v := os.Getenv("PA_ADDR"); v != "" {
		cfg.Addr = v
	}
	if v := os.Getenv("PA_JWT_SECRET"); v != "" {
		cfg.JWTSecret = v
	}
	if v := os.Getenv("PA_PG_DSN"); v != "" {
		cfg.Database.DSN = v
	}
	if v := os.Getenv("POSTGRES_HOST"); v != "" {
		cfg.Database.Host = v
	}
	if v := os.Getenv("POSTGRES_PORT"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			cfg.Database.Port = n
		}
	}
	if v := os.Getenv("POSTGRES_USER"); v != "" {
		cfg.Database.User = v
	}
	if v := os.Getenv("POSTGRES_PASSWORD"); v != "" {
		cfg.Database.Password = v
	}
	if v := os.Getenv("POSTGRES_DB"); v != "" {
		cfg.Database.DBName = v
	}
	if v := os.Getenv("POSTGRES_SSLMODE"); v != "" {
		cfg.Database.SSLMode = v
	}
	if v := os.Getenv("PA_LLM_PROVIDER"); v != "" {
		cfg.LLM.Provider = v
	}
	if v := os.Getenv("PA_LLM_MODEL"); v != "" {
		cfg.LLM.Model = v
	}
	if v := os.Getenv("PA_LLM_BASE_URL"); v != "" {
		cfg.LLM.BaseURL = v
	}
	if v := os.Getenv("PA_LLM_API_KEY"); v != "" {
		cfg.LLM.APIKey = v
	}
	// Convenience: fall back to well-known provider key vars.
	if cfg.LLM.APIKey == "" {
		switch cfg.LLM.Provider {
		case "anthropic":
			cfg.LLM.APIKey = os.Getenv("ANTHROPIC_API_KEY")
		case "openai":
			cfg.LLM.APIKey = os.Getenv("OPENAI_API_KEY")
		}
	}
	if v := os.Getenv("PA_WORKERS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			cfg.Agents.Workers = n
		}
	}
	if v := os.Getenv("PA_FCM_CREDENTIALS"); v != "" {
		cfg.Push.FCMCredentials = v
	}
}
