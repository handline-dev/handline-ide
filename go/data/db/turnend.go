package db

import (
	"database/sql"
	"errors"
)

// TurnEnd is the hook identity and time used to judge whether a turn is still current.
type TurnEnd struct {
	Kind, Launch, Session, TurnID string
	At, HookUS                    int64
	Inferred                      bool
}

// EndsCurrentTurn reports whether an end hook still belongs to the current turn of the current launch.
func EndsCurrentTurn(q Q, agent string, end TurnEnd) (bool, error) {
	var mark int64
	var launch string
	err := q.QueryRow("SELECT id, COALESCE(json_extract(payload, '$.launch'), '') FROM events WHERE agent=? AND kind='session_prepared' AND json_valid(payload) ORDER BY id DESC LIMIT 1", agent).Scan(&mark, &launch)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, err
	}
	if launch != "" && launch != end.Launch {
		return false, nil
	}
	if end.Kind == "StopFailure" && end.Inferred {
		return MatchingFailedTurnPrompt(q, agent, end.Session, end.TurnID, end.At)
	}
	var count int
	err = q.QueryRow(`SELECT COUNT(*) FROM events WHERE agent=?1 AND kind='UserPromptSubmit' AND id>?2 AND
		COALESCE(CASE WHEN json_valid(payload) THEN json_extract(payload, '$.handline_launch') END, '')=?3 AND
		CASE WHEN ?4>0 AND CAST(COALESCE(CASE WHEN json_valid(payload) THEN json_extract(payload, '$.hook_us') END, 0) AS INTEGER)>0
		THEN CAST(json_extract(payload, '$.hook_us') AS INTEGER)>?4 ELSE ts>?5 END`, agent, mark, end.Launch, end.HookUS, end.At).Scan(&count)
	return err == nil && count == 0, err
}
