package db

import "database/sql"

// EventMark is the latest board event before a host observation begins.
func EventMark(q Q) (int64, error) {
	var mark int64
	err := q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events").Scan(&mark)
	return mark, err
}

// HookAfter reports whether this agent sent any hook after the observation mark.
func HookAfter(q Q, agent string, mark int64) (bool, error) {
	var count int
	err := q.QueryRow("SELECT COUNT(*) FROM events WHERE agent=? AND id>? AND kind IN ('SessionStart','SessionEnd','Stop','StopFailure','SubagentStart','SubagentStop','PostCompact','UserPromptSubmit','PermissionRequest','TeammateIdle','PostToolUse','PostToolUseFailure','PreToolUse','Notification','PermissionDenied','Interrupt')", agent, mark).Scan(&count)
	return count != 0, err
}

// LastPromptEvent is the newest UserPromptSubmit hook event recorded for agent, 0 when there is none.
func LastPromptEvent(q Q, agent string) (int64, error) {
	var id int64
	err := q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE agent = ? AND kind = 'UserPromptSubmit'", agent).Scan(&id)
	return id, err
}

// Prompt is a UserPromptSubmit hook event of an agent: its id and the prompt's length in characters (the hook never keeps the text).
type Prompt struct {
	ID     int64
	Length int
}

// PromptsAfter is the prompts the agent's session took after the event mark, oldest first.
func PromptsAfter(q Q, agent string, mark int64) ([]Prompt, error) {
	rows, err := q.Query("SELECT id, COALESCE(json_extract(payload, '$.prompt_length'), -1) FROM events "+
		"WHERE agent = ? AND kind = 'UserPromptSubmit' AND id > ? ORDER BY id", agent, mark)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Prompt
	for rows.Next() {
		var p Prompt
		if err := rows.Scan(&p.ID, &p.Length); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// LastHookSessionID is the session id the newest SessionStart hook event of agent named, "" when there is none. For a session on a
// runner, whose own status and session files are not on this disk.
func LastHookSessionID(q Q, agent string) (string, error) {
	var id string
	err := q.QueryRow("SELECT COALESCE(json_extract(payload, '$.session_id'), '') FROM events WHERE agent = ? AND kind = 'SessionStart' "+
		"AND COALESCE(json_extract(payload, '$.session_id'), '') != '' ORDER BY id DESC LIMIT 1", agent).Scan(&id)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return id, err
}
