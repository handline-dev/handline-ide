// Package hooks is the record path: what a session's hook tells the daemon (hook.record), the spool a hook leaves
// its event in when the daemon is down, and what the daemon writes down for each event.
package hooks

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/policy"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/waitnote"
)

const hookKeep = policy.HookKeep

// captured are the hook events that are recorded. PostToolUse only notes activity, and the pre-tool guard already records subagent starts.
var captured = set("SessionStart", "SessionEnd", "Stop", "StopFailure", "SubagentStop", "PostCompact", "UserPromptSubmit",
	"PermissionRequest", "TeammateIdle", "Notification", "PermissionDenied")

// answers say a permission prompt was answered or a tool ran: never an event, only agent_heard.
var answers = set("PostToolUse", "PostToolUseFailure")

// endsWait are the events after which no prompt can still be pending.
var endsWait = set("UserPromptSubmit", "Stop", "StopFailure", "SessionStart", "SessionEnd")

// allowlist is, per event, the stdin fields worth keeping.
var allowlist = []string{"session_id", "hook_event_name", "source", "reason", "cwd", "prompt_length", "transcript_path",
	"model", "trigger", "tool_name", "error", "error_details", "notification_type", "background_tasks", mayPass}

// bgTasksKept is how many of a Stop's background_tasks are stored, and bgTaskFields what of each: never the command, which can hold a secret.
const bgTasksKept = 20

var bgTaskFields = []string{"id", "type", "status", "description"}

func set(names ...string) map[string]bool {
	m := make(map[string]bool, len(names))
	for _, n := range names {
		m[n] = true
	}
	return m
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// slim is the allowlisted fields of what the hook was told. A prompt's text is never stored, its length is.
func slim(raw map[string]any) map[string]any {
	out := map[string]any{}
	for _, k := range allowlist {
		v := raw[k]
		if v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			switch k {
			case "transcript_path":
				out[k] = t
			case "error_details":
				out[k] = cut(t, 200)
			default:
				out[k] = cut(t, 400)
			}
		case json.Number, bool:
			if k == "transcript_path" {
				out[k] = fmt.Sprint(t)
			} else {
				out[k] = t
			}
		case map[string]any:
			if k == "model" {
				out[k] = t["id"]
			}
		case []any:
			if k == "background_tasks" {
				out[k] = slimTasks(t)
			}
		default:
			if k == "transcript_path" {
				out[k] = fmt.Sprint(t)
			}
		}
	}
	if p, ok := raw["prompt"].(string); ok {
		out["prompt_length"] = int64(utf8.RuneCountInString(p))
	}
	return out
}

// slimTasks is what a Stop said still runs behind the session, each entry cut to its id, type, status and a short description.
func slimTasks(list []any) []any {
	out := []any{}
	for _, e := range list {
		m, _ := e.(map[string]any)
		if m == nil {
			continue
		}
		if len(out) == bgTasksKept {
			break
		}
		kept := map[string]any{}
		for _, f := range bgTaskFields {
			if v, ok := m[f].(string); ok && v != "" {
				kept[f] = cut(v, 100)
			}
		}
		out = append(out, kept)
	}
	return out
}

// creditsRequired is a StopFailure the API refused because the account has no usage credits for the model: Claude Code reports it as
// rate_limit, but no window's reset lifts it. Read from the error body's error_code field.
func creditsRequired(raw map[string]any) bool {
	d, _ := raw["error_details"].(string)
	if raw["error"] != "rate_limit" || d == "" {
		return false
	}
	var body struct {
		Error struct {
			Details struct {
				ErrorCode string `json:"error_code"`
			} `json:"details"`
		} `json:"error"`
	}
	if i := strings.IndexByte(d, '{'); i >= 0 && json.Unmarshal([]byte(d[i:]), &body) == nil {
		return body.Error.Details.ErrorCode == verdict.CreditsRequired
	}
	return strings.Contains(strings.ReplaceAll(d, " ", ""), `"error_code":"`+verdict.CreditsRequired+`"`) // a body cut short
}

// limitReason is the usage limit a StopFailure ended on, read from its error field only, never from text.
func limitReason(raw map[string]any) (string, bool) {
	if raw["error"] != "rate_limit" || creditsRequired(raw) {
		return "", false
	}
	text := "rate_limit"
	if d, ok := raw["error_details"].(string); ok && d != "" {
		text = d
	}
	return cut(text, 200), true
}

