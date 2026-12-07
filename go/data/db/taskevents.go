package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

const (
	eventCols    = "id, ts, agent, COALESCE(payload, '')"
	taskEventSQL = "SELECT " + eventCols + " FROM events WHERE kind = ? AND " + eventTask + " = ? ORDER BY id"
)

// DoingTask is the task the agent is doing now (its current task, held and doing), 0 for none.
func DoingTask(q Q, agent string) (int64, error) {
	cur, held, err := CurrentTask(q, agent)
	if err != nil || !held {
		return 0, err
	}
	doing, err := IsDoing(q, cur)
	if err != nil || !doing {
		return 0, err
	}
	return cur, nil
}

type taskEvent struct {
	id, at  int64
	agent   string
	payload map[string]any
}

func taskEvents(q Q, kind string, tid int64) ([]taskEvent, error) {
	rows, err := q.Query(taskEventSQL, kind, tid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []taskEvent
	for rows.Next() {
		var e taskEvent
		var p string
		if err := rows.Scan(&e.id, &e.at, &e.agent, &p); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(p), &e.payload) != nil {
			e.payload = map[string]any{}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func payloadStr(p map[string]any, k string) string {
	s, _ := p[k].(string)
	return s
}

func payloadNum(p map[string]any, k string) int64 {
	f, _ := p[k].(float64)
	return int64(f)
}

// OpenedAsDraft is whether the task was opened as a draft (task.new draft): a story's sub-task.
func OpenedAsDraft(q Q, tid int64) (bool, error) {
	var n int
	err := q.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'task_new' AND "+eventTask+" = ? AND json_extract(payload, '$.draft') = 1", tid).Scan(&n)
	return n > 0, err
}

// StoryBranch is the branch a story's sub-task is committed on, <assignee>-T<n> by the name of the agent that owns it, so it follows a
// new assignee; "" for a task not opened as a draft or not owned by an agent.
func StoryBranch(q Q, tid int64) (string, error) {
	if draft, err := OpenedAsDraft(q, tid); err != nil || !draft {
		return "", err
	}
	var name string
	err := q.QueryRow("SELECT a.name FROM tasks t JOIN agents a ON 'a' || a.id = t.owner WHERE t.id = ?", tid).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s-T%d", name, tid), nil
}
