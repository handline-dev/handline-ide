package db

import (
	"database/sql"
	"errors"
	"time"

	"github.com/handline/handline/go/kit/sqltext"
)

// Turns (docs/design/turns.md): a task keeps its owner and carries a stack of turns above it. The top turn's agent acts on the task now;
// with no turn its owner does. task_turns is the truth; task_turn_push and task_turn_pop events are its history, written in the same step.

// MaxTurns is how many turns a task may carry at once.
const MaxTurns = 3

// StoppedTurnPrefix marks the contact turn put on a stopped agent's task.
const StoppedTurnPrefix = "stopped:"

// StoppedTurnTasks returns the tasks whose top contact turn is for agent's stop.
func StoppedTurnTasks(q Q, agent string) ([]int64, error) {
	return IDs(q, "SELECT u.task_id FROM task_turns u JOIN tasks t ON t.id = u.task_id WHERE u.evidence = ? AND u.pushed_by = 'daemon' AND u.pos = (SELECT MAX(pos) FROM task_turns WHERE task_id = u.task_id) AND t.done_evidence IS NULL AND t.discarded_by IS NULL", StoppedTurnPrefix+agent)
}

// Pop outcomes: the turn's work is accepted, or it goes back to the turn below with a note. Cleared is a stack emptied by a done, a draft,
// a discard or a reopen.
const (
	TurnPass     = "pass"
	TurnSendBack = "send_back"
	TurnCleared  = "cleared"
)

// TurnOnPassDone is a turn whose pass closes the task (a review of finished work). A person's turn that holds an agent's own done or
// handoff behind its later steps: TurnOnPassFinish runs that done again (Evidence, as the taskwrites held done keeps it),
// TurnOnPassHandoff hands the task to Turn.PassTo with Evidence as the note.
const (
	TurnOnPassDone    = "done"
	TurnOnPassFinish  = "finish"
	TurnOnPassHandoff = "handoff"
)

// TurnOnPassRun is the person's turn an agent's run proposal on the task is: Evidence is the proposal's id, and only its answer (Allow or
// Deny) or its withdrawal takes the turn off.
const TurnOnPassRun = "run"

// Turn is one turn on a task: who acts, what they were asked, who put them there and when, and what a pass does. Comment is the comment it
// was handed over with, 0 for a turn from before; Ask is that comment's text when there is one.
type Turn struct {
	Agent, Ask, By string
	Since          int64
	OnPass         string
	Evidence       string
	PassTo         string
	Comment        int64
}

// TurnAskSQL is the ask of the task_turns row named alias: its comment's text, else the ask stored with it.
func TurnAskSQL(alias sqltext.SQL) sqltext.SQL {
	return "COALESCE((SELECT body FROM task_comments WHERE id = " + alias + ".comment), " + alias + ".ask)"
}

// ActingSQL is the agent acting on the task row named alias: its top turn's, else its owner.
func ActingSQL(alias sqltext.SQL) sqltext.SQL {
	return "COALESCE((SELECT agent FROM task_turns WHERE task_id = " + alias + ".id ORDER BY pos DESC LIMIT 1), " + alias + ".owner)"
}

// Turns is task tid's stack, bottom first.
func Turns(q Q, tid int64) ([]Turn, error) {
	all, err := TurnsOf(q, []int64{tid})
	return all[tid], err
}

// TurnsOf is Turns of each of the tasks in one query; a task with no turn is absent.
func TurnsOf(q Q, tids []int64) (map[int64][]Turn, error) {
	out := map[int64][]Turn{}
	if len(tids) == 0 {
		return out, nil
	}
	rows, err := q.Query(string("SELECT task_id, agent, "+TurnAskSQL("u")+", pushed_by, since, COALESCE(on_pass, ''), COALESCE(evidence, ''), COALESCE(pass_to, ''), "+
		"COALESCE(comment, 0) FROM task_turns u WHERE task_id IN ("+sqltext.Marks(len(tids))+") ORDER BY task_id, pos"), Args(tids)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var t Turn
		cols := []any{&tid, &t.Agent, &t.Ask, &t.By, &t.Since, &t.OnPass, &t.Evidence, &t.PassTo, &t.Comment}
		if err := rows.Scan(cols...); err != nil {
			return nil, err
		}
		out[tid] = append(out[tid], t)
	}
	return out, rows.Err()
}

