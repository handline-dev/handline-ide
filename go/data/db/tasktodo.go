package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
)

// TaskTodo is the step count the working agent last gave with its progress note on a task (hl progress --done N --of M "note"): what
// task.get answers as todo.
type TaskTodo struct {
	By        string `json:"by"` // the agent that gave it: a count of another agent's is not the working one's
	Done      int    `json:"done"`
	Total     int    `json:"total"`
	Current   string `json:"current"`
	UpdatedAt int64  `json:"updated_at"`
}

func taskTodoKey(tid int64) string { return fmt.Sprintf("progress-todo:%d", tid) }

// SetTaskTodo keeps the count on the task, stamped now; nil clears it (a note with no count).
func SetTaskTodo(q Q, tid int64, todo *TaskTodo) error {
	if todo == nil {
		return ClearMeta(q, taskTodoKey(tid))
	}
	t := *todo
	t.UpdatedAt = Now()
	b, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return SetMeta(q, taskTodoKey(tid), string(b))
}

// ReadTaskTodo is the count kept on the task, nil when none is.
func ReadTaskTodo(q Q, tid int64) (*TaskTodo, error) {
	v, ok, err := Meta(q, taskTodoKey(tid))
	if err != nil || !ok {
		return nil, err
	}
	var t TaskTodo
	if err := json.Unmarshal([]byte(v), &t); err != nil {
		return nil, nil // a row this code did not write is no count
	}
	return &t, nil
}

// TaskTodos is every count kept, by task, in one read.
func TaskTodos(q Q) (map[int64]*TaskTodo, error) {
	rows, err := q.Query("SELECT name, value FROM meta WHERE name >= 'progress-todo:' AND name < 'progress-todo;'") // ';' follows ':'
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]*TaskTodo{}
	for rows.Next() {
		var name string
		var value sql.NullString
		if err := rows.Scan(&name, &value); err != nil {
			return nil, err
		}
		var tid int64
		var t TaskTodo
		if _, err := fmt.Sscanf(name, "progress-todo:%d", &tid); err != nil || json.Unmarshal([]byte(value.String), &t) != nil {
			continue // a row this code did not write is no count
		}
		out[tid] = &t
	}
	return out, rows.Err()
}

// PlanTodo is the count an agent's newest plan gives: the steps done, all of them, the one in progress (its text and its place from 1, none
// when no step is) and when the plan call was made.
type PlanTodo struct {
	Done    int    `json:"done"`
	Total   int    `json:"total"`
	Current string `json:"current,omitempty"`
	Index   int    `json:"index,omitempty"`
	At      int64  `json:"at"`
}

func planTodoKey(agent string) string { return "plan-todo:" + agent }

// SetPlanTodo keeps the agent's newest plan count; nil clears it.
func SetPlanTodo(q Q, agent string, todo *PlanTodo) error {
	if todo == nil {
		return ClearMeta(q, planTodoKey(agent))
	}
	b, err := json.Marshal(todo)
	if err != nil {
		return err
	}
	return SetMeta(q, planTodoKey(agent), string(b))
}

// PlanTodos are the plan counts kept for agents, by agent, in one read.
func PlanTodos(q Q, agents []string) (map[string]PlanTodo, error) {
	names := make([]string, len(agents))
	for i, a := range agents {
		names[i] = planTodoKey(a)
	}
	kept, err := Metas(q, names)
	out := map[string]PlanTodo{}
	for _, a := range agents {
		var t PlanTodo
		if json.Unmarshal([]byte(kept[planTodoKey(a)]), &t) == nil && t.Total > 0 {
			out[a] = t
		}
	}
	return out, err
}
