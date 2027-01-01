package db

import (
	"database/sql"
	"errors"
)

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
	resumeTarget       = true
	reportedOnly       = false
)

func CurrentSession(q Q, agent string) (session, node string, tagged, prepared bool, err error) {
	session, node, _, tagged, prepared, err = currentSession(q, agent, allowUntaggedHooks, resumeTarget)
	return
}

func currentSession(q Q, agent string, taggedOnly, resumeFallback bool) (session, node, reportedLaunch string, tagged, prepared bool, err error) {
	var mark, at int64
	var launch, resumes string
	err = q.QueryRow("SELECT id, ts, COALESCE(json_extract(payload, '$.launch'), ''), COALESCE(json_extract(payload, '$.node'), ''), COALESCE(json_extract(payload, '$.resumes'), '') FROM events WHERE agent = ? AND kind = 'session_prepared' AND json_valid(payload) ORDER BY id DESC LIMIT 1", agent).Scan(&mark, &at, &launch, &node, &resumes)
	if errors.Is(err, sql.ErrNoRows) {
		err = q.QueryRow("SELECT COALESCE(json_extract(payload, '$.session_id'), ''), COALESCE(json_extract(payload, '$.handline_launch'), '') FROM events WHERE agent=? AND kind='SessionStart' AND json_valid(payload) AND COALESCE(json_extract(payload, '$.session_id'), '') != '' ORDER BY id DESC LIMIT 1", agent).Scan(&session, &reportedLaunch)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return session, "", reportedLaunch, false, false, err
	}
	if err != nil {
		return "", "", "", false, false, err
	}
	prepared, tagged = true, launch != ""
	rows, err := q.Query("SELECT ts, json_extract(payload, '$.session_id'), COALESCE(CASE WHEN kind='SessionStart' THEN json_extract(payload, '$.handline_launch') ELSE json_extract(payload, '$.launch') END, '') FROM events WHERE agent=?1 AND kind IN ('SessionStart','chat_session') AND json_valid(payload) AND COALESCE(json_extract(payload, '$.session_id'), '') != '' AND ((kind='SessionStart' AND ((?2 != '' AND json_extract(payload, '$.handline_launch') = ?2) OR (?5 = 0 AND COALESCE(json_extract(payload, '$.handline_launch'), '') = '' AND id > ?3 AND ts >= ?4))) OR (kind='chat_session' AND ?2 != '' AND json_extract(payload, '$.launch') = ?2)) ORDER BY ts DESC, id DESC", agent, launch, mark, at, taggedOnly)
	if err != nil {
		return "", node, "", tagged, prepared, err
	}
	defer rows.Close()
	var newest int64
	for rows.Next() {
		var timestamp int64
		var candidate, candidateLaunch string
		if err := rows.Scan(&timestamp, &candidate, &candidateLaunch); err != nil {
			return "", node, "", tagged, prepared, err
		}
		if session == "" {
			newest, session, reportedLaunch = timestamp, candidate, candidateLaunch
		} else if timestamp != newest {
			break
		} else if candidate != session {
			// Hooks in the same second may arrive out of order; neither id is proven current.
			return "", node, "", tagged, prepared, nil
		}
	}
	if err := rows.Err(); err != nil {
		return "", node, "", tagged, prepared, err
	}
	if session == "" && resumeFallback {
		session = resumes
	}
	return session, node, reportedLaunch, tagged, prepared, nil
}

// LatestPrepared is the newest prepared launch before an observation starts, or zero if there is none.
func LatestPrepared(q Q, agent string) (int64, error) {
	var id int64
	err := q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE agent=? AND kind='session_prepared'", agent).Scan(&id)
	return id, err
}

// LaunchSession names only a session the current launch reported; CurrentSession also returns its resume target before a start.
func LaunchSession(q Q, agent string) (string, error) {
	session, _, err := LaunchSessionIdentity(q, agent)
	return session, err
}

// LaunchSessionIdentity returns the reported session and the launch of the same hook.
func LaunchSessionIdentity(q Q, agent string) (string, string, error) {
	var before sql.NullInt64
	err := q.QueryRow("SELECT json_extract(payload, '$.prepared_before') FROM events WHERE agent=? AND kind='launching' AND json_valid(payload) ORDER BY id DESC LIMIT 1", agent).Scan(&before)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", "", err
	}
	if before.Valid {
		latest, err := LatestPrepared(q, agent)
		if err != nil || latest <= before.Int64 {
			return "", "", err
		}
	}
	session, _, launch, _, _, err := currentSession(q, agent, allowUntaggedHooks, reportedOnly)
	return session, launch, err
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
