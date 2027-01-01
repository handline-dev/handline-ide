package db

// SetNode records the machine agent's session is placed on, giving agent an IDLE row when it has none.
func SetNode(q Q, agent, node string) error {
	return setRowColumns(q, agent, "UPDATE agent_state SET node = ? WHERE agent = ?", node, agent)
}

// SetDesk records the worktree agent works in and its branch ("" writes NULL).
func SetDesk(q Q, agent, worktree, branch string) error {
	return setRowColumns(q, agent, "UPDATE agent_state SET worktree = ?, branch = ? WHERE agent = ?", worktree, NullStr(branch), agent)
}

// SetBranchIfNone records the branch agent's worktree is on, for an agent with none recorded.
func SetBranchIfNone(q Q, agent, branch string) error {
	_, err := q.Exec("UPDATE agent_state SET branch = ? WHERE agent = ? AND branch IS NULL", branch, agent)
	return err
}

// ClearAccountOfAgents takes account off every agent on it.
func ClearAccountOfAgents(q Q, account string) error {
	_, err := q.Exec("UPDATE agent_state SET account = NULL, account_source = NULL WHERE account = ?", account)
	return err
}