// Acting is the agent acting on task tid now, "" for no such task.
func Acting(q Q, tid int64) (string, error) {
	var a string
	err := q.QueryRow(string("SELECT "+ActingSQL("tasks")+" FROM tasks WHERE id = ?"), tid).Scan(&a)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return a, err
}

// PushTurn puts t on top of task tid's stack. The caller has checked the task is open, it carries fewer than MaxTurns, and t.Agent is
// neither its owner nor in the stack. A turn with a comment stores no ask of its own: the comment is its message.
func PushTurn(q Q, tid int64, t Turn) error {
	var n int
	if err := q.QueryRow("SELECT COUNT(*) FROM task_turns WHERE task_id = ?", tid).Scan(&n); err != nil {
		return err
	}
	ask := t.Ask
	if t.Comment != 0 {
		ask = ""
	}
	if _, err := q.Exec("INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since, on_pass, evidence, pass_to, comment) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		tid, n+1, t.Agent, ask, t.By, t.Since, NullStr(t.OnPass), NullStr(t.Evidence), NullStr(t.PassTo), nullInt(t.Comment, t.Comment != 0)); err != nil {
		return err
	}
	_, err := AddEvent(q, t.By, "task_turn_push", KV{K: "task_id", V: tid}, KV{K: "to", V: t.Agent}, KV{K: "ask", V: ask},
		KV{K: "on_pass", V: t.OnPass}, KV{K: "depth", V: n + 1}, KV{K: "comment", V: t.Comment})
	return err
}

// ReaskTopTurn asks task tid's top turn again, by `by`: hung on comment `comment` (whose text is ask), or with ask as its own text when comment is 0.
// False when it has no turn, or the same text is asked again with no comment. The text it replaced stays in a task_turn_ask event. The day a
// dated turn was asked for goes with the old ask: it waits from now, or from that day when it had come.
func ReaskTopTurn(q Q, tid int64, by, ask string, comment int64) (bool, error) {
	turns, err := Turns(q, tid)
	if err != nil || len(turns) == 0 || comment == 0 && turns[len(turns)-1].Ask == ask {
		return false, err
	}
	top := turns[len(turns)-1]
	stored := ask
	if comment != 0 {
		stored = ""
	}
	if _, err := q.Exec("UPDATE task_turns SET ask = ?, comment = ?, since = COALESCE(MIN(from_at, ?), since), from_at = NULL WHERE task_id = ? AND pos = ?",
		stored, nullInt(comment, comment != 0), time.Now().Unix(), tid, len(turns)); err != nil {
		return false, err
	}
	_, err = AddEvent(q, by, "task_turn_ask", KV{K: "task_id", V: tid}, KV{K: "agent", V: top.Agent}, KV{K: "from", V: top.Ask}, KV{K: "ask", V: ask},
		KV{K: "comment", V: comment})
	return err == nil, err
}

// AppendAsk keeps a discarded blocker visible on this person's existing turn, even below another turn.
func (turn Turn) AppendAsk(q Q, tid int64, by, ask string) (bool, error) {
	var pos int
	var before string
	err := q.QueryRow(string("SELECT pos, "+TurnAskSQL("u")+" FROM task_turns u WHERE task_id = ? AND agent = ? ORDER BY pos DESC LIMIT 1"), tid, turn.Agent).Scan(&pos, &before)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	after := before + "\n" + ask
	if _, err := q.Exec("UPDATE task_turns SET ask = ?, comment = NULL, since = COALESCE(MIN(from_at, ?), since), from_at = NULL WHERE task_id = ? AND pos = ?", after, time.Now().Unix(), tid, pos); err != nil {
		return false, err
	}
	_, err = AddEvent(q, by, "task_turn_ask", KV{K: "task_id", V: tid}, KV{K: "agent", V: turn.Agent}, KV{K: "from", V: before}, KV{K: "ask", V: after})
	return err == nil, err
}

// SetTurnFrom dates task tid's top turn: its person can act on it only from `from` on.
func SetTurnFrom(q Q, tid, from int64) error {
	_, err := q.Exec("UPDATE task_turns SET from_at = ? WHERE task_id = ? AND pos = (SELECT MAX(pos) FROM task_turns WHERE task_id = ?)", from, tid, tid)
	return err
}

// TurnDaysCome is how many dated turns' days have come by now.
func TurnDaysCome(q Q, now int64) (n int, err error) {
	err = q.QueryRow("SELECT COUNT(*) FROM task_turns WHERE from_at <= ?", now).Scan(&n)
	return n, err
}

