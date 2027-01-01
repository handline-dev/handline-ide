package db

import (
	"database/sql"
	"errors"
)

type ConversationStart struct {
	Launch string `json:"launch"`
	Began  int64  `json:"began"`
}

// ConversationsBegan gives the identified current conversation on node, when its fresh start is known.
func ConversationsBegan(q Q, node, self string) (map[string]ConversationStart, error) {
	agents, err := column[string](q, "SELECT agent FROM agent_state WHERE COALESCE(NULLIF(node, ''), ?) = ?", self, node)
	if err != nil {
		return nil, err
	}
	out := map[string]ConversationStart{}
	for _, agent := range agents {
		var mark int64
		var launch string
		err = q.QueryRow("SELECT id, COALESCE(json_extract(payload, '$.launch'), '') FROM events WHERE agent = ? AND kind = 'session_prepared' AND json_valid(payload) ORDER BY id DESC LIMIT 1", agent).Scan(&mark, &launch)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		session, launchedNode, _, tagged, _, err := currentSession(q, agent, matchingHooksOnly, resumeTarget)
		if err != nil {
			return nil, err
		}
		if launchedNode == "" {
			launchedNode = self
		}
		if !tagged || launch == "" || launchedNode != node || session == "" {
			continue
		}
		var began int64
		err = q.QueryRow("SELECT COALESCE(MIN(ts), 0) FROM session_starts WHERE agent = ? AND session_id = ? AND resumed = 0", agent, session).Scan(&began)
		if err != nil {
			return nil, err
		}
		var latest int64
		if err = q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE agent = ? AND kind = 'session_prepared'", agent).Scan(&latest); err != nil {
			return nil, err
		}
		if began > 0 && latest == mark {
			out[agent] = ConversationStart{Launch: launch, Began: began}
		}
	}
	return out, nil
}

// OpenAgents is the agents whose session the board holds open on the machine self.
func OpenAgents(q Q, self string) ([]string, error) {
	return column[string](q, "SELECT agent FROM agent_state WHERE COALESCE(closed_at, 0) = 0 AND COALESCE(node, '') IN ('', ?)", self)
}

// SimulatorAgents is every agent whose simulator command ended in the near seconds after start: a command that booted it ends once
// it runs. 5 more before, for the clocks' whole seconds.
func SimulatorAgents(q Q, start, near int64) ([]string, error) {
	return column[string](q, "SELECT DISTINCT agent FROM simulator_runs WHERE ended BETWEEN ?1 - 5 AND ?1 + ?2", start, near)
}

// PinnedFolders is the worktree folders pinned to someone's own work.
func PinnedFolders(q Q) ([]string, error) {
	return column[string](q, "SELECT path FROM worktree_folders WHERE pinned_to IS NOT NULL")
}

// TaskAt is the task agent had begun last at at, 0 when none is kept.
func TaskAt(q Q, agent string, at int64) (int64, error) {
	var task int64
	err := q.QueryRow(`SELECT COALESCE(json_extract(payload, '$.task_id'), 0) FROM events
		WHERE agent = ? AND kind IN ('task_start', 'task_begin') AND ts <= ? AND json_valid(payload) ORDER BY id DESC LIMIT 1`, agent, at).Scan(&task)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return task, err
}
