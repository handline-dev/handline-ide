package db

import "github.com/handline/handline/go/kit/sqltext"

// OpenSession is an agent's session open on a machine: Terminal is its handle, and Working that its state row says it is in a turn.
type OpenSession struct {
	Agent, Terminal string
	Working         bool
}

const openHere = " WHERE terminal != '' AND COALESCE(closed_at, 0) = 0"

// OpenSessionsHere is the agents' sessions open on this machine, by agent.
func OpenSessionsHere(q Q) ([]OpenSession, error) {
	return openSessions(q, "SELECT agent, terminal, state = 'RUNNING' FROM agent_state"+openHere+" AND instr(terminal, ':') = 0 ORDER BY agent")
}

// OpenSessionsOn is the agents' sessions on the runner node, by agent.
func OpenSessionsOn(q Q, node string) ([]OpenSession, error) {
	return openSessions(q, `SELECT s.agent, COALESCE(a.terminal, ''), COALESCE(a.state = 'RUNNING' AND COALESCE(a.closed_at, 0) = 0, 0)
		FROM node_sessions s LEFT JOIN agent_state a ON a.agent = s.agent WHERE s.node = ? ORDER BY s.agent`, node)
}

// OpenSessions is the agents' sessions open on any machine, by agent.
func OpenSessions(q Q) ([]OpenSession, error) {
	return openSessions(q, "SELECT agent, terminal, state = 'RUNNING' FROM agent_state"+openHere+" ORDER BY agent")
}

func openSessions(q Q, query sqltext.SQL, args ...any) ([]OpenSession, error) {
	rows, err := q.Query(string(query), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []OpenSession
	for rows.Next() {
		var s OpenSession
		if err := rows.Scan(&s.Agent, &s.Terminal, &s.Working); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
