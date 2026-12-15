package db

// RunsChat is whether agent's last launched session is a Chat one, as its launch kept it (SetRunsChat); false for an agent with no row.
func RunsChat(q Q, agent string) (bool, error) {
	v, err := stateNumber(q, agent, "SELECT runs_chat FROM agent_state WHERE agent = ?")
	return v != 0, err
}

// SetRunsChat keeps whether the session agent is being launched in is a Chat one.
func SetRunsChat(q Q, agent string, chat bool) error {
	_, err := q.Exec("INSERT INTO agent_state(agent, state, updated, runs_chat) VALUES(?,?,?,?) ON CONFLICT(agent) DO UPDATE SET runs_chat=excluded.runs_chat",
		agent, "IDLE", Now(), chat)
	return err
}
