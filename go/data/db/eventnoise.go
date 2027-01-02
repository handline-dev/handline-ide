package db

// EventNoiseKinds are the events that only a recent window or the newest one of an agent or account is read from.
const EventNoiseKinds = "'Stop', 'UserPromptSubmit', 'SubagentStop', 'wake_failed', 'orphan_would_stop'"

// DeleteEventNoise deletes up to limit events of the noise kinds with ts before cutoff, and says how many. The newest event of each
// kind for each agent and for each account stays, however old: the readers of "the last Stop of this agent" must find it. Runner
// leftover reports expire even when newest, so a tree still there can be reported again after the retention window.
func DeleteEventNoise(q Q, cutoff int64, limit int) (int64, error) {
	res, err := q.Exec("DELETE FROM events WHERE id IN (SELECT id FROM events WHERE kind IN ("+EventNoiseKinds+") AND ts < ? "+
		"AND ((kind = 'orphan_would_stop' AND COALESCE(dedup_key, '') LIKE 'runner-orphan:%') OR ("+
		"id NOT IN (SELECT MAX(id) FROM events WHERE kind IN ("+EventNoiseKinds+") GROUP BY agent, kind) "+
		"AND id NOT IN (SELECT MAX(id) FROM events WHERE kind IN ("+EventNoiseKinds+") AND account IS NOT NULL GROUP BY account, kind))) "+
		"ORDER BY id LIMIT ?)", cutoff, limit)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
