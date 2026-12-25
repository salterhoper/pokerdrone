package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"pokerdrone/guard"
	"pokerdrone/llm"
	"pokerdrone/model"
)

// Specs returns the tool specs available to a role.
func (ts *ToolSet) Specs(role string) []llm.ToolSpec {
	read := []llm.ToolSpec{
		{Name: "graph_overview", Description: "Summary of the task's goal, scope, intents, assets, facts and findings so far.", Parameters: obj(map[string]any{})},
		{Name: "list_assets", Description: "List discovered assets (hosts, services, endpoints) for the task's project.", Parameters: obj(map[string]any{})},
		{Name: "list_findings", Description: "List findings recorded for the task.", Parameters: obj(map[string]any{})},
	}
	scope := llm.ToolSpec{Name: "add_task_scope", Description: "Add an allow or block scope rule (domain, host, or CIDR). Block overrides allow.",
		Parameters: obj(map[string]any{"kind": str("allow or block"), "pattern": str("domain/host/CIDR, e.g. example.com or 10.0.0.0/24")}, "kind", "pattern")}
	insertAsset := llm.ToolSpec{Name: "insert_asset", Description: "Record a discovered asset into the asset graph.",
		Parameters: obj(map[string]any{"type": str("root_domain|subdomain|ip|service|app|endpoint"), "value": str("the asset value"), "note": str("optional context")}, "type", "value")}
	prove := llm.ToolSpec{Name: "prove_goal", Description: "Declare the task goal proven/achieved with a summary of evidence. Ends the task.",
		Parameters: obj(map[string]any{"summary": str("what was proven and the supporting evidence")}, "summary")}

	switch role {
	case "goals":
		return append(read, scope, insertAsset,
			llm.ToolSpec{Name: "done_decomposing", Description: "Signal that scope extraction and goal setup are complete.", Parameters: obj(map[string]any{})})
	case "planner":
		return append(read, scope, prove,
			llm.ToolSpec{Name: "add_intent", Description: "Create ONE next exploration intent for a worker to execute. Emit only concrete, in-scope next steps whose prerequisites are met. Emit none if there is no new direction.",
				Parameters: obj(map[string]any{"title": str("short imperative title"), "detail": str("what to do and why, referencing known assets/facts")}, "title", "detail")})
	case "worker":
		return append(read,
			insertAsset, scope, prove,
			llm.ToolSpec{Name: "add_fact", Description: "Record a fact learned from tool output.",
				Parameters: obj(map[string]any{"title": str("short fact"), "detail": str("supporting detail")}, "title")},
			llm.ToolSpec{Name: "add_finding", Description: "Record a security finding (potential vulnerability/misconfig).",
				Parameters: obj(map[string]any{"title": str("finding title"), "severity": str("info|low|medium|high|critical"), "detail": str("evidence and impact")}, "title", "severity")},
			llm.ToolSpec{Name: "search_worker_traces", Description: "Search other workers' execution steps in this task.",
				Parameters: obj(map[string]any{"query": str("text to search for")}, "query")},
			llm.ToolSpec{Name: "run_bash", Description: "Run a shell command on the server (recon/testing). Out-of-scope targets and destructive commands require human approval.",
				Parameters: obj(map[string]any{"command": str("the shell command")}, "command")},
			llm.ToolSpec{Name: "run_nmap", Description: "Scan a single in-scope target with nmap.",
				Parameters: obj(map[string]any{"target": str("host or IP (must be in scope)"), "args": str("optional extra nmap args, e.g. -sV -p 1-1000")}, "target")},
			llm.ToolSpec{Name: "http_request", Description: "Make one HTTP request to an in-scope URL.",
				Parameters: obj(map[string]any{"method": str("GET|POST|..."), "url": str("full URL (must be in scope)"), "body": str("optional request body")}, "url")},
		)
	}
	return read
}

