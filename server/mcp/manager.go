package mcp

import (
	"context"
	"log"
	"sort"
	"strings"
	"sync"

	"pokerdrone/model"
)

// QualifiedName namespaces an MCP tool as mcp__<server>__<tool> so it never
// collides with the engine's built-in tools.
func QualifiedName(server, tool string) string { return "mcp__" + server + "__" + tool }

// SplitQualified parses a qualified MCP tool name back into (server, tool).
func SplitQualified(q string) (server, tool string, ok bool) {
	if !strings.HasPrefix(q, "mcp__") {
		return "", "", false
	}
	rest := strings.TrimPrefix(q, "mcp__")
	i := strings.Index(rest, "__")
	if i < 0 {
		return "", "", false
	}
	return rest[:i], rest[i+2:], true
}

// AggTool is one tool advertised by an MCP server, namespaced.
type AggTool struct {
	Qualified   string
	Server      string
	Name        string
	Description string
	InputSchema map[string]any
}

// Manager owns the set of live MCP clients and reconciles them against config.
type Manager struct {
	mu      sync.Mutex
	clients map[string]*Client // by server name
	configs map[string]model.MCPServer
}

// NewManager returns an empty manager.
func NewManager() *Manager {
	return &Manager{clients: map[string]*Client{}, configs: map[string]model.MCPServer{}}
}

// Sync reconciles live clients with the given enabled server configs. New or
// changed servers are (re)connected; removed/disabled ones are closed.
func (m *Manager) Sync(ctx context.Context, servers []model.MCPServer) {
	want := map[string]model.MCPServer{}
	for _, s := range servers {
		if s.Enabled {
			want[s.Name] = s
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// Drop clients that are gone or whose config changed.
	for name, cl := range m.clients {
		cfg, ok := want[name]
		if !ok || changed(m.configs[name], cfg) {
			cl.Close()
			delete(m.clients, name)
			delete(m.configs, name)
		}
	}
	// Add new clients.
	for name, cfg := range want {
		if _, ok := m.clients[name]; ok {
			continue
		}
		var cl *Client
		switch cfg.Transport {
		case model.MCPTransportStdio:
			cl = NewStdio(name, cfg.Command, cfg.Args)
		default:
			cl = NewHTTP(name, cfg.URL, cfg.Headers)
		}
		if err := cl.Connect(ctx); err != nil {
			log.Printf("mcp: connect %s failed: %v", name, err)
			cl.Close()
			continue
		}
		m.clients[name] = cl
		m.configs[name] = cfg
		log.Printf("mcp: connected %s (%s)", name, cfg.Transport)
	}
}

func changed(a, b model.MCPServer) bool {
	if a.Transport != b.Transport || a.URL != b.URL || a.Command != b.Command {
		return true
	}
	if strings.Join(a.Args, " ") != strings.Join(b.Args, " ") {
		return true
	}
	if len(a.Headers) != len(b.Headers) {
		return true
	}
	for k, v := range a.Headers {
		if b.Headers[k] != v {
			return true
		}
	}
	return false
}

// Tools aggregates tools from the named servers (empty = all connected).
func (m *Manager) Tools(ctx context.Context, only []string) []AggTool {
	m.mu.Lock()
	clients := make([]*Client, 0, len(m.clients))
	allow := map[string]bool{}
	for _, n := range only {
		allow[n] = true
	}
	for name, cl := range m.clients {
		if len(only) == 0 || allow[name] {
			clients = append(clients, cl)
		}
	}
	m.mu.Unlock()

	var out []AggTool
	for _, cl := range clients {
		tools, err := cl.ListTools(ctx)
		if err != nil {
			log.Printf("mcp: list tools %s: %v", cl.Name(), err)
			continue
		}
		for _, t := range tools {
			schema := t.InputSchema
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			out = append(out, AggTool{
				Qualified: QualifiedName(cl.Name(), t.Name),
				Server:    cl.Name(), Name: t.Name,
				Description: t.Description, InputSchema: schema,
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Qualified < out[j].Qualified })
	return out
}

// Call routes a qualified tool call to the owning server.
func (m *Manager) Call(ctx context.Context, qualified string, args map[string]any) (string, error) {
	server, tool, ok := SplitQualified(qualified)
	if !ok {
		return "", errBadName
	}
	m.mu.Lock()
	cl := m.clients[server]
	m.mu.Unlock()
	if cl == nil {
		return "", errNoServer
	}
	return cl.CallTool(ctx, tool, args)
}

// CloseAll shuts down every client.
func (m *Manager) CloseAll() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for name, cl := range m.clients {
		cl.Close()
		delete(m.clients, name)
	}
}

type mcpErr string

func (e mcpErr) Error() string { return string(e) }

const (
	errBadName  = mcpErr("not a qualified mcp tool name")
	errNoServer = mcpErr("mcp server not connected")
)
