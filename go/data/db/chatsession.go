package db

import "database/sql"

// RecordChatSession keeps a session identity across holder reconnects and daemon restarts.
func RecordChatSession(q Q, agent, account, session string, starts ...string) error {
	start := ""
	if len(starts) > 0 {
		start = starts[0]
	}
	_, err := q.Exec("INSERT INTO events(ts, agent, account, kind, payload) SELECT ?, ?, ?, 'chat_session', json_object('session_id', ?, 'account', ?, 'launch', ?) "+
		"WHERE NOT EXISTS (SELECT 1 FROM events WHERE id = (SELECT id FROM events WHERE agent = ? AND kind = 'chat_session' ORDER BY id DESC LIMIT 1) "+
		"AND json_extract(payload, '$.session_id') = ? AND json_extract(payload, '$.account') = ? AND COALESCE(json_extract(payload, '$.launch'), '') = ?)",
		Now(), agent, account, session, account, start, agent, session, account, start)
	if err != nil {
		return err
	}
	return NameToldSession(q, agent, start, session)
}

// LiveChatSession returns the latest session only for the still-open account that created it.
func LiveChatSession(q Q, agent string) (string, error) {
	var session sql.NullString
	err := q.QueryRow("SELECT json_extract(e.payload, '$.session_id') FROM agent_state s JOIN events e ON e.id = "+
		"(SELECT id FROM events WHERE agent = s.agent AND kind = 'chat_session' ORDER BY id DESC LIMIT 1) "+
		"WHERE s.agent = ? AND s.runs_chat = 1 AND COALESCE(s.closed_at, 0) = 0 AND COALESCE(s.account, '') = COALESCE(json_extract(e.payload, '$.account'), '')", agent).Scan(&session)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return session.String, err
}
