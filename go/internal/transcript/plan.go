package transcript

import (
	"strings"

	"github.com/handline/handline/go/data/db"
)

// The tools whose call is an agent's plan: Claude's TodoWrite and Codex's update_plan.
const (
	claudePlan = "TodoWrite"
	codexPlan  = "update_plan"
)

// PlanTools are the names of the plan tools, as a tool_use row keeps them.
var PlanTools = []string{claudePlan, codexPlan}

// PlanStep is one step of a plan: its text, and its status (pending, in_progress or completed).
type PlanStep struct{ Text, Status string }

// PlanSteps are the steps a plan call gave, read from its input by allowlist (text and status only): Claude's `todos` (content, status)
// or Codex's `plan` (step, status). Nil for a call of another tool and for a call with no step.
func PlanSteps(tool string, input map[string]any) []PlanStep {
	list, textKey := "todos", "content"
	switch tool {
	case claudePlan:
	case codexPlan:
		list, textKey = "plan", "step"
	default:
		return nil
	}
	items, _ := input[list].([]any)
	var steps []PlanStep
	for _, item := range items {
		m, _ := item.(map[string]any)
		text, _ := m[textKey].(string)
		if text = strings.TrimSpace(text); text == "" {
			continue
		}
		status, _ := m["status"].(string)
		switch status {
		case "in_progress", "completed":
		default:
			status = "pending"
		}
		steps = append(steps, PlanStep{text, status})
	}
	return steps
}

// planTodo is the count a plan gives the task its agent works on: the steps done, all of them, and the one in progress.
func planTodo(steps []PlanStep, at int64) db.PlanTodo {
	todo := db.PlanTodo{Total: len(steps), At: at}
	for i, s := range steps {
		switch {
		case s.Status == "completed":
			todo.Done++
		case s.Status == "in_progress" && todo.Index == 0:
			todo.Current, todo.Index = s.Text, i+1
		}
	}
	return todo
}

// keepPlan keeps the count of the plan that row r (a main-thread call) made, as the agent's newest, and clears it for a call with no step.
func keepPlan(q db.Q, agent string, at int64, r Row) error {
	if r.Kind != "tool_use" || r.Body["parent"] != nil {
		return nil
	}
	use, _ := r.Body["tool_use"].(map[string]any)
	tool, _ := use["tool"].(string)
	if tool != claudePlan && tool != codexPlan {
		return nil
	}
	input, _ := use["input"].(map[string]any)
	steps := PlanSteps(tool, input)
	if len(steps) == 0 {
		return db.SetPlanTodo(q, agent, nil)
	}
	todo := planTodo(steps, at)
	return db.SetPlanTodo(q, agent, &todo)
}
