package db

import (
	"database/sql"
	"errors"
)

// preparedLaunch is the launch of the agent's newest session_prepared event, "" when there is none or it has no launch.
func preparedLaunch(q Q, agent string) (string, error) {
	return textOf(q, "SELECT COALESCE(json_extract(payload, '$.launch'), '') FROM events WHERE agent = ? AND kind = 'session_prepared' AND json_valid(payload) ORDER BY id DESC LIMIT 1", agent)
}

// CurrentHookLaunch reports whether a hook belongs to the newest prepared launch.
func CurrentHookLaunch(q Q, agent, launch string) (bool, error) {
	current, err := preparedLaunch(q, agent)
	return err == nil && (current == "" || current == launch), err
}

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

// CurrentSession names the session and machine of the newest prepared launch.
// tagged says the launch carries an identity; prepared says a launch was recorded.
const (
	allowUntaggedHooks = false
	matchingHooksOnly  = true
)

func CurrentSession(q Q, agent string) (session, node string, tagged, prepared bool, err error) {
	return currentSession(q, agent, allowUntaggedHooks)
}

func currentSession(q Q, agent string, taggedOnly bool) (session, node string, tagged, prepared bool, err error) {
	var mark, at int64
	var launch, resumes string
	err = q.QueryRow("SELECT id, ts, COALESCE(json_extract(payload, '$.launch'), ''), COALESCE(json_extract(payload, '$.node'), ''), COALESCE(json_extract(payload, '$.resumes'), '') FROM events WHERE agent = ? AND kind = 'session_prepared' AND json_valid(payload) ORDER BY id DESC LIMIT 1", agent).Scan(&mark, &at, &launch, &node, &resumes)
	if errors.Is(err, sql.ErrNoRows) {
		err = q.QueryRow("SELECT COALESCE(json_extract(payload, '$.session_id'), '') FROM events WHERE agent=? AND kind='SessionStart' AND json_valid(payload) AND COALESCE(json_extract(payload, '$.session_id'), '') != '' ORDER BY id DESC LIMIT 1", agent).Scan(&session)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return session, "", false, false, err
	}
	if err != nil {
		return "", "", false, false, err
	}
	prepared, tagged = true, launch != ""
	rows, err := q.Query("SELECT ts, json_extract(payload, '$.session_id') FROM events WHERE agent=?1 AND kind IN ('SessionStart','chat_session') AND json_valid(payload) AND COALESCE(json_extract(payload, '$.session_id'), '') != '' AND ((kind='SessionStart' AND ((?2 != '' AND json_extract(payload, '$.handline_launch') = ?2) OR (?5 = 0 AND COALESCE(json_extract(payload, '$.handline_launch'), '') = '' AND id > ?3 AND ts >= ?4))) OR (kind='chat_session' AND ?2 != '' AND json_extract(payload, '$.launch') = ?2)) ORDER BY ts DESC, id DESC", agent, launch, mark, at, taggedOnly)
	if err != nil {
		return "", node, tagged, prepared, err
	}
	defer rows.Close()
	var newest int64
	for rows.Next() {
		var timestamp int64
		var candidate string
		if err := rows.Scan(&timestamp, &candidate); err != nil {
			return "", node, tagged, prepared, err
		}
		if session == "" {
			newest, session = timestamp, candidate
		} else if timestamp != newest {
			break
		} else if candidate != session {
			// Hooks in the same second may arrive out of order; neither id is proven current.
			return "", node, tagged, prepared, nil
		}
	}
	if err := rows.Err(); err != nil {
		return "", node, tagged, prepared, err
	}
	if session == "" {
		session = resumes
	}
	return session, node, tagged, prepared, nil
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
