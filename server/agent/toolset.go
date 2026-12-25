// Package agent implements the goals, planner, and worker roles plus the ToolSet
// that exposes both graphs (and gated execution) to the LLM.
package agent

import (
	"fmt"
	"regexp"
	"strings"

	"pokerdrone/db"
	"pokerdrone/events"
	"pokerdrone/mcp"
	"pokerdrone/tools"
)

// Deps are the shared services every agent role needs.
type Deps struct {
	Store *db.Store
	Bus   *events.Bus
	Exec  *tools.Executor
	MCP   *mcp.Manager // optional: nil disables MCP tools
}

// RunOpts carry per-task behaviour resolved by the engine (autonomous mode,
// model override, and skill / MCP-server filters).
type RunOpts struct {
	Autonomous  bool
	Model       string   // model override passed through to the provider
	SystemExtra string   // per-agent extra instructions appended to the role prompt
	Skills      []string // skill-name allow-list (empty = all enabled)
	MCPServers  []string // mcp-server allow-list (empty = all enabled)
}

// runCtx carries the identity of the current agent invocation.
type runCtx struct {
	taskID     string
	projectID  string
	intentID   string // empty for planner/goals
	workerID   string
	role       string // goals | planner | worker
	autonomous bool
	mcpServers []string
}

// ToolSet dispatches tool calls for a given role.
type ToolSet struct{ d Deps }

func NewToolSet(d Deps) *ToolSet { return &ToolSet{d: d} }

// ---- JSON-schema helpers ----

func obj(props map[string]any, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}
func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }

// ---- Tool argument access ----

func argStr(call map[string]any, key string) string {
	if v, ok := call[key]; ok {
		if s, ok := v.(string); ok {
			return s
		}
		return fmt.Sprintf("%v", v)
	}
	return ""
}

// ---- Target extraction for gating ----

var (
	reURL    = regexp.MustCompile(`https?://[^\s"'|;]+`)
	reDomain = regexp.MustCompile(`\b[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+\b`)
	reIP     = regexp.MustCompile(`\b\d{1,3}(\.\d{1,3}){3}\b`)
)

// extractTargets heuristically finds network targets in a command for scope gating.
func extractTargets(s string) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(t string) {
		t = strings.TrimSpace(t)
		if t == "" {
			return
		}
		if _, ok := seen[t]; ok {
			return
		}
		seen[t] = struct{}{}
		out = append(out, t)
	}
	for _, m := range reURL.FindAllString(s, -1) {
		add(m)
	}
	for _, m := range reIP.FindAllString(s, -1) {
		add(m)
	}
	for _, m := range reDomain.FindAllString(strings.ToLower(s), -1) {
		// skip things that are clearly flags or filenames handled elsewhere
		add(m)
	}
	return out
}
