package handoff

import (
	"database/sql"
	"encoding/json"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
)

// AtLimit is the limit this agent's last turn ended on, if nothing has run since, nil otherwise. It is the latest of StopFailure
// and UserPromptSubmit: a prompt after the failure means the agent is working again (a move's wake types one). The event's own
// fields are in the map, and its time as "at".
func AtLimit(q db.Q, agent string) (map[string]any, error) {
	var kind string
	var payload sql.NullString
	var ts int64
	err := q.QueryRow("SELECT kind, payload, ts FROM events WHERE agent = ? AND kind IN ('StopFailure', 'UserPromptSubmit') ORDER BY id DESC LIMIT 1",
		agent).Scan(&kind, &payload, &ts)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if kind != "StopFailure" {
		return nil, nil
	}
	var data map[string]any
	if !payload.Valid || json.Unmarshal([]byte(payload.String), &data) != nil || !truthy(data["limit"]) {
		return nil, nil
	}
	data["at"] = ts
	return data, nil
}

// CreditsRefused is the account and time of the StopFailure this agent's last turn ended on when the API refused its model for want of
// usage credits (verdict.CreditsRequired); ok is false when its last turn ended otherwise or it has been prompted since.
func CreditsRefused(q db.Q, agent string) (acct string, at int64, ok bool, err error) {
	var kind string
	var payload, account sql.NullString
	err = q.QueryRow("SELECT kind, payload, account, ts FROM events WHERE agent = ? AND kind IN ('StopFailure', 'UserPromptSubmit') ORDER BY id DESC LIMIT 1",
		agent).Scan(&kind, &payload, &account, &at)
	if err == sql.ErrNoRows {
		return "", 0, false, nil
	}
	if err != nil || kind != "StopFailure" || account.String == "" {
		return "", 0, false, err
	}
	var data map[string]any
	if !payload.Valid || json.Unmarshal([]byte(payload.String), &data) != nil || data["error_code"] != verdict.CreditsRequired {
		return "", 0, false, nil
	}
	return account.String, at, true, nil
}

// Failure is a turn that ended on a StopFailure: its event id and time, and the CLI's error field and details.
type Failure struct {
	ID, TS         int64
	Error, Details string
	LoginFolder    string
	LoginNode      string
	Transcript     string // the session's transcript, which names the config directory it was started on
}

// RunnerLogin is a login refusal witnessed on a runner.
func (f Failure) RunnerLogin() bool {
	return f.LoginNode != "" && (&team.Stall{Error: f.Error}).LoginExpired()
}

// sinceWorked is the newest event id on acct that says the account works: a Stop on it.
// A failure at or before it says nothing about the account now.
func sinceWorked(q db.Q, acct string) (int64, error) {
	var id int64
	err := q.QueryRow("SELECT COALESCE(MAX(id), 0) FROM events WHERE account = ? AND kind = 'Stop'", acct).Scan(&id)
	return id, err
}

// LastFailure is the StopFailure this agent's last turn ended on, if nothing has run since and it happened on acct. A later Stop on
// the account supersedes account-wide failures. It returns the failure with ok=false in that case, so recovery can still see the
// agent's own failed turn. For a runner login refusal only that runner can establish recovery.
func LastFailure(q db.Q, agent, acct string) (f Failure, ok bool, err error) {
	var kind string
	var payload, account sql.NullString
	err = q.QueryRow("SELECT id, ts, kind, payload, account FROM events WHERE agent = ? AND kind IN ('StopFailure', 'Stop', 'UserPromptSubmit') ORDER BY id DESC LIMIT 1",
		agent).Scan(&f.ID, &f.TS, &kind, &payload, &account)
	if err == sql.ErrNoRows {
		return Failure{}, false, nil
	}
	if err != nil || kind != "StopFailure" || account.String != acct {
		return Failure{}, false, err
	}
	var data map[string]any
	if !payload.Valid || json.Unmarshal([]byte(payload.String), &data) != nil {
		return Failure{}, false, nil
	}
	if f.Error, _ = data["error"].(string); f.Error == "" {
		return Failure{}, false, nil
	}
	f.Details, _ = data["error_details"].(string)
	f.LoginFolder, _ = data["runner_login_folder"].(string)
	f.LoginNode, _ = data["runner_login_node"].(string)
	f.Transcript, _ = data["transcript_path"].(string)
	if !f.RunnerLogin() {
		worked, err := sinceWorked(q, acct)
		if err != nil {
			return Failure{}, false, err
		}
		if f.ID <= worked {
			return f, false, nil
		}
	}
	return f, true, nil
}

// Failures is the time of each StopFailure on errType on acct, by any agent, since the account last worked or was woken.
func Failures(q db.Q, acct, errType string) ([]int64, error) {
	worked, err := sinceWorked(q, acct)
	if err != nil {
		return nil, err
	}
	rows, err := q.Query("SELECT ts FROM events WHERE kind = 'StopFailure' AND account = ? AND id > ? AND json_valid(payload) AND json_extract(payload, '$.error') = ?",
		acct, worked, errType)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var ts int64
		if err := rows.Scan(&ts); err != nil {
			return nil, err
		}
		out = append(out, ts)
	}
	return out, rows.Err()
}
