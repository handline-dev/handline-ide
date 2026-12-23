package reads

import (
	"context"
	"slices"

	"github.com/handline/handline/go/data/db"
)

// taskTodo is the step count of a task as the agent acting on it gave it: the plan of its current turn when it has one, else the count
// given with its newest progress note. Current and Index are the step in progress, as the plan gives it.
type taskTodo struct {
	Done, Total int
	Current     string
	Index       int
	UpdatedAt   int64
}

// openTodos is the step count of each of tasks (rows with id and acting) whose count was given by the agent acting on it now. This is the one
// place that says which count a task has: a plan of the agent's current turn (its turn began no later than the plan call) wins over the
// progress note's.
func (e *Env) openTodos(tasks []row) (map[int64]taskTodo, error) {
	counts, err := db.TaskTodos(e.DB)
	if err != nil {
		return nil, err
	}
	var agents []string
	for _, t := range tasks {
		if a := t.str("acting"); a != "" && !slices.Contains(agents, a) {
			agents = append(agents, a)
		}
	}
	plans, err := db.PlanTodos(e.DB, agents)
	if err != nil {
		return nil, err
	}
	out := map[int64]taskTodo{}
	turns := map[string]int64{} // when each agent's turn began
	for _, t := range tasks {
		agent := t.str("acting")
		if plan, ok := plans[agent]; ok {
			began, known := turns[agent]
			if !known {
				if err := e.DB.QueryRowContext(context.Background(), "SELECT COALESCE(("+turnBeganSQL+"), 0)", agent).Scan(&began); err != nil {
					return nil, err
				}
				turns[agent] = began
			}
			if plan.At >= began {
				out[t.i("id")] = taskTodo{plan.Done, plan.Total, plan.Current, plan.Index, plan.At}
				continue
			}
		}
		if c := counts[t.i("id")]; c != nil && c.By == agent {
			out[t.i("id")] = taskTodo{Done: c.Done, Total: c.Total, Current: c.Current, UpdatedAt: c.UpdatedAt}
		}
	}
	return out, nil
}

// wire is the todo of a task as task.get tells it.
func (t taskTodo) wire() map[string]any {
	todo := map[string]any{"done": t.Done, "total": t.Total, "current": t.Current, "updated_at": ts(t.UpdatedAt)}
	if t.Index > 0 {
		todo["index"] = t.Index
	}
	return todo
}