// Dispatch executes a tool call and returns a text result for the model. The
// bool return is true when the task goal has been proven (task is done).
func (ts *ToolSet) Dispatch(ctx context.Context, rc runCtx, call llm.ToolCall) (string, bool, error) {
	a := call.Arguments
	switch call.Name {

	case "graph_overview":
		return ts.graphOverview(ctx, rc), false, nil
	case "list_assets":
		return ts.listAssets(ctx, rc), false, nil
	case "list_findings":
		return ts.listFindings(ctx, rc), false, nil

	case "add_task_scope":
		kind := strings.ToLower(argStr(a, "kind"))
		if kind != model.ScopeAllow && kind != model.ScopeBlock {
			return "error: kind must be 'allow' or 'block'", false, nil
		}
		if _, err := ts.d.Store.AddScopeRule(ctx, rc.taskID, kind, argStr(a, "pattern")); err != nil {
			return "", false, err
		}
		ts.d.Bus.Emit(rc.taskID, "status", fmt.Sprintf("scope %s %s", kind, argStr(a, "pattern")), nil)
		return "scope rule added", false, nil

	case "insert_asset":
		asset, err := ts.d.Store.InsertAsset(ctx, rc.projectID, argStr(a, "type"), argStr(a, "value"),
			map[string]any{"note": argStr(a, "note")})
		if err != nil {
			return "", false, err
		}
		if rc.intentID != "" {
			_ = ts.d.Store.CreateAnchor(ctx, rc.taskID, rc.intentID, asset.ID)
		}
		ts.d.Bus.Emit(rc.taskID, "asset", fmt.Sprintf("%s: %s", asset.Type, asset.Value), map[string]any{"asset_id": asset.ID})
		return "asset recorded id=" + asset.ID, false, nil

	case "add_fact":
		n, err := ts.d.Store.CreateNode(ctx, rc.taskID, model.NodeFact, "recorded", argStr(a, "title"),
			map[string]any{"detail": argStr(a, "detail")})
		if err != nil {
			return "", false, err
		}
		if rc.intentID != "" {
			_ = ts.d.Store.CreateEdge(ctx, rc.taskID, n.ID, rc.intentID, model.EdgeDerivedFrom)
		}
		ts.d.Bus.Emit(rc.taskID, "fact", argStr(a, "title"), nil)
		return "fact recorded", false, nil

	case "add_finding":
		n, err := ts.d.Store.CreateNode(ctx, rc.taskID, model.NodeFinding, "open", argStr(a, "title"),
			map[string]any{"severity": argStr(a, "severity"), "detail": argStr(a, "detail")})
		if err != nil {
			return "", false, err
		}
		if rc.intentID != "" {
			_ = ts.d.Store.CreateEdge(ctx, rc.taskID, rc.intentID, n.ID, model.EdgeYields)
		}
		ts.d.Bus.Emit(rc.taskID, "finding", fmt.Sprintf("[%s] %s", argStr(a, "severity"), argStr(a, "title")), nil)
		return "finding recorded", false, nil

	case "add_intent":
		n, err := ts.d.Store.CreateNode(ctx, rc.taskID, model.NodeIntent, model.IntentPending, argStr(a, "title"),
			map[string]any{"detail": argStr(a, "detail")})
		if err != nil {
			return "", false, err
		}
		ts.d.Bus.Emit(rc.taskID, "planner", "new intent: "+argStr(a, "title"), map[string]any{"intent_id": n.ID})
		return "intent created id=" + n.ID, false, nil

	case "prove_goal":
		n, err := ts.d.Store.CreateNode(ctx, rc.taskID, model.NodeFinding, "proved", "GOAL PROVEN",
			map[string]any{"summary": argStr(a, "summary")})
		if err != nil {
			return "", false, err
		}
		_ = ts.d.Store.CreateEdge(ctx, rc.taskID, n.ID, n.ID, model.EdgeProves)
		ts.d.Bus.Emit(rc.taskID, "finding", "GOAL PROVEN: "+argStr(a, "summary"), nil)
		return "goal proven; task will complete", true, nil

	case "search_worker_traces":
		steps, err := ts.d.Store.SearchSteps(ctx, rc.taskID, argStr(a, "query"), rc.intentID)
		if err != nil {
			return "", false, err
		}
		if len(steps) == 0 {
			return "no matching traces", false, nil
		}
		var sb strings.Builder
		for _, s := range steps {
			fmt.Fprintf(&sb, "- [%s] %s => %s\n", s.Tool, trunc(s.Input, 120), trunc(s.Output, 200))
		}
		return sb.String(), false, nil

	case "run_bash":
		cmd := argStr(a, "command")
		return ts.gatedExec(ctx, rc, "run_bash", cmd, extractTargets(cmd), func(c context.Context) (string, error) {
			return ts.d.Exec.RunBash(c, cmd)
		})

	case "run_nmap":
		target := argStr(a, "target")
		cmdline := "nmap " + argStr(a, "args") + " " + target
		return ts.gatedExec(ctx, rc, "run_nmap", cmdline, []string{target}, func(c context.Context) (string, error) {
			return ts.d.Exec.RunNmap(c, target, argStr(a, "args"))
		})

	case "http_request":
		url := argStr(a, "url")
		method := argStr(a, "method")
		body := argStr(a, "body")
		cmdline := fmt.Sprintf("http %s %s", method, url)
		return ts.gatedExec(ctx, rc, "http_request", cmdline, []string{url}, func(c context.Context) (string, error) {
			return ts.d.Exec.HTTPRequest(c, method, url, body)
		})

	case "use_skill":
		return ts.useSkill(ctx, argStr(a, "name")), false, nil

	case "done_decomposing":
		return "ok", false, nil
	}

	// MCP tools are namespaced mcp__<server>__<tool>.
	if ts.d.MCP != nil && strings.HasPrefix(call.Name, "mcp__") {
		out, err := ts.d.MCP.Call(ctx, call.Name, a)
		ts.recordStep(ctx, rc, call.Name, trunc(fmt.Sprintf("%v", a), 200), out)
		ts.d.Bus.Emit(rc.taskID, "worker", "mcp: "+call.Name, map[string]any{"worker_id": rc.workerID})
		if err != nil {
			return out + "\n[error] " + err.Error(), false, nil
		}
		return out, false, nil
	}

	return "unknown tool: " + call.Name, false, nil
}

