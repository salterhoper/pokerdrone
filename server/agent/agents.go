package agent

import (
	"context"
	"fmt"

	"pokerdrone/llm"
	"pokerdrone/model"
)

// runLoop drives a single agent session: repeated model calls, executing tool
// calls until the model stops requesting tools or maxSteps is hit. Returns
// whether the overall goal was proven during the session.
func (ts *ToolSet) runLoop(ctx context.Context, p llm.Provider, rc runCtx, opts RunOpts, system, user string, maxSteps int) (bool, error) {
	// Augment the system prompt with per-agent extra instructions and the
	// catalog of skills available to this run.
	system = ts.buildSystem(ctx, system, opts)
	specs := ts.specsFor(ctx, rc, opts)

	msgs := []llm.Message{{Role: llm.RoleUser, Content: user}}
	proven := false

	for step := 0; step < maxSteps; step++ {
		if ctx.Err() != nil {
			return proven, ctx.Err()
		}
		resp, err := p.Chat(ctx, llm.ChatRequest{
			Model: opts.Model, System: system, Messages: msgs, Tools: specs, MaxTokens: 2048,
		})
		if err != nil {
			return proven, fmt.Errorf("%s llm: %w", rc.role, err)
		}

		if resp.Content != "" {
			ts.d.Bus.Emit(rc.taskID, rc.role, trunc(resp.Content, 240), map[string]any{"worker_id": rc.workerID})
		}

		msgs = append(msgs, llm.Message{Role: llm.RoleAssistant, Content: resp.Content, ToolCalls: resp.ToolCalls})

		if len(resp.ToolCalls) == 0 {
			break // agent finished its turn
		}

		for _, call := range resp.ToolCalls {
			result, done, derr := ts.Dispatch(ctx, rc, call)
			if derr != nil {
				result = "error: " + derr.Error()
			}
			if done {
				proven = true
			}
			msgs = append(msgs, llm.Message{Role: llm.RoleTool, ToolCallID: call.ID, Content: result})
		}
		if proven {
			break
		}
	}
	return proven, nil
}

// RunGoals extracts scope and seeds assets for a new task.
func (ts *ToolSet) RunGoals(ctx context.Context, p llm.Provider, taskID, projectID string, opts RunOpts) error {
	rc := runCtx{taskID: taskID, projectID: projectID, role: "goals", autonomous: opts.Autonomous, mcpServers: opts.MCPServers}
	task, _ := ts.d.Store.GetTask(ctx, taskID)
	user := fmt.Sprintf("Task goal:\n%s\n\nExtract scope and seed assets now.", task.Goal)
	_, err := ts.runLoop(ctx, p, rc, opts, goalsSystem, user, 6)
	return err
}

// RunPlanner wakes the planner for one round. Returns whether the goal was proven.
func (ts *ToolSet) RunPlanner(ctx context.Context, p llm.Provider, taskID, projectID string, opts RunOpts) (bool, error) {
	rc := runCtx{taskID: taskID, projectID: projectID, role: "planner", autonomous: opts.Autonomous, mcpServers: opts.MCPServers}
	user := "Plan the next round. Call graph_overview first, then add_intent for each concrete next step (or none), or prove_goal if the goal is already achieved."
	return ts.runLoop(ctx, p, rc, opts, plannerSystem, user, 8)
}

// RunWorker executes one claimed intent. Returns whether the goal was proven.
func (ts *ToolSet) RunWorker(ctx context.Context, p llm.Provider, taskID, projectID, workerID string, intent model.ExplorationNode, opts RunOpts) (bool, error) {
	rc := runCtx{taskID: taskID, projectID: projectID, intentID: intent.ID, workerID: workerID, role: "worker",
		autonomous: opts.Autonomous, mcpServers: opts.MCPServers}
	detail := ""
	if intent.Content != nil {
		if d, ok := intent.Content["detail"].(string); ok {
			detail = d
		}
	}
	user := fmt.Sprintf("Your assigned intent:\nTITLE: %s\nDETAIL: %s\n\nExecute it now against in-scope targets.", intent.Title, detail)
	proven, err := ts.runLoop(ctx, p, rc, opts, workerSystem, user, 14)
	// Mark the intent finished regardless of outcome so the pool advances.
	_ = ts.d.Store.UpdateNodeStatus(ctx, intent.ID, model.IntentDone)
	return proven, err
}
