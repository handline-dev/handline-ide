package db

import "database/sql"

// SessionPreparedKind is the event of a launch built, saying whether it carries a first prompt.
const SessionPreparedKind = "session_prepared"

const requireFirstStart = true
const allowBeforeFirstStart = false

// AwaitsFirstPrompt is whether the agent's latest launch carried no prompt, its session has started and no prompt has come since: it is
// between turns, though its hooks have not yet closed one.
func AwaitsFirstPrompt(q Q, agent, expectedLaunch string) (bool, error) {
	if expectedLaunch == "" {
		return false, nil
	}
	return awaitsFirstPrompt(q, agent, expectedLaunch, requireFirstStart)
}

// HasUnpromptedLaunch reports whether the latest prepared session has started without a stored prompt.
func HasUnpromptedLaunch(q Q, agent string) (bool, error) {
	return awaitsFirstPrompt(q, agent, "", allowBeforeFirstStart)
}

func awaitsFirstPrompt(q Q, agent, expectedLaunch string, requireStart bool) (bool, error) {
	var launch int64
	var launchName string
	var prompted bool
	err := q.QueryRow("SELECT id, json_extract(payload, '$.prompted'), COALESCE(json_extract(payload, '$.launch'), '') FROM events WHERE agent = ? AND kind = ? AND json_valid(payload) "+
		"ORDER BY id DESC LIMIT 1", agent, SessionPreparedKind).Scan(&launch, &prompted, &launchName)
	if err == sql.ErrNoRows || (err == nil && (prompted || expectedLaunch != "" && launchName != expectedLaunch)) {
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
	return prompts == 0 && (last == "SessionStart" || !requireStart && last == ""), err
}
