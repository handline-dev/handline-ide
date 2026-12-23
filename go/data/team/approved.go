package team

import (
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
)

// ApprovedTasksOf are the tasks agent, or a temp of it, made Ready and a person (not db.AutoVerdictBy) gave an OK verdict, task except
// left out: the agent's record of work a person looked at.
func ApprovedTasksOf(q db.Q, agent string, except int64) ([]int64, error) {
	me, err := paths.KnowsAs(q, agent)
	if err != nil {
		return nil, err
	}
	finishes, err := okdFinishes(q, except)
	if err != nil {
		return nil, err
	}
	whose := map[string]string{}
	var out []int64
	for _, f := range finishes {
		k, seen := whose[f.by]
		if !seen {
			if k, err = paths.KnowsAs(q, f.by); err != nil {
				return nil, err
			}
			whose[f.by] = k
		}
		if k == me && !slices.Contains(out, f.task) {
			out = append(out, f.task)
		}
	}
	return out, nil
}

// finish is a task made Ready, and who made the Ready.
type finish struct {
	task int64
	by   string
}

// okdFinishes are the Readies a person's OK verdict of the same task came after, task except left out: a Ready made after the OK
// takes no part of it.
func okdFinishes(q db.Q, except int64) ([]finish, error) {
	const task, verdict sqltext.SQL = "CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END",
		"CASE WHEN json_valid(payload) THEN json_extract(payload, '$.verdict') END"
	rows, err := q.Query(string(`SELECT DISTINCT `+task+`, agent FROM events r WHERE kind = ? AND `+task+` != ?
		AND EXISTS (SELECT 1 FROM events WHERE kind = ? AND agent != ? AND `+verdict+` = ? AND `+task+` = `+sqltext.ReplaceAll(task, "payload", "r.payload")+` AND id > r.id)`),
		db.ReadyKind, except, db.VerdictKind, db.AutoVerdictBy, db.VerdictOK)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []finish
	for rows.Next() {
		var f finish
		if err := rows.Scan(&f.task, &f.by); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}
