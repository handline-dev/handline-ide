package db

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/textsafe"
)

// GetHandoff is the agent's handoff record, "" when there is none.
func GetHandoff(q Q, agent string) (string, error) {
	return textOf(q, "SELECT handoff FROM agent_state WHERE agent = ?", agent)
}

// SetHandoff keeps the agent's handoff record. Keeping one for an agent with no row creates it idle.
func SetHandoff(q Q, agent, text string) error {
	return setRowColumns(q, agent, "UPDATE agent_state SET handoff = ? WHERE agent = ?", text, agent)
}

// ClearHandoff drops the agent's handoff record.
func ClearHandoff(q Q, agent string) error {
	_, err := q.Exec("UPDATE agent_state SET handoff = NULL WHERE agent = ?", agent)
	return err
}

// LastHandoffTrigger is the trigger_kind of the agent's most recently updated handoff, "" when it has none.
func LastHandoffTrigger(q Q, agent string) (string, error) {
	return textOf(q, "SELECT trigger_kind FROM handoff WHERE agent = ? ORDER BY updated DESC LIMIT 1", agent)
}

// HandoffRow is one handoff row.
type HandoffRow struct {
	ID, Agent, Step, State string
	SessionID, TriggerKind sql.NullString
	Deadline               sql.NullInt64
	Detail                 sql.NullString
	Updated                int64
}

type OpenHandoffAsk struct {
	Agent string
	ID    int64
}

// OpenHandoffAsks is the set of notes that were open at startup.
func OpenHandoffAsks(q Q) ([]OpenHandoffAsk, error) {
	rows, err := q.Query("SELECT name, row_id FROM cursors WHERE name GLOB 'handoff_ask:*' AND row_id > 0")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var asks []OpenHandoffAsk
	for rows.Next() {
		var name string
		var ask OpenHandoffAsk
		if err := rows.Scan(&name, &ask.ID); err != nil {
			return nil, err
		}
		ask.Agent = strings.TrimPrefix(name, "handoff_ask:")
		asks = append(asks, ask)
	}
	return asks, rows.Err()
}

// CursorWithTime reads an ask's identity and its time in one observation.
func CursorWithTime(q Q, name string) (id, updated int64, err error) {
	err = q.QueryRow("SELECT COALESCE((SELECT row_id FROM cursors WHERE name = ?), 0), COALESCE((SELECT updated FROM cursors WHERE name = ?), 0)", name, name).Scan(&id, &updated)
	return id, updated, err
}

// FinishedHandoff records a completed handoff that did not need a session-end row.
func FinishedHandoff(q Q, id, agent, sessionID, kind string, deadline int64, state, detail string) error {
	_, err := q.Exec("INSERT INTO handoff(id, agent, session_id, trigger_kind, step, deadline, state, detail, updated) VALUES(?, ?, ?, ?, 'released', ?, ?, ?, ?)",
		id, agent, NullStr(sessionID), kind, deadline, state, NullStr(detail), Now())
	return err
}

// FinishHandoff records a released handoff, including a migrated history row with the same identity.
func FinishHandoff(q Q, id, agent, sessionID, kind string, deadline int64, state, detail string) error {
	_, err := q.Exec(`INSERT INTO handoff(id, agent, session_id, trigger_kind, step, deadline, state, detail, updated)
		VALUES(?, ?, ?, ?, 'released', ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE SET trigger_kind = excluded.trigger_kind, deadline = excluded.deadline, step = 'released', state = excluded.state, detail = excluded.detail, updated = excluded.updated`,
		id, agent, NullStr(sessionID), kind, nullDeadline(deadline), state, NullStr(detail), Now())
	return err
}

func nullDeadline(value int64) any {
	if value == 0 {
		return nil
	}
	return value
}

// handoffRow is the first handoff row matching the clause after WHERE, nil when none does.
func handoffRow(q Q, where sqltext.SQL, args ...any) (*HandoffRow, error) {
	var h HandoffRow
	err := q.QueryRow(string("SELECT id, agent, session_id, trigger_kind, step, deadline, state, detail, updated FROM handoff WHERE "+where+" LIMIT 1"), args...).
		Scan(&h.ID, &h.Agent, &h.SessionID, &h.TriggerKind, &h.Step, &h.Deadline, &h.State, &h.Detail, &h.Updated)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return &h, err
}

