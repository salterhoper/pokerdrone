package agent

import (
	"context"
	"fmt"

	"pocketautopilot/llm"
	"pocketautopilot/model"
)

// runLoop drives a single agent session: repeated model calls, executing tool
// calls until the model stops requesting tools or maxSteps is hit. Returns
// whether the overall goal was proven during the session.
func (ts *ToolSet) runLoop(ctx context.Context, p llm.Provider, rc runCtx, system, user string, maxSteps int) (bool, error) {
	msgs := []llm.Message{{Role: llm.RoleUser, Content: user}}
	specs := ts.Specs(rc.role)
	proven := false

	for step := 0; step < maxSteps; step++ {
		if ctx.Err() != nil {
			return proven, ctx.Err()
		}
		resp, err := p.Chat(ctx, llm.ChatRequest{
			System: system, Messages: msgs, Tools: specs, MaxTokens: 2048,
		})
		if err != nil {
			return proven, fmt.Errorf("%s llm: %w", rc.role, err)
		}

		if resp.Content != "" {
			ts.d.Bus.Emit(rc.taskID, rc.role, trunc(resp.Content, 240), map[string]any{"worker_id": rc.workerID})
		}

		// Record the assistant turn (text + any tool calls).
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
func (ts *ToolSet) RunGoals(ctx context.Context, p llm.Provider, taskID, projectID, goal string) error {
	rc := runCtx{taskID: taskID, projectID: projectID, role: "goals"}
	user := fmt.Sprintf("Task goal:\n%s\n\nExtract scope and seed assets now.", goal)
	_, err := ts.runLoop(ctx, p, rc, goalsSystem, user, 6)
	return err
}

// RunPlanner wakes the planner for one round. Returns whether the goal was proven.
func (ts *ToolSet) RunPlanner(ctx context.Context, p llm.Provider, taskID, projectID string) (bool, error) {
	rc := runCtx{taskID: taskID, projectID: projectID, role: "planner"}
	user := "Plan the next round. Call graph_overview first, then add_intent for each concrete next step (or none), or prove_goal if the goal is already achieved."
	return ts.runLoop(ctx, p, rc, plannerSystem, user, 8)
}

// RunWorker executes one claimed intent. Returns whether the goal was proven.
func (ts *ToolSet) RunWorker(ctx context.Context, p llm.Provider, taskID, projectID, workerID string, intent model.ExplorationNode) (bool, error) {
	rc := runCtx{taskID: taskID, projectID: projectID, intentID: intent.ID, workerID: workerID, role: "worker"}
	detail := ""
	if intent.Content != nil {
		if d, ok := intent.Content["detail"].(string); ok {
			detail = d
		}
	}
	user := fmt.Sprintf("Your assigned intent:\nTITLE: %s\nDETAIL: %s\n\nExecute it now against in-scope targets.", intent.Title, detail)
	proven, err := ts.runLoop(ctx, p, rc, workerSystem, user, 14)
	// Mark the intent finished regardless of outcome so the pool advances.
	_ = ts.d.Store.UpdateNodeStatus(ctx, intent.ID, model.IntentDone)
	return proven, err
}
