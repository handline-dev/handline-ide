package db

import (
	"database/sql"
	"encoding/json"
	"errors"
)

// Carry is what a new workspace's lead carries on from: the session ids of the person's own Claude Code chats, and whether its first turn
// proposes a team from them.
type Carry struct {
	Workspace int64
	Agent     string // the lead's key
	Team      bool
	Chats     []string
}

// SetCarry keeps a carry for the workspace with id workspace, replacing one a failed first start left.
func SetCarry(q Q, c Carry, at int64) error {
	chats, err := json.Marshal(c.Chats)
	if err != nil {
		return err
	}
	_, err = q.Exec(`INSERT INTO workspace_carries(workspace, agent, team, chats, created_at, done_at) VALUES(?, ?, ?, ?, ?, NULL)
		ON CONFLICT(workspace) DO UPDATE SET agent = excluded.agent, team = excluded.team, chats = excluded.chats, created_at = excluded.created_at, done_at = NULL`,
		c.Workspace, c.Agent, c.Team, string(chats), at)
	return err
}

// CarryOf is the carry the agent (a lead's key) has not finished its first turn on; false when it has none, or the turn ended.
func CarryOf(q Q, agent string) (Carry, bool, error) {
	c := Carry{Agent: agent}
	var chats string
	err := q.QueryRow("SELECT workspace, team, chats FROM workspace_carries WHERE agent = ? AND done_at IS NULL", agent).Scan(&c.Workspace, &c.Team, &chats)
	if errors.Is(err, sql.ErrNoRows) {
		return Carry{}, false, nil
	}
	if err != nil {
		return Carry{}, false, err
	}
	return c, true, json.Unmarshal([]byte(chats), &c.Chats)
}

// EndCarry marks the agent's carry done, for the end of its first turn; one it has none of, or has ended, is left.
func EndCarry(q Q, agent string, at int64) error {
	_, err := q.Exec("UPDATE workspace_carries SET done_at = ? WHERE agent = ? AND done_at IS NULL", at, agent)
	return err
}
