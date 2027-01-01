package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/kit/sqltext"
)

// What the daemon starts by itself toward an agent ends after verdict.MaxTries tries. Every automatic message takes a Permit, which says
// what it is: news of something that happened (News), or one try of a chase the daemon keeps up by itself (CountTry).

// Permit is leave to send an automatic message. Only News and CountTry make one that sends.
type Permit struct{ cause string }

// News is the permit of news: something happened, it is told once, and it has no limit.
func News(cause string) Permit { return Permit{cause: cause} }

// Cause names what is sent; "" for a Permit nothing made.
func (p Permit) Cause() string { return p.cause }

// Chase is what one count is kept for: a cause, about an agent, on a task. Episode tells apart two spells of the same cause (a request's
// id, when background work began) where the task alone does not.
type Chase struct {
	Task, Episode int64
	Agent, Cause  string
}

// Tries is how far a chase has got: N tries, the last at At, and whether it was given up (Stopped, saying Why).
type Tries struct {
	N       int    `json:"n"`
	At      int64  `json:"at"`
	Mark    Mark   `json:"mark"`
	Stopped bool   `json:"stopped,omitempty"`
	Why     string `json:"why,omitempty"`
}

// Mark is how far anyone had acted on the task: its latest such event, and its latest progress note.
type Mark struct{ Event, Note int64 }

// after is whether something was done since old: either grew. A note cleared or a comment deleted is nothing done.
func (m Mark) after(old Mark) bool { return m.Event > old.Event || m.Note > old.Note }

// Due is whether the next try may be made: the gap after the nth try is n times base, so the gaps grow.
func (t Tries) Due(base, now int64) bool { return t.At == 0 || now >= t.At+base*int64(max(t.N, 1)) }

// Verdict is what CountTry says to do.
type Verdict int

const (
	// TryNow: make the try, with the permit.
	TryNow Verdict = iota
	// TryStop: the limit is reached now: say once that it has stopped.
	TryStop
	// TryNothing: it was said; be silent.
	TryNothing
)

const triesPrefix = "tries:"

func (c Chase) key() string {
	return fmt.Sprintf("%sT%d:%d:%s:%s", triesPrefix, c.Task, c.Episode, c.Agent, c.Cause)
}

// TriesOf is the chase's count. It starts again, keeping when it last tried, once an agent or a person has done something on the task.
func TriesOf(q Q, c Chase) (Tries, error) {
	mark, err := taskMark(q, c.Task)
	if err != nil {
		return Tries{}, err
	}
	return triesAt(q, c.key(), mark)
}

func triesAt(q Q, key string, mark Mark) (Tries, error) {
	var t Tries
	raw, found, err := Meta(q, key)
	if err != nil {
		return t, err
	}
	if found && raw != "" {
		if err := json.Unmarshal([]byte(raw), &t); err != nil {
			return Tries{}, fmt.Errorf("the tries of %s: %w", key, err)
		}
	}
	if mark.after(t.Mark) {
		t = Tries{At: t.At}
	}
	t.Mark = mark
	return t, nil
}

// CountTry counts one try of the chase at now. why is what is said, and shown on the task, once it is given up.
func CountTry(q Q, c Chase, why string, now int64) (Verdict, Permit, error) {
	t, err := TriesOf(q, c)
	if err != nil {
		return TryNothing, Permit{}, err
	}
	said, permit := TryNow, News(c.Cause)
	switch {
	case t.N < verdict.MaxTries:
		t.N, t.At = t.N+1, now
	case !t.Stopped:
		said, permit, t.Stopped, t.Why = TryStop, Permit{}, true, why
	default:
		return TryNothing, Permit{}, nil
	}
	return said, permit, saveTries(q, c, t)
}

// StoppedOn is why the daemon gave up asking agent about task tid, and when it last tried; ok false when it has not, or someone has done
// something on the task since.
func StoppedOn(q Q, tid int64, agent string) (why string, since int64, ok bool, err error) {
	names, err := MetaNames(q, fmt.Sprintf("%sT%d:", triesPrefix, tid))
	if err != nil || len(names) == 0 {
		return "", 0, false, err
	}
	mark, err := taskMark(q, tid)
	if err != nil {
		return "", 0, false, err
	}
	for _, name := range names {
		var task, episode int64
		var rest string
		if _, err := fmt.Sscanf(name, triesPrefix+"T%d:%d:%s", &task, &episode, &rest); err != nil || !strings.HasPrefix(rest, agent+":") {
			continue
		}
		t, err := triesAt(q, name, mark)
		if err != nil {
			return "", 0, false, err
		}
		if t.Stopped {
			return t.Why, t.At, true, nil
		}
	}
	return "", 0, false, nil
}

