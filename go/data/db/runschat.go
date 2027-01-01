package db

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/kit/sqltext"
)

// stateNumber is the one number query reads of agent's row, 0 for an agent with no row.
func stateNumber(q Q, agent string, query sqltext.SQL) (int64, error) {
	var v int64
	err := q.QueryRow(string(query), agent).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return v, err
}

// RunsChat is whether agent's last launched session is a Chat one, as its launch kept it (SetRunsChat); false for an agent with no row.
func RunsChat(q Q, agent string) (bool, error) {
	v, err := stateNumber(q, agent, "SELECT runs_chat FROM agent_state WHERE agent = ?")
	return v != 0, err
}

// SetRunsChat keeps whether the session agent is being launched in is a Chat one.
func SetRunsChat(q Q, agent string, chat bool) error {
	return setRowColumns(q, agent, "UPDATE agent_state SET runs_chat = ? WHERE agent = ?", chat, agent)
}