// Session starts kept per agent, and the window in which a fresh session's first hook claims one.
const (
	sessionTextMaxChars = 20000
	sessionStartsKept   = 50
	BindWindowS         = 600
)

// cacheExpiredCause is the cause the wake gives a start that began a new conversation because the prompt cache had lapsed
// (lifecycle.CacheExpiredCause).
const cacheExpiredCause = "cache_expired"

// cacheExpiredDatingS is the furthest back a cache-expired start is dated: inside the window a new session binds to its start in.
const cacheExpiredDatingS = 300

// BindLaunchSession associates a tagged startup with the exact launch that produced it.
func BindLaunchSession(tx *sql.Tx, agent, launch, session string) error {
	_, err := store.ExecEach(tx, "UPDATE @store.session_starts SET session_id = ? WHERE agent = ? AND launch = ? AND session_id IS NULL", session, agent, launch)
	return err
}

// NoteSessionStart keeps that a session was started, why and what it was given; only the oldest beyond
// sessionStartsKept go. A fresh launch has no session id yet (BindSessionStart). changed says in words what its settings changed, and
// changedLines (JSON, "" for none) which lines of its text parts. A start whose cause is cache_expired is dated one second before
// the oldest message that came for the agent after its last transcript line (the one that made the wake), so a chat draws it above
// that message; with no such message it is dated now. It is never dated more than cacheExpiredDatingS back, so the session it begins
// can still bind to it (bindSessionStart); a message that waited longer for its wake leaves the line below it.
func NoteSessionStart(q Q, agent, cause string, resumed bool, sessionID, text, prompt, actor, changed, changedLines string, launches ...string) (int64, error) {
	launch := ""
	if len(launches) > 0 {
		launch = launches[0]
	}
	r := 0
	if resumed {
		r = 1
	}
	at := Now()
	if cause == cacheExpiredCause {
		var waking sql.NullInt64
		if err := q.QueryRow("SELECT MIN(ts) FROM requests WHERE target = ? AND state NOT IN ('denied', 'withdrawn', 'replaced') AND ts <= ? AND "+
			"ts > COALESCE((SELECT MAX(at) FROM transcript_events WHERE agent = ?), 0)", agent, at, agent).Scan(&waking); err != nil {
			return 0, err
		}
		if waking.Valid {
			at = max(waking.Int64-1, at-cacheExpiredDatingS)
		}
	}
	schema, err := store.AgentSchema(q, agent) // the start goes to the store of the person whose account runs the agent's session
	if err != nil {
		return 0, err
	}
	next, err := store.NextIDExpr(q, "session_starts")
	if err != nil {
		return 0, err
	}
	unlock := store.LockWrites() // the next id is read from every store: two starts at once would take one
	res, err := q.Exec(string(sqltext.ReplaceAll(sqltext.ReplaceAll("INSERT INTO @store.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt, actor, changed, changed_lines, launch) "+
		"VALUES(@next,?,?,?,?,?,?,?,?,?,?,?)", "@store", schema), "@next", next)),
		agent, at, NullStr(sessionID), cause, r, textsafe.Cut(text, sessionTextMaxChars), textsafe.Cut(prompt, sessionTextMaxChars), textsafe.Cut(actor, 80), changed, changedLines, launch)
	unlock()
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	_, err = q.Exec(string(sqltext.ReplaceAll("DELETE FROM @store.session_starts WHERE agent = ? AND id NOT IN (SELECT id FROM @store.session_starts WHERE agent = ? ORDER BY id DESC LIMIT ?)", "@store", schema)),
		agent, agent, sessionStartsKept)
	return id, err
}

// LatestHandoff is the agent's most recently updated handoff row, nil when it has none.
func LatestHandoff(q Q, agent string) (*HandoffRow, error) {
	return handoffRow(q, "agent = ? ORDER BY updated DESC", agent)
}

