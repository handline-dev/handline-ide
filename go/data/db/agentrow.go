package db

// DeleteAgentState drops agent's agent_state row.
func DeleteAgentState(q Q, agent string) error {
	_, err := q.Exec("DELETE FROM agent_state WHERE agent = ?", agent)
	return err
}

// SetNode records the machine agent's session is placed on, giving agent an IDLE row when it has none.
func SetNode(q Q, agent, node string) error {
	_, err := q.Exec(`INSERT INTO agent_state(agent, state, updated, node) VALUES(?, 'IDLE', strftime('%s', 'now'), ?)
		ON CONFLICT(agent) DO UPDATE SET node = excluded.node`, agent, node)
	return err
}

// SetTerminalHandle moves agent's recorded terminal to handle; an agent with no row stays without one.
func SetTerminalHandle(q Q, agent, handle string) error {
	_, err := q.Exec("UPDATE agent_state SET terminal = ? WHERE agent = ?", handle, agent)
	return err
}

// SetDesk records the worktree agent works in and its branch ("" writes NULL), stamped at for a new row.
func SetDesk(q Q, agent, worktree, branch string, at int64) error {
	_, err := q.Exec("INSERT INTO agent_state(agent, state, updated, worktree, branch) VALUES(?,?,?,?,?) "+
		"ON CONFLICT(agent) DO UPDATE SET worktree = excluded.worktree, branch = excluded.branch", agent, "IDLE", at, worktree, nullStr(branch))
	return err
}

// SetBranch records the branch agent's worktree is on.
func SetBranch(q Q, agent, branch string) error {
	_, err := q.Exec("UPDATE agent_state SET branch = ? WHERE agent = ?", branch, agent)
	return err
}

// SetBranchIfNone is SetBranch for an agent with no branch recorded.
func SetBranchIfNone(q Q, agent, branch string) error {
	_, err := q.Exec("UPDATE agent_state SET branch = ? WHERE agent = ? AND branch IS NULL", branch, agent)
	return err
}

// ClearAccountOfAgents takes account off every agent on it, with the resume id kept under that account's folder.
func ClearAccountOfAgents(q Q, account string) error {
	_, err := q.Exec("UPDATE agent_state SET account = NULL, account_source = NULL, resume_session = NULL WHERE account = ?", account)
	return err
}
