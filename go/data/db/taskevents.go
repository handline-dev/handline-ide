package db

import (
	"encoding/json"
)

// LessonKind is the task event a lesson add writes when it names a task.
const LessonKind = "lesson"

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

// LastTaskEvent is the newest event of kind about task tid: who wrote it and its payload; ok false when there is none.
func LastTaskEvent(q Q, kind string, tid int64) (agent string, payload map[string]any, ok bool, err error) {
	events, err := taskEvents(q, kind, tid)
	if err != nil || len(events) == 0 {
		return "", nil, false, err
	}
	last := events[len(events)-1]
	return last.agent, last.payload, true, nil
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

// TaskResumeNotice reports whether request rid is the daemon's reminder to resume task tid.
func TaskResumeNotice(q Q, tid, rid int64) (bool, error) {
	var found int
	err := q.QueryRow("SELECT EXISTS(SELECT 1 FROM events WHERE kind = 'task_resume_notice' AND "+eventTask+" = ? AND json_extract(payload, '$.request_id') = ?)", tid, rid).Scan(&found)
	return found != 0, err
}
