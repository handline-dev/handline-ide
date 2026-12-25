package team

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// AgentsOfPerson lists a person's agents and seats by creation order.
func AgentsOfPerson(ctx context.Context, database *sql.DB, person string) ([]string, error) {
	return db.Collect[string](database.QueryContext(ctx, "SELECT 'a' || id FROM agents WHERE owner = ? ORDER BY id", person))(
		func(row *sql.Rows) (string, error) {
			var agent string
			err := row.Scan(&agent)
			return agent, err
		})
}

// AgentOwnedBy reports whether agent exists and belongs to person.
func AgentOwnedBy(q db.Q, agent, person string) (bool, error) {
	kind, id, ok := actor.Parse(agent)
	if !ok || kind != actor.Agent {
		return false, nil
	}
	var owned bool
	err := q.QueryRow("SELECT EXISTS(SELECT 1 FROM agents WHERE id = ? AND owner = ?)", id, person).Scan(&owned)
	return owned, err
}

// AgentAndSeats lists agent and any seats hired from it.
func AgentAndSeats(q db.Q, agent string) ([]string, error) {
	kind, id, ok := actor.Parse(agent)
	if !ok || kind != actor.Agent {
		return nil, nil
	}
	return agentKeys(q, "SELECT id FROM agents WHERE id = ? OR hired_from = ?", id, agent)
}

// AgentWorkspaceFolder returns the default folder of agent's workspace.
func AgentWorkspaceFolder(q db.Q, agent string) (string, error) {
	kind, id, ok := actor.Parse(agent)
	if !ok || kind != actor.Agent {
		return "", sql.ErrNoRows
	}
	var folder string
	err := q.QueryRow("SELECT w.folder FROM agents a JOIN workspaces w ON w.id = a.workspace WHERE a.id = ?", id).Scan(&folder)
	return folder, err
}

// AccountWorkedAfter reports a turn on the destination after the refused wake. The event id disambiguates same-second turns.
func AccountWorkedAfter(q db.Q, account string, since, failed int64) (bool, error) {
	var worked bool
	err := q.QueryRow("SELECT EXISTS(SELECT 1 FROM events WHERE account = ? AND kind IN ('Stop', 'UserPromptSubmit') AND ts >= ? AND id > ?)",
		account, since, failed).Scan(&worked)
	return worked, err
}
