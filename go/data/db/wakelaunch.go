package db

import (
	"database/sql"
	"errors"
)

// WakeLaunch is the unsettled prompt and move carried by one wake attempt.
type WakeLaunch struct {
	Agent, ID      string
	Request        int64
	ShownBefore    bool
	Notices, Moved string
	At             int64
}

// KeepWakeLaunch reserves a wake attempt without replacing one not yet settled.
func KeepWakeLaunch(q Q, launch WakeLaunch) (bool, error) {
	result, err := q.Exec(`INSERT INTO wake_launches(agent,id,request,shown_before,notices,moved,at)
		VALUES(?,?,?,?,?,?,?) ON CONFLICT(agent) DO NOTHING`, launch.Agent, launch.ID, launch.Request, launch.ShownBefore, launch.Notices, launch.Moved, launch.At)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// WakeLaunchOf returns the one attempt not yet settled for agent.
func WakeLaunchOf(q Q, agent string) (*WakeLaunch, error) {
	var launch WakeLaunch
	err := q.QueryRow("SELECT agent,id,request,shown_before,notices,moved,at FROM wake_launches WHERE agent=?", agent).
		Scan(&launch.Agent, &launch.ID, &launch.Request, &launch.ShownBefore, &launch.Notices, &launch.Moved, &launch.At)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &launch, err
}

// WakeLaunches lists unsettled agents for recovery.
func WakeLaunches(q Q) ([]WakeLaunch, error) {
	rows, err := q.Query("SELECT agent,id,request,shown_before,notices,moved,at FROM wake_launches ORDER BY at,agent")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var launches []WakeLaunch
	for rows.Next() {
		var launch WakeLaunch
		if err := rows.Scan(&launch.Agent, &launch.ID, &launch.Request, &launch.ShownBefore, &launch.Notices, &launch.Moved, &launch.At); err != nil {
			return nil, err
		}
		launches = append(launches, launch)
	}
	return launches, rows.Err()
}

// DeleteWakeLaunch settles only the attempt identified by id.
func DeleteWakeLaunch(q Q, agent, id string) (bool, error) {
	result, err := q.Exec("DELETE FROM wake_launches WHERE agent=? AND id=?", agent, id)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count == 1, err
}

// WakePrepared identifies the launch that took a wake and whether it is still the newest prepared launch.
func WakePrepared(q Q, agent, id string) (launch, node, resumes, account string, found, newest bool, err error) {
	var event int64
	err = q.QueryRow(`SELECT id, COALESCE(json_extract(payload,'$.launch'),''),
		COALESCE(json_extract(payload,'$.node'),''), COALESCE(json_extract(payload,'$.resumes'),''), COALESCE(json_extract(payload,'$.account'),'')
		FROM events WHERE agent=? AND kind=? AND json_valid(payload) AND json_extract(payload,'$.wake')=?
		ORDER BY id DESC LIMIT 1`, agent, SessionPreparedKind, id).Scan(&event, &launch, &node, &resumes, &account)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", "", "", false, false, nil
	}
	if err != nil {
		return "", "", "", "", false, false, err
	}
	var latest int64
	err = q.QueryRow("SELECT id FROM events WHERE agent=? AND kind=? ORDER BY id DESC LIMIT 1", agent, SessionPreparedKind).Scan(&latest)
	return launch, node, resumes, account, true, event == latest, err
}

// SessionForLaunch resolves only hooks tagged with this launch; it never borrows a newer session.
func SessionForLaunch(q Q, agent, launch, resumes string) (string, error) {
	if launch == "" {
		return resumes, nil
	}
	rows, err := q.Query(`SELECT ts, json_extract(payload,'$.session_id') FROM events
		WHERE agent=? AND json_valid(payload) AND COALESCE(json_extract(payload,'$.session_id'),'') != ''
		AND ((kind='SessionStart' AND json_extract(payload,'$.handline_launch')=?) OR (kind='chat_session' AND json_extract(payload,'$.launch')=?))
		ORDER BY ts DESC, id DESC`, agent, launch, launch)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var session string
	var newest int64
	for rows.Next() {
		var at int64
		var candidate string
		if err := rows.Scan(&at, &candidate); err != nil {
			return "", err
		}
		if session == "" {
			session, newest = candidate, at
		} else if at != newest {
			break
		} else if candidate != session {
			return "", nil
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if session == "" {
		return resumes, nil
	}
	return session, nil
}