// Apply is what the daemon does with a hook event: the one writer of what a hook records. Once per request id:
// the id is taken first, in the same transaction as every effect, so a line already applied does nothing at all.
//
// An event older than the newest already applied for this agent is recorded but moves nothing. A time ahead of
// the daemon's clock is taken as the time of arrival. On equal times the one that arrives later wins.
func Apply(db *sql.DB, home, agent, event string, raw map[string]any, requestID string, at int64) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := time.Now().Unix()
	if at > now {
		at = now // an event cannot have happened after it arrived
	}
	if !spoolPending(home) { // a file left by a crash may still replay lines older than a day
		// Ids older than a day go, except each agent's newest row: the lateness check below reads it.
		if _, err := tx.Exec("DELETE FROM hook_applied WHERE ts < ? AND rowid NOT IN "+
			"(SELECT rowid FROM hook_applied WHERE agent IS NOT NULL AND at IS NOT NULL GROUP BY agent HAVING at = MAX(at))",
			now-int64(hookKeep.Seconds())); err != nil {
			return err
		}
	}
	var newest sql.NullInt64
	if err := tx.QueryRow("SELECT MAX(at) FROM hook_applied WHERE agent = ?", agent).Scan(&newest); err != nil {
		return err
	}
	res, err := tx.Exec("INSERT OR IGNORE INTO hook_applied(request_id, ts, agent, at) VALUES(?, ?, ?, ?)", requestID, now, agent, at)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return nil
	}
	if err := apply(tx, home, agent, event, raw, at, newest.Valid && at < newest.Int64); err != nil {
		return err
	}
	return tx.Commit()
}

func apply(tx *sql.Tx, home, agent, event string, raw map[string]any, at int64, late bool) error {
	if answers[event] {
		// One row per agent, only ever forward: db.LastActivity reads it.
		if _, err := tx.Exec("INSERT INTO agent_heard(agent, at) VALUES(?, ?) ON CONFLICT(agent) DO UPDATE SET at = MAX(at, excluded.at)", agent, at); err != nil {
			return err
		}
		if err := noteSimulator(tx, agent, raw, at); err != nil {
			return err
		}
		if err := noteGitHubPush(tx, home, agent, raw, at); err != nil {
			return err
		}
	}
	if answers[event] && !late {
		clearNotified(home, agent)
		if err := noteToolUse(tx, agent, raw); err != nil {
			return err
		}
		if err := closeHookQuestion(tx, agent, raw, at); err != nil {
			return err
		}
	}
	if !captured[event] {
		return nil
	}
	var account sql.NullString
	if err := tx.QueryRow("SELECT account FROM agent_state WHERE agent = ?", agent).Scan(&account); err != nil && err != sql.ErrNoRows {
		return err
	}
	payload := slim(raw)
	if event == "StopFailure" {
		if node, _ := raw["runner_login_node"].(string); node != "" {
			payload["runner_login_node"] = cut(node, 400)
		}
		if folder, _ := raw["runner_login_folder"].(string); folder != "" {
			payload["runner_login_folder"] = cut(folder, 400)
		}
		if text, ok := limitReason(raw); ok {
			payload["limit"], payload["limit_source"] = text, "payload.error"
		}
		if creditsRequired(raw) {
			payload["error_code"] = verdict.CreditsRequired
		}
	}
	notePermissionDenied(event, payload, raw)
	if event == "PermissionRequest" {
		payload["command"] = waitnote.Summary(raw["tool_input"])
		// Observation only: what a permission hook is told. Key names, no values.
		if m, ok := raw["permission_mode"].(string); ok {
			payload["permission_mode"] = cut(m, 40)
		}
		keys := make([]string, 0, len(raw))
		for k := range raw {
			keys = append(keys, cut(k, 40))
		}
		sort.Strings(keys)
		if len(keys) > 40 {
			keys = keys[:40]
		}
		payload["input_keys"] = keys
	} else if endsWait[event] && !late {
		clearWait(home, agent)
		clearNotified(home, agent)
	}
	body := ""
	if len(payload) > 0 {
		body = jsontext.Spaced(payload, false, false)
	}
	eid, err := db.AddEventJSON(tx, at, agent, account.String, event, body)
	if err != nil {
		return err
	}
	if late {
		return nil // recorded, and nothing it would change is changed: a newer event has been applied
	}
	if sid, ok := raw["session_id"].(string); ok && sid != "" && event == "SessionStart" && raw["source"] == "startup" {
		if err := bindSessionStart(tx, agent, sid); err != nil {
			return err
		}
	}
	if event == "PermissionRequest" {
		// After its own row exists, so the id later compared against is this exact prompt's.
		tool, _ := raw["tool_name"].(string)
		noteWait(home, agent, tool, raw["tool_input"], eid)
	}
	if event == "Notification" && raw["notification_type"] == "permission_prompt" {
		noteNotified(home, agent, at)
	}
	if event == "Stop" {
		if err := noteStopBackground(tx, agent, raw["background_tasks"], at); err != nil {
			return err
		}
	}
	if err := endStop(tx, agent, event, raw); err != nil {
		return err
	}
	return markActivity(tx, agent, event, payload)
}