// LastBoundSessionStart is when the agent's latest session start that has its session id was kept, 0 when none has: the start the
// chat shows as a New session line.
func LastBoundSessionStart(q Q, agent string) (int64, error) {
	var ts int64
	err := q.QueryRow("SELECT COALESCE(MAX(ts), 0) FROM session_starts WHERE agent = ? AND session_id IS NOT NULL", agent).Scan(&ts)
	return ts, err
}

// RestartHeld is whether nothing more is typed at the agent now: a handoff note is being written, a handoff trigger is deferred behind a
// running turn, a clear is owed, or a handoff of the agent is in flight (decided, not yet released). Each counts only for NoteWaitStaleS
// since it began, or since the row's last step, so one that stuck holds for that long at most; the reconciler gives a row up sooner, at
// its deadline. A deferral MarkCompactDue holds counts until the compact runs or its trigger stops firing.
func RestartHeld(q Q, agent string, now int64) (bool, error) {
	if _, _, kept, err := NoteWaitKept(q, agent, now); err != nil || kept {
		return kept, err
	}
	hold, err := Cursor(q, compactHoldKey(agent))
	if err != nil {
		return false, err
	}
	for _, key := range []string{deferredKey(agent), "clear_owed:" + agent} {
		since, err := Cursor(q, key)
		if err != nil {
			return false, err
		}
		if since != 0 && (now-since <= NoteWaitStaleS || (hold != 0 && key == deferredKey(agent))) {
			return true, nil
		}
	}
	var held bool
	// A booked settings switch holds what arrives only while it can go: its agent at a turn or at rest, and no try of it given up.
	err = q.QueryRow(string("SELECT EXISTS(SELECT 1 FROM session_ends WHERE agent = ? AND deadline >= 0 AND "+BookedSwitchSQL+
		" AND EXISTS(SELECT 1 FROM agent_state s WHERE s.agent = session_ends.agent AND COALESCE(s.closed_at, 0) = 0 AND s.state IN ('RUNNING', 'IDLE', 'QUEUED')))"), agent).Scan(&held)
	if err != nil || held {
		return held, err
	}
	return HasSessionEnd(q, agent)
}

// BookedSwitchSQL matches the session_ends row of a settings switch that has not touched its session yet (sessionstate.BookedSwitch).
const BookedSwitchSQL = "(why = 'settings' AND step IN ('waiting_turn', 'stopping_turn', 'saving_note'))"

// owedMoveSQL matches the session_ends row of a closed agent's owed move, which only names the account its next wake starts it on
// (sessionstate.End.OnlyNamesAccount).
const owedMoveSQL = "(step = 'starting' AND next_account != '' AND start = '' AND session_id = '' AND terminal = '')"

// HasSessionEnd reports whether the agent has an end under way: a booked switch and an owed move are none.
func HasSessionEnd(q Q, agent string) (bool, error) {
	var found bool
	err := q.QueryRow(string("SELECT EXISTS(SELECT 1 FROM session_ends WHERE agent = ? AND NOT "+BookedSwitchSQL+" AND NOT "+owedMoveSQL+")"), agent).Scan(&found)
	return found, err
}

func deferredKey(agent string) string { return "handoff_deferred:" + agent }

// MarkDeferred keeps that a handoff trigger waits for the agent's running turn to end, since now. The first time is kept until
// ClearDeferred: the tick fires the trigger again every pass, and a later call must not start the hold over.
func MarkDeferred(q Q, agent string, now int64) error {
	if since, err := Cursor(q, deferredKey(agent)); err != nil || since != 0 {
		return err
	}
	return SetCursor(q, deferredKey(agent), now)
}

// ClearDeferred ends the wait MarkDeferred kept, MarkBackgroundWait's, and the compact MarkCompactDue kept: the handoff opened its row, or its trigger no longer
// fires.
func ClearDeferred(q Q, agent string) error {
	for _, key := range []string{deferredKey(agent), compactDueKey(agent), compactHoldKey(agent), bgWaitKey(agent)} {
		if err := ClearCursor(q, key); err != nil {
			return err
		}
	}
	return nil
}