// useSkill returns the full content of a named, enabled skill.
func (ts *ToolSet) useSkill(ctx context.Context, name string) string {
	skills, err := ts.d.Store.ListSkills(ctx)
	if err != nil {
		return "error loading skills"
	}
	for _, s := range skills {
		if s.Enabled && strings.EqualFold(s.Name, name) {
			return fmt.Sprintf("SKILL %s\n%s", s.Name, s.Content)
		}
	}
	return "no enabled skill named " + name
}

// gatedExec applies the scope/approval gate, records the step, and runs the action.
func (ts *ToolSet) gatedExec(ctx context.Context, rc runCtx, tool, cmdline string, targets []string, run func(context.Context) (string, error)) (string, bool, error) {
	rules, err := ts.d.Store.ListScopeRules(ctx, rc.taskID)
	if err != nil {
		return "", false, err
	}
	decision := guard.Evaluate(rules, tool, cmdline, targets)
	if decision.NeedsApproval && rc.autonomous {
		// Autonomous mode: the operator relaxed the gate for this task. Run
		// without waiting for approval, but record the bypass transparently.
		ts.d.Bus.Emit(rc.taskID, "status", "autonomous: ran gated action without approval: "+decision.Reason,
			map[string]any{"command": cmdline})
		decision.NeedsApproval = false
	}
	if decision.NeedsApproval {
		ap, err := ts.d.Store.CreateApproval(ctx, rc.taskID, rc.intentID, tool, cmdline, decision.Reason)
		if err != nil {
			return "", false, err
		}
		ts.d.Bus.Emit(rc.taskID, "approval", "approval required: "+decision.Reason,
			map[string]any{"approval_id": ap.ID, "command": cmdline})
		status := ts.waitApproval(ctx, ap.ID)
		if status != model.ApprovalApproved {
			ts.recordStep(ctx, rc, tool, cmdline, "BLOCKED ("+status+"): "+decision.Reason)
			return fmt.Sprintf("BLOCKED: %s (status=%s). Do not retry this exact action; choose an in-scope alternative.", decision.Reason, status), false, nil
		}
		ts.d.Bus.Emit(rc.taskID, "approval", "approved: "+cmdline, map[string]any{"approval_id": ap.ID})
	}

	out, runErr := run(ctx)
	result := out
	if runErr != nil {
		result = out + "\n[error] " + runErr.Error()
	}
	ts.recordStep(ctx, rc, tool, cmdline, result)
	ts.d.Bus.Emit(rc.taskID, "worker", fmt.Sprintf("%s: %s", tool, trunc(cmdline, 120)),
		map[string]any{"worker_id": rc.workerID})
	return result, false, nil
}