// PopTurn takes the top turn off task tid by `by` with outcome and note, and answers it and the agent that acts now; ok false with no turn.
// rid is the task's return the pop sent the agent below, comment the comment that is its note; 0 for none.
func PopTurn(q Q, tid int64, by, outcome, note string, rid, comment int64, more ...KV) (top Turn, acting string, ok bool, err error) {
	turns, err := Turns(q, tid)
	if err != nil || len(turns) == 0 {
		return Turn{}, "", false, err
	}
	top = turns[len(turns)-1]
	if _, err := q.Exec("DELETE FROM task_turns WHERE task_id = ? AND pos = ?", tid, len(turns)); err != nil {
		return Turn{}, "", false, err
	}
	if acting, err = Acting(q, tid); err != nil {
		return Turn{}, "", false, err
	}
	kv := []KV{{K: "task_id", V: tid}, {K: "agent", V: top.Agent}, {K: "outcome", V: outcome}, {K: "note", V: note}, {K: "to", V: acting}}
	if rid != 0 {
		kv = append(kv, KV{K: "request_id", V: rid})
	}
	if comment != 0 {
		kv = append(kv, KV{K: "comment", V: comment})
	}
	_, err = AddEvent(q, by, "task_turn_pop", append(kv, more...)...)
	return top, acting, true, err
}

// ClearTurns empties task tid's stack by `by` (a done, a draft, a discard) and answers the turns it took off, bottom first. The top one's
// event says top (TurnPass for the review whose pass closed the task), the others' TurnCleared.
func ClearTurns(q Q, tid int64, by, top string) ([]Turn, error) {
	turns, err := Turns(q, tid)
	if err != nil || len(turns) == 0 {
		return nil, err
	}
	if _, err := q.Exec("DELETE FROM task_turns WHERE task_id = ?", tid); err != nil {
		return nil, err
	}
	for i := len(turns) - 1; i >= 0; i-- {
		outcome := TurnCleared
		if i == len(turns)-1 && top != "" {
			outcome = top
		}
		if _, err := AddEvent(q, by, "task_turn_pop", KV{K: "task_id", V: tid}, KV{K: "agent", V: turns[i].Agent}, KV{K: "outcome", V: outcome}); err != nil {
			return nil, err
		}
	}
	return turns, nil
}

// InStack is whether agent is task tid's owner or holds one of its turns.
func InStack(q Q, tid int64, agent string) (bool, error) {
	var n int
	err := q.QueryRow("SELECT (SELECT COUNT(*) FROM tasks WHERE id = ?1 AND owner = ?2) + (SELECT COUNT(*) FROM task_turns WHERE task_id = ?1 AND agent = ?2)",
		tid, agent).Scan(&n)
	return n > 0, err
}

// ReplaceTopTurn gives task tid's top turn to agent, as a handoff does while turns are open; false when it has none.
func ReplaceTopTurn(q Q, tid int64, agent string) (bool, error) {
	res, err := q.Exec("UPDATE task_turns SET agent = ?, evidence = CASE WHEN pushed_by = 'daemon' AND substr(evidence, 1, ?) = ? THEN NULL ELSE evidence END WHERE task_id = ? AND pos = (SELECT MAX(pos) FROM task_turns WHERE task_id = ?)",
		agent, len(StoppedTurnPrefix), StoppedTurnPrefix, tid, tid)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RemoveTurn takes agent's turn out from under the top of task tid's stack, the ones above moving down one, as a retired agent's leaves.
func RemoveTurn(q Q, tid int64, agent string) error {
	return DropTurn(q, tid, agent, TurnSendBack, "retired")
}

// DropTurn takes agent's turn out of task tid's stack with outcome and note, the ones above moving down one.
func DropTurn(q Q, tid int64, agent, outcome, note string) error {
	var pos int
	if err := q.QueryRow("SELECT pos FROM task_turns WHERE task_id = ? AND agent = ?", tid, agent).Scan(&pos); err != nil {
		return err
	}
	if _, err := q.Exec("DELETE FROM task_turns WHERE task_id = ? AND pos = ?", tid, pos); err != nil {
		return err
	}
	if _, err := q.Exec("UPDATE task_turns SET pos = pos - 1 WHERE task_id = ? AND pos > ?", tid, pos); err != nil {
		return err
	}
	_, err := AddEvent(q, agent, "task_turn_pop", KV{K: "task_id", V: tid}, KV{K: "agent", V: agent}, KV{K: "outcome", V: outcome}, KV{K: "note", V: note})
	return err
}
