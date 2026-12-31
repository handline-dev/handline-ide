package db

import "database/sql"

// SessionPreparedKind is the event of a launch built, saying whether it carries a first prompt.
const SessionPreparedKind = "session_prepared"

// AwaitsFirstPrompt is whether the agent's latest launch carried no prompt, its session has started and no prompt has come since: it is
// between turns, though its hooks have not yet closed one.
func AwaitsFirstPrompt(q Q, agent string) (bool, error) {
	var launch int64
	var prompted bool
	err := q.QueryRow("SELECT id, json_extract(payload, '$.prompted') FROM events WHERE agent = ? AND kind = ? AND json_valid(payload) "+
		"ORDER BY id DESC LIMIT 1", agent, SessionPreparedKind).Scan(&launch, &prompted)
	if err == sql.ErrNoRows || (err == nil && prompted) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	// Its latest start or end is a start, and no prompt is among what came after the launch.
	var last string
	var prompts int
	err = q.QueryRow("SELECT COALESCE((SELECT kind FROM events WHERE agent = ?1 AND id > ?2 AND kind IN ('SessionStart', 'SessionEnd') "+
		"ORDER BY id DESC LIMIT 1), ''), (SELECT COUNT(*) FROM events WHERE agent = ?1 AND id > ?2 AND kind = 'UserPromptSubmit')",
		agent, launch).Scan(&last, &prompts)
	return last == "SessionStart" && prompts == 0, err
}
