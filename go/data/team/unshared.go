package team

import (
	"github.com/handline/handline/go/data/db"
)

// This file is the reads behind the sessions a machine runs for a person it does not share with (go/internal/nodes).

// OpenedSession is a session the master opened on a machine: the agent as node_sessions keeps it, and when it opened (unix seconds).
type OpenedSession struct {
	Agent string
	Since int64
}

// SessionsOpenedOn is the sessions the master opened on node, oldest first.
func SessionsOpenedOn(q db.Q, node string) ([]OpenedSession, error) {
	rows, err := q.Query("SELECT agent, opened_at FROM node_sessions WHERE node = ? ORDER BY opened_at, agent", node)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OpenedSession
	for rows.Next() {
		var s OpenedSession
		if err := rows.Scan(&s.Agent, &s.Since); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// AgentOwner is the person who owns agent (its id); "" when it has none.
func AgentOwner(q db.Q, id int64) (string, error) {
	return textOrNone(q, "SELECT owner FROM agents WHERE id = ?", id)
}

// PersonName is the name the person with id goes by on the board; "" when it has none.
func PersonName(q db.Q, id int64) string {
	var name string
	if q.QueryRow("SELECT display_name FROM people WHERE id = ?", id).Scan(&name) != nil {
		return ""
	}
	return name
}
