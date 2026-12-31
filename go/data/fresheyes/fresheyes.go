// Package fresheyes keeps the runs of the fresh-eyes subagent, as the session's own hooks saw them.
package fresheyes

import (
	"encoding/json"
	"strings"

	"github.com/handline/handline/go/data/db"
)

// Type is the subagent type whose runs are kept as fresh-eyes records.
const Type = "ui-fresh-eyes"

// freshEyesAnswerRunes is the most of a run's answer that is kept.
const freshEyesAnswerRunes = 8000

// Run is one run of the fresh-eyes subagent by an agent's session: the content hashes of the pictures its prompt named, and
// what it answered ("" while it runs).
type Run struct {
	Pictures []string
	Answer   string
	At       int64
}

// RecordStart keeps the start of agent's fresh-eyes run (the Agent call tool_use_id) over the pictures with the hashes given.
func RecordStart(q db.Q, agent, session, toolUseID string, pictures []string, at int64) error {
	if pictures == nil {
		pictures = []string{}
	}
	b, err := json.Marshal(pictures)
	if err != nil {
		return err
	}
	_, err = q.Exec("INSERT OR IGNORE INTO fresh_eyes_runs(agent, session, tool_use_id, pictures, ts) VALUES(?,?,?,?,?)",
		agent, session, toolUseID, string(b), at)
	return err
}

// RecordAnswer keeps the answer of agent's fresh-eyes run toolUseID; a call that is no run of it moves nothing, and a run is
// answered once.
func RecordAnswer(q db.Q, agent, toolUseID, answer string) error {
	if answer = cleanAnswer(answer); answer == "" {
		return nil
	}
	_, err := q.Exec("UPDATE fresh_eyes_runs SET answer = ? WHERE agent = ? AND tool_use_id = ? AND answer = ''", answer, agent, toolUseID)
	return err
}

// RecordReport keeps the report a fresh-eyes subagent ended with (its SubagentStop's last message) on the newest run of agent's session
// that has no answer: Claude Code hands the report to the session as a message, and the Agent call's own answer only says so.
func RecordReport(q db.Q, agent, session, report string) error {
	if report = cleanAnswer(report); report == "" {
		return nil
	}
	_, err := q.Exec("UPDATE fresh_eyes_runs SET answer = ? WHERE id = (SELECT id FROM fresh_eyes_runs WHERE agent = ? AND session = ? AND answer = '' ORDER BY id DESC LIMIT 1)", report, agent, session)
	return err
}

// pointer is how the Agent call's answer begins when the report went to the session as a message: it holds no report.
const pointer = "This agent's report was delivered to you as a message"

// cleanAnswer is answer as it is kept: trimmed and cut, "" when it is the pointer to a report that came another way.
func cleanAnswer(answer string) string {
	answer = strings.TrimSpace(answer)
	if strings.HasPrefix(answer, pointer) {
		return ""
	}
	if r := []rune(answer); len(r) > freshEyesAnswerRunes {
		answer = string(r[:freshEyesAnswerRunes])
	}
	return answer
}

// Runs are agent's answered fresh-eyes runs started at or after task tid was delivered, newest first; none while it was not.
func Runs(q db.Q, agent string, tid int64) ([]Run, error) {
	rows, err := q.Query("SELECT r.pictures, r.answer, r.ts FROM fresh_eyes_runs r JOIN tasks t ON t.id = ? WHERE r.agent = ? AND "+
		"t.delivered_at IS NOT NULL AND r.ts >= t.delivered_at AND r.answer != '' ORDER BY r.id DESC", tid, agent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Run
	for rows.Next() {
		var r Run
		var pictures string
		if err := rows.Scan(&pictures, &r.Answer, &r.At); err != nil {
			return nil, err
		}
		if json.Unmarshal([]byte(pictures), &r.Pictures) != nil {
			continue
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