// noteStopBackground: a Stop that lists work still running sets the background cursors the tick's footer read sets
// (supervisor.TrackBackgroundWork), so the view shows that work from the Stop on, not from the next tick. One already set keeps when it
// was first seen. Ending the work stays the footer's call.
func noteStopBackground(tx *sql.Tx, agent string, tasks any, at int64) error {
	n := 0
	list, _ := tasks.([]any)
	for _, e := range list {
		if m, _ := e.(map[string]any); m != nil && m["status"] == "running" {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	if err := db.SetCursorIfNone(tx, "bgwork:"+agent, 1, at); err != nil {
		return err
	}
	return db.SetCursorAt(tx, "bgcount:"+agent, int64(n), at)
}

// bindSessionStart: a fresh session's SessionStart names it: the newest fresh start of this agent's that no session
// has claimed, if one was written in the last ten minutes, is the one it came from.
func bindSessionStart(tx *sql.Tx, agent, session string) error {
	var id int64
	err := tx.QueryRow("SELECT id FROM session_starts WHERE agent = ? AND session_id IS NULL AND resumed = 0 AND ts >= ? "+
		"ORDER BY id DESC LIMIT 1", agent, time.Now().Add(-10*time.Minute).Unix()).Scan(&id)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	_, err = store.ExecEach(tx, "UPDATE @store.session_starts SET session_id = ? WHERE id = ?", session, id) // the id is in one store, whose person is not at hand
	return err
}

// The daemon owns these states; an agent must not move itself out of them.
var protected = set(rowstate.Stalled, rowstate.Handoff)

type stateRow struct {
	state, parkReason string
	wakeAt            int64
	closedAt          int64
	found             bool
}

func getState(tx *sql.Tx, agent string) (stateRow, error) {
	var r stateRow
	var reason sql.NullString
	var wake, closed sql.NullInt64
	err := tx.QueryRow("SELECT state, park_reason, wake_at, closed_at FROM agent_state WHERE agent = ?", agent).Scan(&r.state, &reason, &wake, &closed)
	if err == sql.ErrNoRows {
		return r, nil
	}
	r.found, r.parkReason, r.wakeAt, r.closedAt = err == nil, reason.String, wake.Int64, closed.Int64
	return r, err
}

func setState(tx *sql.Tx, agent, state, detail string) error {
	return db.SetAgentState(tx, agent, state, 0, detail)
}

// markActivity lets the daemon know whether the agent is working: only a prompt does, and a turn's end says it stopped.
func markActivity(tx *sql.Tx, agent, event string, payload map[string]any) error {
	row, err := getState(tx, agent)
	if err != nil || (row.found && protected[row.state]) {
		return err
	}
	switch {
	case event == "UserPromptSubmit":
		if row.found && row.state == rowstate.Running && row.wakeAt == 0 {
			return nil // already correct; do not rewrite on every prompt
		}
		return setState(tx, agent, rowstate.Running, "working")
	case event == "StopFailure" && row.found && row.state == rowstate.Running && payload[mayPass] != true:
		// The turn ended on an error (out of usage, the API unreachable): nothing runs, and an idle agent with work is woken.
		if payload["limit"] != nil && payload["limit"] != "" {
			return setState(tx, agent, rowstate.Idle, "at its usage limit: "+cut(fmt.Sprint(payload["limit"]), 80))
		}
		detail := "its turn ended on an error"
		if payload["error_code"] == verdict.CreditsRequired {
			detail += ": its account has no usage credits for its model"
		} else if e, ok := payload["error"].(string); ok && e != "" {
			detail += ": " + cut(e, 80)
		}
		return setState(tx, agent, rowstate.Idle, detail)
	case event == "Stop" && row.found && row.state == rowstate.Running:
		return setState(tx, agent, rowstate.Idle, "idle")
	}
	return nil
}

// MarkInterrupted is what a Stop would have done for a turn Esc ended, which fires no hook: no prompt is still pending, and a
// working agent is idle.
func MarkInterrupted(db *sql.DB, home, agent string) error {
	clearWait(home, agent)
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	row, err := getState(tx, agent)
	if err != nil || !row.found || row.state != rowstate.Running {
		return err
	}
	if err := setState(tx, agent, rowstate.Idle, "interrupted its turn"); err != nil {
		return err
	}
	return tx.Commit()
}

// noteToolUse: a tool of the agent's own turn just ran, so the agent is mid-turn. A subagent's call names the subagent (agent_id) and
// says nothing of the turn: a background one runs on after its agent's Stop. Only a row the daemon is not steering (QUEUED not moving,
// IDLE, session not closed) is moved; the turn's Stop sets IDLE again.
func noteToolUse(tx *sql.Tx, agent string, raw map[string]any) error {
	if id, _ := raw["agent_id"].(string); id != "" {
		return nil
	}
	row, err := getState(tx, agent)
	if err != nil || !row.found || row.closedAt != 0 || (row.state != rowstate.Queued && row.state != rowstate.Idle) ||
		verdict.ParseParkReason(row.parkReason) == verdict.ParkMoving {
		return err
	}
	return setState(tx, agent, rowstate.Running, "working")
}

// ToolCommand is what a tool call does and why, from a hook's tool_input: a Bash command and its description, else the file or URL it
// works on.
func ToolCommand(input map[string]any) (command, reason string) {
	reason, _ = input["description"].(string)
	for _, k := range []string{"command", "file_path", "notebook_path", "path", "url", "pattern"} {
		if v, _ := input[k].(string); strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v), reason
		}
	}
	return "", reason
}

