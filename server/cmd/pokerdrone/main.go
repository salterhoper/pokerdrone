// Command pokerdrone is the PokerDrone backend: a REST + SSE
// API fronting an autonomous multi-agent security-exploration engine.
//
// AUTHORIZED USE ONLY. Operate exclusively against systems you own or are
// explicitly permitted to test. Every task requires an in-scope allow rule and
// an authorization acknowledgement; destructive/out-of-scope actions are gated
// behind human approval.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pokerdrone/agent"
	"pokerdrone/config"
	"pokerdrone/db"
	"pokerdrone/engine"
	"pokerdrone/events"
	"pokerdrone/httpapi"
	"pokerdrone/llm"
	"pokerdrone/mcp"
	"pokerdrone/push"
	"pokerdrone/tools"
)

func main() {
	log.SetFlags(log.LstdFlags | log.Lmsgprefix)
	log.SetPrefix("[pocket] ")

	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}

	ctx := context.Background()
	store, err := db.Open(ctx, cfg.Database.DSNString())
	if err != nil {
		log.Fatalf("database: %v", err)
	}
	defer store.Close()
	log.Printf("database ready")

	// LLM settings: config as bootstrap, overridden by any persisted settings.
	llmSettings := llm.Settings{
		Provider: cfg.LLM.Provider, Model: cfg.LLM.Model,
		BaseURL: cfg.LLM.BaseURL, APIKey: cfg.LLM.APIKey, Headers: cfg.LLM.Headers,
	}
	var saved llm.Settings
	if err := store.GetConfig(ctx, "llm", &saved); err == nil && saved.Provider != "" {
		// Keep the bootstrap API key if the saved record redacted it.
		if saved.APIKey == "" {
			saved.APIKey = llmSettings.APIKey
		}
		llmSettings = saved
	}

	reg, err := llm.NewRegistry(llmSettings)
	if err != nil {
		// Do not hard-fail: the operator can configure the provider via the API.
		log.Printf("llm not ready (%v); configure it via PUT /api/config/llm", err)
		reg = mustEmptyRegistry()
	} else {
		log.Printf("llm provider: %s", llmSettings.Provider)
	}

	workers := cfg.Agents.Workers
	var savedWorkers int
	if err := store.GetConfig(ctx, "workers", &savedWorkers); err == nil && savedWorkers > 0 {
		workers = savedWorkers
	}

	bus := events.NewBus()
	mcpMgr := mcp.NewManager()
	defer mcpMgr.CloseAll()
	ts := agent.NewToolSet(agent.Deps{Store: store, Bus: bus, Exec: tools.NewExecutor(), MCP: mcpMgr})
	eng := engine.New(store, bus, reg, ts, mcpMgr, workers)
	api := httpapi.New(store, bus, reg, eng, cfg.JWTSecret)

	// Push notifications (Firebase Cloud Messaging). Disabled if unconfigured.
	if fcm, err := push.New(cfg.Push.FCMCredentials); err != nil {
		log.Printf("push disabled: %v", err)
	} else if fcm != nil {
		fcm.Attach(bus, store)
		log.Printf("push: FCM enabled")
	} else {
		log.Printf("push: no FCM credentials; notifications available over SSE only")
	}

	// Connect configured MCP servers, then re-attach to mid-flight tasks.
	eng.SyncMCP(ctx)
	eng.ResumeAll(ctx)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           api.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("listening on %s", cfg.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("http: %v", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop
	log.Printf("shutting down")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutCtx)
}

// mustEmptyRegistry returns a registry with a placeholder Ollama provider so the
// server can boot before the operator configures a real provider.
func mustEmptyRegistry() *llm.Registry {
	reg, err := llm.NewRegistry(llm.Settings{Provider: "ollama"})
	if err != nil {
		log.Fatalf("bootstrap registry: %v", err)
	}
	return reg
}
