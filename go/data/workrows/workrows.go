// Package workrows is what the account placement reads of the board: who works on an account now, and the context a start reads
// again.
package workrows

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// HoldDroppedKind lets go a slot held for a start that will not happen. It is not wake_dropped, which a start's waiter reads as the
// wake's own answer: a resume refused before a fresh retry starts the agent must not read as not started.
const HoldDroppedKind = "hold_dropped"

// ReservedSQL is the account an agent_state row's wake reserved after ? that no launch has answered yet, NULL for none.
const ReservedSQL = "(SELECT w.account FROM events w WHERE w.agent = agent_state.agent " +
	"AND w.kind = 'wake_reserved' AND w.ts > ? AND w.id > COALESCE((SELECT MAX(s.id) FROM events s " +
	"WHERE s.agent = agent_state.agent AND s.kind IN ('Stop', 'wake_failed', 'wake_dropped', '" + HoldDroppedKind + "')), 0) " +
	"ORDER BY w.id DESC LIMIT 1)"

// lastOf is a column of the agent's latest event of kind.
func lastOf(col, kind sqltext.SQL) sqltext.SQL {
	return "(SELECT e." + col + " FROM events e WHERE e.agent = agent_state.agent AND e.kind = '" + kind + "' ORDER BY e.id DESC LIMIT 1)"
}

// startedSQL is a column of the agent's latest wake reserved that no failure or drop let go after.
func startedSQL(col sqltext.SQL) sqltext.SQL {
	return "(SELECT w." + col + " FROM events w WHERE w.agent = agent_state.agent AND w.kind = 'wake_reserved' AND NOT EXISTS " +
		"(SELECT 1 FROM events f WHERE f.agent = w.agent AND f.kind IN ('wake_failed', 'wake_dropped', '" + HoldDroppedKind + "') " +
		"AND f.id > w.id) ORDER BY w.id DESC LIMIT 1)"
}

var agentsSQL sqltext.SQL = "SELECT agent, state, closed_at, COALESCE(account, ''), COALESCE(" + ReservedSQL + ", ''), COALESCE(" +
	lastOf("ts", "moved_account") + ", 0), COALESCE(" + lastOf("ts", "UserPromptSubmit") + ", 0), COALESCE(" +
	startedSQL("ts") + ", 0), COALESCE(" + startedSQL("account") + ", '') FROM agent_state"

// Agent is one agent_state row as the placement reads it: times are unix seconds, 0 for none.
type Agent struct {
	Name, State string
	Closed      bool
	Account     string // the account it is on
	Reserved    string // the account a wake reserved after the asked time and no launch answered, "" for none
	Moved, Turn int64  // its latest move and turn start (UserPromptSubmit)
	Wake        int64  // its latest wake reserved that no failure or drop let go, on WakeAccount
	WakeAccount string
}

// Agents is every agent_state row, a reservation counting when made after reservedSince.
func Agents(q db.Q, reservedSince int64) ([]Agent, error) {
	rows, err := q.Query(string(agentsSQL), reservedSince)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Agent
	for rows.Next() {
		var a Agent
		var closedAt sql.NullInt64
		if err := rows.Scan(&a.Name, &a.State, &closedAt, &a.Account, &a.Reserved, &a.Moved, &a.Turn, &a.Wake, &a.WakeAccount); err != nil {
			return nil, err
		}
		a.Closed = closedAt.Valid && closedAt.Int64 != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// Callers is the agents with a token call after since.
func Callers(q db.Q, since int64) (map[string]bool, error) {
	agents, err := db.Collect[string](q.Query("SELECT DISTINCT agent FROM token_calls WHERE agent <> '' AND ts > ?", since))(
		func(r *sql.Rows) (a string, err error) { return a, r.Scan(&a) })
	out := map[string]bool{}
	for _, a := range agents {
		out[a] = true
	}
	return out, err
}

// ResumeContexts is, for each closed agent with a session to resume, the context its last main call in that session read, tokens.
func ResumeContexts(q db.Q) (map[string]int64, error) {
	// The ordered column is selected beside the figure, so each store answers by its index (the session's) and SQLite merges them.
	rows, err := q.Query("SELECT a.agent, (SELECT ctx FROM (SELECT t.inp + t.cc + t.cr AS ctx, t.ts FROM token_calls t WHERE t.session = a.resume_session AND t.side = 0 " +
		"ORDER BY t.ts DESC LIMIT 1)) FROM agent_state a WHERE COALESCE(a.resume_session, '') <> '' AND COALESCE(a.closed_at, 0) <> 0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var agent string
		var n sql.NullInt64
		if err := rows.Scan(&agent, &n); err != nil {
			return nil, err
		}
		if n.Valid {
			out[agent] = n.Int64
		}
	}
	return out, rows.Err()
}

// SessionContext is the context the last main call of session before ts read, 0 when it made none.
func SessionContext(q db.Q, session string, before int64) (int64, error) {
	var n int64
	err := q.QueryRow("SELECT inp + cc + cr FROM token_calls WHERE session = ? AND side = 0 AND ts < ? ORDER BY ts DESC LIMIT 1",
		session, before).Scan(&n)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

// FirstCalls is the context the first main call of each agent session begun after since read, tokens. The window is a small part of
// token_calls: +session keeps the planner from walking the whole table in its key's order to group, so it reads the window by ts.
func FirstCalls(q db.Q, since int64) ([]int64, error) {
	return db.IDs(q, "SELECT f.ctx FROM (SELECT session, inp + cc + cr AS ctx, MIN(ts) FROM token_calls WHERE side = 0 AND agent <> '' "+
		"AND ts > ? GROUP BY +session) f WHERE NOT EXISTS (SELECT 1 FROM token_calls p WHERE p.session = f.session AND p.ts <= ?)", since, since)
}

// FirstSessionStart is the source (startup, resume) and session id of agent's first SessionStart at or after since, the one a start
// then made (a later one may be a compaction); ok false for none.
func FirstSessionStart(q db.Q, agent string, since int64) (source, session string, ok bool, err error) {
	var src, sess sql.NullString
	err = q.QueryRow("SELECT json_extract(payload, '$.source'), json_extract(payload, '$.session_id') FROM events WHERE agent = ? "+
		"AND kind = 'SessionStart' AND ts >= ? AND json_valid(payload) ORDER BY id LIMIT 1", agent, since).Scan(&src, &sess)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", false, nil
	}
	if err != nil {
		return "", "", false, err
	}
	return src.String, sess.String, true, nil
}

// BgJobsSince is from when agent's recorded background jobs may still run: its last session start, or the last time its background work
// was seen over, 0 for neither. A compaction's SessionStart is the same session, whose jobs go on.
func BgJobsSince(q db.Q, agent string) (int64, error) {
	var at sql.NullInt64
	err := q.QueryRow("SELECT MAX(ts) FROM events WHERE agent = ? AND kind IN ('background_work_ended', 'SessionStart') "+
		"AND NOT (kind = 'SessionStart' AND COALESCE(json_extract(payload, '$.source'), '') = 'compact')", agent).Scan(&at)
	return at.Int64, err
}