func (ts *ToolSet) recordStep(ctx context.Context, rc runCtx, tool, input, output string) {
	no, _ := ts.d.Store.NextStepNo(ctx, rc.taskID)
	_, _ = ts.d.Store.AddWorkerStep(ctx, model.WorkerStep{
		TaskID: rc.taskID, IntentID: rc.intentID, WorkerID: rc.workerID,
		StepNo: no, Tool: tool, Input: input, Output: output,
	})
}

// waitApproval polls for a decision up to ~2 minutes. Human-in-the-loop via the app.
func (ts *ToolSet) waitApproval(ctx context.Context, approvalID string) string {
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return model.ApprovalPending
		case <-time.After(2 * time.Second):
		}
		ap, err := ts.d.Store.GetApproval(ctx, approvalID)
		if err != nil {
			return model.ApprovalPending
		}
		if ap.Status != model.ApprovalPending {
			return ap.Status
		}
	}
	return model.ApprovalPending
}

// ---- read helpers ----

func (ts *ToolSet) graphOverview(ctx context.Context, rc runCtx) string {
	task, _ := ts.d.Store.GetTask(ctx, rc.taskID)
	rules, _ := ts.d.Store.ListScopeRules(ctx, rc.taskID)
	nodes, _ := ts.d.Store.ListNodes(ctx, rc.taskID)
	assets, _ := ts.d.Store.ListAssetsByProject(ctx, rc.projectID)

	counts := map[string]int{}
	var intents, facts, findings []string
	for _, n := range nodes {
		counts[n.Type]++
		switch n.Type {
		case model.NodeIntent:
			intents = append(intents, fmt.Sprintf("  - [%s] %s", n.Status, n.Title))
		case model.NodeFact:
			facts = append(facts, "  - "+n.Title)
		case model.NodeFinding:
			findings = append(findings, fmt.Sprintf("  - [%s] %s", n.Status, n.Title))
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "GOAL: %s\nSTATUS: %s\n", task.Goal, task.Status)
	sb.WriteString("SCOPE:\n")
	for _, r := range rules {
		fmt.Fprintf(&sb, "  - %s %s\n", r.Kind, r.Pattern)
	}
	if len(rules) == 0 {
		sb.WriteString("  (none yet — nothing is in scope until an allow rule exists)\n")
	}
	fmt.Fprintf(&sb, "COUNTS: intents=%d facts=%d findings=%d assets=%d\n",
		counts[model.NodeIntent], counts[model.NodeFact], counts[model.NodeFinding], len(assets))
	if len(intents) > 0 {
		sb.WriteString("INTENTS:\n" + strings.Join(intents, "\n") + "\n")
	}
	if len(facts) > 0 {
		sb.WriteString("FACTS:\n" + strings.Join(facts, "\n") + "\n")
	}
	if len(findings) > 0 {
		sb.WriteString("FINDINGS:\n" + strings.Join(findings, "\n") + "\n")
	}
	return sb.String()
}

func (ts *ToolSet) listAssets(ctx context.Context, rc runCtx) string {
	assets, _ := ts.d.Store.ListAssetsByProject(ctx, rc.projectID)
	if len(assets) == 0 {
		return "no assets yet"
	}
	b, _ := json.MarshalIndent(assets, "", "  ")
	return string(b)
}

func (ts *ToolSet) listFindings(ctx context.Context, rc runCtx) string {
	nodes, _ := ts.d.Store.ListNodes(ctx, rc.taskID)
	var out []model.ExplorationNode
	for _, n := range nodes {
		if n.Type == model.NodeFinding {
			out = append(out, n)
		}
	}
	if len(out) == 0 {
		return "no findings yet"
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	return string(b)
}

func trunc(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
