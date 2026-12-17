package team

import "github.com/handline/handline/go/data/db"

// This file is the reads that say which arranged office is short of a desk (go/internal/office).

// DeskAgent is an agent with a desk of its own in its workspace's office, and the person who added it.
type DeskAgent struct {
	ID          int64
	Name, Owner string
}

// DeskAgents is ws's agents that have a desk of their own, in the order they joined: a temp sits by the agent it helps.
func DeskAgents(q db.Q, ws int64) ([]DeskAgent, error) {
	rows, err := q.Query("SELECT id, name, owner FROM agents WHERE workspace = ? AND hired_from IS NULL ORDER BY id", ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeskAgent
	for rows.Next() {
		var a DeskAgent
		if err := rows.Scan(&a.ID, &a.Name, &a.Owner); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// ShortOffices is the workspaces whose arranged office has fewer desks than they have DeskAgents.
func ShortOffices(q db.Q) ([]int64, error) {
	rows, err := q.Query(`SELECT o.workspace FROM office_layouts o WHERE o.layout IS NOT NULL
		AND (SELECT COUNT(*) FROM agents a WHERE a.workspace = o.workspace AND a.hired_from IS NULL) >
			(SELECT COUNT(*) FROM json_each(o.layout, '$.pieces') WHERE json_extract(value, '$.kind') = 'desk')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var ws int64
		if err := rows.Scan(&ws); err != nil {
			return nil, err
		}
		out = append(out, ws)
	}
	return out, rows.Err()
}

// DeskDeclined is whether a desk the daemon put in ws's office was taken back after version reset and nobody joined since: newest, the
// team's newest agent, was in it then (office_changes.desk_upto).
func DeskDeclined(q db.Q, ws, reset, newest int64) (bool, error) {
	var n int
	err := q.QueryRow(`SELECT COUNT(*) FROM office_changes WHERE workspace = ? AND version > ? AND desk_upto >= ? AND undone_by IS NULL
		AND json_extract(touched, '$[0].after') IS NULL`, ws, reset, newest).Scan(&n)
	return n > 0, err
}