// actedKinds are the events of a task that an agent or a person writes by doing something on it.
var actedKinds = []string{"comment_add", "comment_edit", "task_handoff", "task_turn_push", "task_turn_pop", "task_turn_ask", "task_verdict",
	"edit_task", "block_task", "unblock_task", "queue_task", "draft_task", "release_task", "reopen_task", "task_start", "task_request",
	"task_screen_check", "mark_task_done"}

// daemonActors write events of those kinds on the daemon's own account.
var daemonActors = []string{"daemon", NoticeRequester, Gate}

// IsDaemonActor reports whether an actor is the daemon's own sender.
func IsDaemonActor(actor string) bool { return slices.Contains(daemonActors, actor) }

// taskMark moves when an agent or a person does something on task tid: a comment, a turn, a handoff, an edit, a progress note (kept on
// the task, or on the request it is worked for). Zero for no task.
func taskMark(q Q, tid int64) (Mark, error) {
	var mark Mark
	if tid == 0 {
		return mark, nil
	}
	err := q.QueryRow(string("SELECT COALESCE(MAX(id), 0) FROM events WHERE "+eventTask+" = ? AND kind IN ("+sqltext.Marks(len(actedKinds))+
		") AND agent NOT IN ("+sqltext.Marks(len(daemonActors))+")"), kindArgs(kindArgs([]any{tid}, actedKinds), daemonActors)...).Scan(&mark.Event)
	if err != nil {
		return mark, err
	}
	err = q.QueryRow("SELECT COALESCE(MAX(updated), 0) FROM meta WHERE value <> '' AND (name = ? OR name IN "+
		"(SELECT 'progress:' || request_id FROM task_requests WHERE task_id = ?))", fmt.Sprintf("progress-task:%d", tid), tid).Scan(&mark.Note)
	return mark, err
}

// TaskMark identifies the last work recorded on a task.
func TaskMark(q Q, tid int64) (Mark, error) { return taskMark(q, tid) }

// LastTaskAction is the latest task action by agent, excluding daemon notices.
func LastTaskAction(q Q, tid int64, agent string) (int64, error) {
	var at sql.NullInt64
	args := kindArgs([]any{tid, agent}, actedKinds)
	err := q.QueryRow(string("SELECT MAX(ts) FROM events WHERE "+eventTask+" = ? AND agent = ? AND kind IN ("+sqltext.Marks(len(actedKinds))+")"), args...).Scan(&at)
	return at.Int64, err
}

// UnstopChase takes a give-up back that could not be said, so it is said at the next try.
func UnstopChase(q Q, c Chase) error {
	t, err := TriesOf(q, c)
	if err != nil || !t.Stopped {
		return err
	}
	t.Stopped = false
	return saveTries(q, c, t)
}

// NudgeChase is the reminders of request head left open by agent; task is the head's task, 0 for none.
func NudgeChase(agent string, task, head int64) Chase {
	return Chase{Task: task, Episode: head, Agent: agent, Cause: "nudge"}
}

// ForgetTries drops the chase's count: what it was after has happened.
func ForgetTries(q Q, c Chase) error { return ClearMeta(q, c.key()) }

// UncountTry takes the latest try back: it was never given (refused at a usage limit, taken back before it was typed), which is a wait.
func UncountTry(q Q, c Chase) error {
	t, err := TriesOf(q, c)
	if err != nil || t.N == 0 {
		return err
	}
	t.N--
	return saveTries(q, c, t)
}

// StopChase marks a chase whose end was already said elsewhere, so the task shows it.
func StopChase(q Q, c Chase, why string) error {
	t, err := TriesOf(q, c)
	if err != nil || t.Stopped {
		return err
	}
	t.Stopped, t.Why = true, why
	return saveTries(q, c, t)
}

func saveTries(q Q, c Chase, t Tries) error {
	raw, err := json.Marshal(t)
	if err != nil {
		return err
	}
	return SetMeta(q, c.key(), string(raw))
}
