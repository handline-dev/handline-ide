package db

// NewestStart is an agent's newest SessionStart: the account it ran on, and the session and transcript its hook named.
type NewestStart struct {
	Agent, Account, SessionID, Transcript string
}

// NewestStarts is each agent's newest SessionStart that names an account and a transcript.
func NewestStarts(q Q) ([]NewestStart, error) {
	rows, err := q.Query("SELECT e.agent, e.account, COALESCE(json_extract(e.payload, '$.session_id'), ''), json_extract(e.payload, '$.transcript_path') " +
		"FROM agent_state a JOIN events e ON e.id = (SELECT MAX(id) FROM events WHERE agent = a.agent AND kind = 'SessionStart') " +
		"WHERE COALESCE(e.account, '') != '' AND json_valid(e.payload) AND COALESCE(json_extract(e.payload, '$.transcript_path'), '') != ''")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NewestStart
	for rows.Next() {
		var s NewestStart
		if err := rows.Scan(&s.Agent, &s.Account, &s.SessionID, &s.Transcript); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// TurnEndedSince is whether something the agent's session did is newer than a turn that ended at at: a turn or a session start after
// it, or its own StopFailure already recorded.
func TurnEndedSince(q Q, agent string, at int64) (bool, error) {
	var found bool
	err := q.QueryRow("SELECT EXISTS(SELECT 1 FROM events WHERE agent = ? AND kind IN ('SessionStart', 'UserPromptSubmit', 'Stop', 'StopFailure') AND "+
		"(ts > ? OR (ts = ? AND kind = 'StopFailure')))", agent, at, at).Scan(&found)
	return found, err
}