// AnsweredInTerminal is how a hook's permission question ends that was answered at the agent's own dialog.
const AnsweredInTerminal = "Answered in the terminal"

// closeHookQuestion ends the permission question of the call that has now run (or failed): it was answered at the agent's own dialog, so
// nobody can answer it here. The call waiting on it sees its row closed at its next refresh. The PermissionRequest payload carries no
// tool_use_id, so the call is matched by tool and command; a parallel call to another tool or command leaves it be.
func closeHookQuestion(tx *sql.Tx, agent string, raw map[string]any, at int64) error {
	tool, _ := raw["tool_name"].(string)
	input, _ := raw["tool_input"].(map[string]any)
	if tool == "" || input == nil {
		return nil
	}
	command, _ := ToolCommand(input)
	_, err := store.ExecEach(tx, "UPDATE @store.prompt_blocks SET gone_at = ?, answer_label = COALESCE(answer_label, ?) WHERE agent = ? AND gone_at IS NULL "+
		"AND json_extract(detail, '$.source') = 'hook' AND json_extract(detail, '$.tool') = ? AND json_extract(detail, '$.command') = ?",
		at, AnsweredInTerminal, agent, tool, command)
	return err
}

// Simulator is the field hl adds, true, to the PostToolUse of a Bash call that booted a simulator (session.BootsSimulator).
const Simulator = "handline_simulator"

// noteSimulator keeps the simulator boot a PostToolUse ended in simulator_runs, by the agent's key, and drops the boots older than
// policy.SimulatorKeep.
func noteSimulator(tx *sql.Tx, agent string, raw map[string]any, at int64) error {
	if raw[Simulator] != true {
		return nil
	}
	if k, err := paths.AgentKeyIn(tx, agent); err != nil {
		return err
	} else if k != "" {
		agent = k
	}
	if _, err := tx.ExecContext(context.Background(), "DELETE FROM simulator_runs WHERE ended < ?", at-int64(policy.SimulatorKeep/time.Second)); err != nil {
		return err
	}
	_, err := tx.ExecContext(context.Background(), "INSERT INTO simulator_runs(agent, ended) VALUES(?, ?)", agent, at)
	return err
}
