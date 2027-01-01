package db

import (
	"database/sql"
	"encoding/json"
	"errors"
)

type backgroundJob struct{ ID, Status string }

// StopBackground reports the last Stop's surviving background jobs only when no later turn event invalidates it.
func StopBackground(q Q, agent, session string) (running, known bool, err error) {
	if session == "" {
		return false, false, nil
	}
	var id, at int64
	var raw string
	err = q.QueryRow(`SELECT id, ts, payload FROM events WHERE agent=? AND kind='Stop' AND json_valid(payload)
		AND json_extract(payload,'$.session_id')=? ORDER BY id DESC LIMIT 1`, agent, session).Scan(&id, &at, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	var payload struct {
		Background json.RawMessage `json:"background_tasks"`
		HookUS     json.Number     `json:"hook_us"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return false, false, err
	}
	if len(payload.Background) == 0 || string(payload.Background) == "null" {
		return false, false, nil
	}
	var jobs []backgroundJob
	if err := json.Unmarshal(payload.Background, &jobs); err != nil {
		return false, false, nil
	}
	stamp, _ := payload.HookUS.Int64()
	stopUS := stamp
	if stopUS <= 0 {
		stopUS = at * 1_000_000
	}
	var ownUS int64
	err = q.QueryRow("SELECT own_us FROM agent_heard WHERE agent=?", agent).Scan(&ownUS)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return false, false, err
	}
	if ownUS >= stopUS {
		return false, false, nil
	}
	rows, err := q.Query(`SELECT id, ts, kind, payload FROM events WHERE agent=? AND id<>? AND (id>? OR ts>=?)
		AND kind IN ('SessionStart','UserPromptSubmit','Stop','StopFailure','SessionEnd','SubagentStop') AND json_valid(payload)`, agent, id, id, at-600)
	if err != nil {
		return false, false, err
	}
	defer rows.Close()
	ended := map[string]bool{}
	for rows.Next() {
		var otherID, otherAt int64
		var kind, otherRaw string
		if err := rows.Scan(&otherID, &otherAt, &kind, &otherRaw); err != nil {
			return false, false, err
		}
		var other struct {
			HookUS    json.Number `json:"hook_us"`
			AgentID   string      `json:"agent_id"`
			SessionID string      `json:"session_id"`
		}
		if err := json.Unmarshal([]byte(otherRaw), &other); err != nil {
			return false, false, nil
		}
		otherStamp, _ := other.HookUS.Int64()
		before, after := otherAt < at, otherAt > at
		if stamp > 0 && otherStamp > 0 {
			before, after = otherStamp < stamp, otherStamp > stamp
		}
		if kind == "SubagentStop" {
			if other.SessionID == session && otherID > id && after {
				ended[other.AgentID] = true
			}
		} else if otherID >= id || !before {
			return false, false, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, false, err
	}
	return backgroundJobs(jobs, ended)
}

func backgroundJobs(jobs []backgroundJob, ended map[string]bool) (bool, bool, error) {
	for _, job := range jobs {
		if job.Status == "" {
			return false, false, nil
		}
		if job.Status == "running" && (job.ID == "" || !ended[job.ID]) {
			return true, true, nil
		}
	}
	if len(jobs) >= 20 { // the stored list is capped, so it may omit another running job
		return false, false, nil
	}
	return false, true, nil
}
