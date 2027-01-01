package db

// FailureRecorded reports whether this failure or a newer one is already on the board.
func FailureRecorded(q Q, agent string, at int64, turnID string) (bool, error) {
	var count int
	err := q.QueryRow(`SELECT COUNT(*) FROM events WHERE agent=? AND kind='StopFailure' AND (ts>? OR
		(ts=? AND COALESCE(json_extract(payload,'$.turn_id'),'') IN ('',?)))`, agent, at, at, turnID).Scan(&count)
	return count != 0, err
}

// MatchingFailedTurnPrompt proves a failed turn against the session's latest stored prompt.
func MatchingFailedTurnPrompt(q Q, agent, session, turnID string, at int64) (bool, error) {
	rows, err := q.Query(`SELECT ts, COALESCE(json_extract(payload,'$.hook_us'),0), COALESCE(json_extract(payload,'$.turn_id'),'')
		FROM events WHERE agent=? AND kind='UserPromptSubmit' AND json_extract(payload,'$.session_id')=?`, agent, session)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	type prompt struct {
		ts, us int64
		id     string
	}
	var own prompt
	var rivals []prompt
	var anyID bool
	for rows.Next() {
		var p prompt
		if err := rows.Scan(&p.ts, &p.us, &p.id); err != nil {
			return false, err
		}
		anyID = anyID || p.id != ""
		if p.id == turnID && turnID != "" {
			if own.id == "" || p.us > own.us || p.us == own.us && p.ts > own.ts {
				own = p
			}
		} else {
			rivals = append(rivals, p)
		}
	}
	if err := rows.Err(); err != nil {
		return false, err
	}
	if own.id == "" {
		if anyID || len(rivals) == 0 {
			return false, nil
		}
		for _, rival := range rivals {
			if rival.ts >= at {
				return false, nil
			}
		}
		return true, nil
	}
	for _, rival := range rivals {
		if rival.us > 0 && own.us > 0 {
			if rival.us >= own.us {
				return false, nil
			}
		} else if rival.ts >= own.ts {
			return false, nil
		}
	}
	return true, nil
}