// LetDeferredIn ends MarkDeferred's hold and keeps the compact due: a turn that has ended while its task is in progress may wait on
// what was held.
func LetDeferredIn(q Q, agent string) error {
	if err := ClearCursor(q, compactHoldKey(agent)); err != nil {
		return err
	}
	return ClearCursor(q, deferredKey(agent))
}

func compactDueKey(agent string) string  { return "compact_due:" + agent }
func compactHoldKey(agent string) string { return "compact_hold:" + agent }

// MarkCompactDue keeps that a context compact is due and waits, since now (the first time is kept). hold keeps MarkDeferred's hold
// until the compact runs instead of NoteWaitStaleS (compact_at_task_end).
func MarkCompactDue(q Q, agent string, now int64, hold bool) error {
	if since, err := Cursor(q, compactDueKey(agent)); err != nil {
		return err
	} else if since == 0 {
		if err := SetCursor(q, compactDueKey(agent), now); err != nil {
			return err
		}
	}
	if !hold {
		return ClearCursor(q, compactHoldKey(agent))
	}
	return SetCursor(q, compactHoldKey(agent), 1)
}

// CompactDueSince is when a due context compact began to wait, 0 for none.
func CompactDueSince(q Q, agent string) (int64, error) { return Cursor(q, compactDueKey(agent)) }

func bgWaitKey(agent string) string { return "handoff_bg_wait:" + agent }

// MarkBackgroundWait keeps that a deferred handoff waits on the agent's background work, since now, and returns that first time: a later
// call keeps it until ClearDeferred, through the turns the agent takes meanwhile.
func MarkBackgroundWait(q Q, agent string, now int64) (int64, error) {
	since, err := Cursor(q, bgWaitKey(agent))
	if err != nil || since != 0 {
		return since, err
	}
	return now, SetCursor(q, bgWaitKey(agent), now)
}

func noteWaitKey(agent string) string { return "handoff_note_wait:" + agent }

// NoteWaitStaleS is how long a wait for the agent's note counts as one: a trigger that went away before it was acted on, or a session that
// ended mid-wait, leaves no handoff showing and does not hold the next wait to its time.
const NoteWaitStaleS = 600

// MarkNoteWait keeps that a handoff of this kind waits for the agent's note, since now; a call within a wait keeps its time.
func MarkNoteWait(q Q, agent, kind string, now int64) error {
	if _, _, kept, err := NoteWaitKept(q, agent, now); err != nil || kept {
		return err
	}
	return SetMeta(q, noteWaitKey(agent), fmt.Sprintf("%d:%s", now, kind))
}

// CloseOwedHandoff is NoteWaitKept for a wake: the wait counts while it is within NoteWaitStaleS, and for a session closed while it
// counted (closedAt, 0 for not closed), however late the wake. A mark left behind by a handoff that never went on owes nothing to a later close.
func CloseOwedHandoff(q Q, agent string, now, closedAt int64) (kind string, ok bool, err error) {
	kind, since, ok, err := NoteWait(q, agent)
	if err != nil || !ok {
		return "", false, err
	}
	return kind, now-since <= NoteWaitStaleS || (closedAt >= since && closedAt <= since+NoteWaitStaleS), nil
}

// ClearNoteWait ends the wait MarkNoteWait kept.
func ClearNoteWait(q Q, agent string) error { return SetMeta(q, noteWaitKey(agent), "") }

// NoteWaitKept is NoteWait while the wait still counts at now (NoteWaitStaleS); ok false for none or a stale one.
func NoteWaitKept(q Q, agent string, now int64) (kind string, since int64, ok bool, err error) {
	kind, since, ok, err = NoteWait(q, agent)
	return kind, since, ok && now-since <= NoteWaitStaleS, err
}

// NoteWait is the kind and start of the wait MarkNoteWait kept, ok false when none is kept.
func NoteWait(q Q, agent string) (kind string, since int64, ok bool, err error) {
	v, _, err := Meta(q, noteWaitKey(agent))
	if err != nil || v == "" {
		return "", 0, false, err
	}
	n, k, found := strings.Cut(v, ":")
	since, perr := strconv.ParseInt(n, 10, 64)
	return k, since, found && perr == nil, nil
}
