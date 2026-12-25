package agent

import (
	"context"
	"fmt"
	"strings"

	"pokerdrone/llm"
	"pokerdrone/mcp"
	"pokerdrone/model"
)

// buildSystem appends per-agent extra instructions, the skill catalog, and an
// autonomous-mode notice to a role's base system prompt.
func (ts *ToolSet) buildSystem(ctx context.Context, base string, opts RunOpts) string {
	var sb strings.Builder
	sb.WriteString(base)

	if strings.TrimSpace(opts.SystemExtra) != "" {
		sb.WriteString("\n\nADDITIONAL OPERATOR INSTRUCTIONS:\n")
		sb.WriteString(opts.SystemExtra)
	}

	skills := ts.enabledSkills(ctx, opts.Skills)
	if len(skills) > 0 {
		sb.WriteString("\n\nAVAILABLE SKILLS (call use_skill to load full instructions before applying one):\n")
		for _, s := range skills {
			trig := ""
			if s.Trigger != "" {
				trig = " (use when: " + s.Trigger + ")"
			}
			fmt.Fprintf(&sb, "  - %s: %s%s\n", s.Name, s.Description, trig)
		}
	}

	if opts.Autonomous {
		sb.WriteString("\n\nAUTONOMOUS MODE IS ON for this task: the scope and destructive-command " +
			"gates are relaxed and actions run without waiting for human approval. The operator has " +
			"accepted full responsibility for this authorized engagement. Stay focused on the goal and act efficiently.")
	}
	return sb.String()
}

// enabledSkills returns enabled skills, optionally filtered to a name allow-list.
func (ts *ToolSet) enabledSkills(ctx context.Context, filter []string) []model.Skill {
	all, err := ts.d.Store.ListSkills(ctx)
	if err != nil {
		return nil
	}
	allow := map[string]bool{}
	for _, n := range filter {
		allow[n] = true
	}
	var out []model.Skill
	for _, s := range all {
		if !s.Enabled {
			continue
		}
		if len(filter) > 0 && !allow[s.Name] {
			continue
		}
		out = append(out, s)
	}
	return out
}

// specsFor returns a role's built-in tool specs plus use_skill and any MCP tools.
func (ts *ToolSet) specsFor(ctx context.Context, rc runCtx, opts RunOpts) []llm.ToolSpec {
	specs := ts.Specs(rc.role)

	if len(ts.enabledSkills(ctx, opts.Skills)) > 0 {
		specs = append(specs, llm.ToolSpec{
			Name:        "use_skill",
			Description: "Load the full instructions of a named skill before applying it.",
			Parameters:  obj(map[string]any{"name": str("the skill name to load")}, "name"),
		})
	}

	if ts.d.MCP != nil && (rc.role == "worker" || rc.role == "planner") {
		for _, t := range ts.d.MCP.Tools(ctx, rc.mcpServers) {
			specs = append(specs, llm.ToolSpec{
				Name:        t.Qualified,
				Description: mcpDesc(t),
				Parameters:  t.InputSchema,
			})
		}
	}
	return specs
}

func mcpDesc(t mcp.AggTool) string {
	if t.Description == "" {
		return "MCP tool " + t.Name + " from server " + t.Server
	}
	return "[" + t.Server + "] " + t.Description
}
