// Package taskwrites serves the write methods of the task board: each makes its change and records its result in one
// transaction (rpc.Conn.Effect).
package taskwrites

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/ownercomments"
)

// CancelVerdict is what a request the founder cancels says it was closed under.
const CancelVerdict = "withdrawn by the owner"

// Teller is what follows a write once it has committed: the typed says and the deliveries after its commit
// (the supervisor's telling layer). A nil Teller tells nothing.
type Teller interface {
	// Background runs fn after the caller returns, as one of the tellings the daemon waits on before it closes.
	Background(name string, fn func())
	// CommentChanged tells whom a comment concerns (the agents it names with @, only those; naming no one, the task's holder and who it answers
	// to) that it was added, edited or deleted (what), with the comment's text: at once when now, else a reader mid-turn hears at the end of its turn.
	// skip leaves out the agents another delivery already carries the comment to; the comment stays on the task.
	CommentChanged(tid, mid int64, by, what, text string, now bool, skip []string)
	// CommentRecipients is who CommentChanged would tell of a comment by `by` with this text, and why, without telling anyone. A missing task is nil, false.
	CommentRecipients(tid int64, by, text string, now bool) ([]Recipient, bool)
	// PassedPause has the agent take the task task.send_now let through at once.
	PassedPause(agent string)
	// QueueDelivered sends a queued task to its free owner, or raises the founder's card, and answers what happened.
	QueueDelivered(tid int64, by string, queued bool) string
	// Discarded types the says a discard wrote, moves the owner on to its next task, advances the owners it freed, and removes the inbox
	// files of the requests it closed.
	Discarded(owner string, told []db.Notice, freed []string)
	// Released stops the owner on the held requests a release ended, tells the requesters of the queued ones it closed (why is the reason on
	// them), moves the queues up, and answers a phrase for each ("#12 ended; w told to stop").
	Released(tid int64, why string, retired []Retired) []string
	// Cancelled is what the founder's cancel leaves before the discard's own telling: each request it closed told like any cancel, and the
	// owner typed a stop when it held the task without a delivery to stop it (stop).
	Cancelled(tid int64, by, owner string, stop bool, closed []Retired)
	// Done is what a done task leaves after the commit: the owner moves on to its next task, and
	// (finished) the tasks it was the last blocker of are released; the says it wrote are typed. finished is false when only a leftover request
	// of an already done task was settled.
	Done(tid int64, by, owner string, told []db.Notice, finished bool)
	DoneReserved(tid int64, by, owner string, told []db.Notice, finished bool)
	// ReserveNext picks the next task in the finish transaction; its telling runs after commit.
	ReserveNext(tx *sql.Tx, agent string) (string, func(), error)
	// TaskAsk routes the request that delivers a task to its owner, in the transaction of the write that opens or moves it: the request row (a
	// refusal's denial row too, which stands), then within once the ask is allowed. The ask's telling waits for the commit
	// (Asked.After).
	TaskAsk(tx *sql.Tx, in AskReq) (*Asked, error)
	// HandoffRetire closes a request of the old owner's quietly (done, nobody told, the decision task it is the card of not settled), in the
	// transaction of the move. told, nil when the request was already closed, runs after the commit.
	HandoffRetire(tx *sql.Tx, rid int64, verdict string) (told func(), err error)
	// HandedOver is what a committed handoff leaves: the requests it closed told, the old owner moved on, the new owner typed the task. It
	// answers the lines the reply adds.
	HandedOver(h Handover) string
	// Edited is what a committed task.edit leaves: a changed body told to the holder of a doing task, a task that changed hands sent on to its new
	// owner, an owner whose last blocker cleared or whose current task got one moved on.
	Edited(ed Edited)
	// SayOnTask writes by's say of text to the founder, linked to task tid, in the transaction that opened it: ok false with why when it is
	// refused. after types it once the write commits.
	SayOnTask(tx *sql.Tx, tid int64, by, text string) (ok bool, why string, after func(), err error)
	// Notified delivers the notices a write left for the people a task's change concerns (tellTask).
	Notified(told []db.Notice)
	// ForTemps is whether a task by opens for agent now waits, queued and unsent, for a temp of it (agent mid-turn, or a temp of it at work),
	// and the words that say where it went; false when it is asked of agent at once.
	ForTemps(q db.Q, by, agent, device string) (hold bool, where string)
	// SeatNote writes seat's note to the agent it stands in for as a message, in the transaction of the write; its telling waits for the
	// commit (Asked.After).
	SeatNote(tx *sql.Tx, seat, agent, body string) (*Asked, error)
}

// Recipient is an agent a comment is told to, and why: asked (named with @), last_writer, assignee or owner (Teller.CommentRecipients).
type Recipient struct {
	Agent string `json:"agent"`
	Why   string `json:"why"`
}

// Pages is the agents' open browser pages, which a comment with page puts before the person it asks.
type Pages interface {
	// Open is whether agent has its browser page open on its machine.
	Open(agent string) bool
}

// toQueued and toDraft are what queueMethod makes of a task.
const (
	toQueued = true
	toDraft  = false
)

// Register adds the task writes to the server's table. One that tells an agent may wake its session first, so it Waits.
type BringFinish func(context.Context, string, string, string, int64, int64, string) (string, error)

func Register(s *rpc.Server, home string, tell Teller, decide CardDecider, pages Pages, brings ...BringFinish) {
	var bring BringFinish
	if len(brings) > 0 {
		bring = brings[0]
	}
	s.Register("task.discard", rpc.Method{Waits: true, Handler: discardMethod(home, tell)})
	s.Register("task.queue", rpc.Method{Waits: true, Handler: queueMethod(home, tell, toQueued)})
	s.Register("task.draft", rpc.Method{Waits: true, Handler: queueMethod(home, tell, toDraft)})
	s.Register("task.progress", rpc.Method{Handler: progress})
	s.Register("progress.get", rpc.Method{Handler: progressGet})
	s.Register("task.begin", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) { return begin(c, p) }})
	s.BringFinish = bring
	s.Register("task.handoff", rpc.Method{Waits: true, Handler: handoffMethod(home, tell)})
	s.Register("land.handoff", rpc.Method{Read: true, Handler: landHandoffMethod})
	s.Register("task.turn.pop", rpc.Method{Waits: true, Handler: turnPopMethod(home, tell)})
	s.Register("task.new", rpc.Method{Waits: true, Handler: newMethod(home, tell)})
	s.Register("task.edit", rpc.Method{Waits: true, Handler: editMethod(home, tell)})
	s.Register("task.ok", rpc.Method{Waits: true, Handler: okMethod(home, tell)})
	s.Register("task.redo", rpc.Method{Waits: true, Handler: redoMethod(home, tell)})
	s.Register("task.start", rpc.Method{Handler: start})
	s.Register("task.reopen", rpc.Method{Waits: true, Handler: reopenMethod(home, tell)})
	s.Register("task.done", rpc.Method{Waits: true, Handler: doneMethod(home, tell, decide)})
	s.Register("task.request", rpc.Method{Handler: requestMethod(home)})
	s.Register("task.release", rpc.Method{Waits: true, Handler: releaseMethod(home, tell)})
	s.Register("task.wait", rpc.Method{Waits: true, Handler: waitMethod(home, tell)})
	s.Register("task.merge", rpc.Method{Waits: true, Handler: mergeMethod(home, tell)})
	s.Register("task.comment.add", rpc.Method{Waits: true, Handler: commentAdd(home, tell, pages)})
	s.Register("task.comment.edit", rpc.Method{Waits: true, Handler: commentEdit(home, tell)})
	s.Register("task.comment.delete", rpc.Method{Waits: true, Handler: commentDelete(home, tell)})
	s.Register("task.comment.recipients", rpc.Method{Handler: commentRecipients(tell)})
	s.Register("task.seen", rpc.Method{Handler: seenMethod})
	s.Register("task.send_now", rpc.Method{Handler: sendNowMethod(home, tell)})
}

func claimImages(tx *sql.Tx, home, by, text, was, field string) error {
	return attachments.New(home).ClaimText(tx, text, was, field, !actor.IsPerson(by))
}

func taskID(p map[string]any) (int64, error) {
	n, ok := rpc.AsInt(p["task"])
	if !ok {
		return 0, rpc.BadParam("task is a task number", "task")
	}
	return n, nil
}

func commentID(p map[string]any) (int64, error) {
	n, ok := rpc.AsInt(p["comment"])
	if !ok {
		return 0, rpc.BadParam("comment must be a comment's number", "comment")
	}
	return n, nil
}

func text(p map[string]any, key string) (string, error) {
	s, ok := p[key].(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", rpc.BadParam(key+" is text and not empty", key)
	}
	return s, nil
}

func accepted(said string, more map[string]any) map[string]any {
	out := map[string]any{"accepted": true, "said": said}
	for k, v := range more {
		out[k] = v
	}
	return out
}

// refusal is an action's "no": a missing task is not_found, anything else refused.
func refusal(msg string) error {
	if strings.HasPrefix(msg, "no task T") {
		e := rpc.NotFoundError(msg)
		e.Data = map[string]any{"what": "task"}
		return e
	}
	return rpc.Refused(msg, "", "")
}

// refusalOr is err when there is one, else the refusal msg.
func refusalOr(msg string, err error) error {
	if err != nil {
		return err
	}
	return refusal(msg)
}

func hasTask(tx *sql.Tx, tid int64) (bool, error) {
	var n int
	err := tx.QueryRow("SELECT COUNT(*) FROM tasks WHERE id = ?", tid).Scan(&n)
	return n > 0, err
}

// commentOf is the comment `mid` of task `tid`, or not_found.
func commentOf(tx *sql.Tx, tid, mid int64) (author, body string, err error) {
	var of int64
	switch err = tx.QueryRow("SELECT task_id, author, body FROM task_comments WHERE id = ?", mid).Scan(&of, &author, &body); {
	case err == sql.ErrNoRows || (err == nil && of != tid):
		e := rpc.NotFoundError(fmt.Sprintf("T%d has no comment %d", tid, mid))
		e.Data = map[string]any{"what": "comment", "name": fmt.Sprint(mid)}
		return "", "", e
	}
	return author, body, err
}

// guard: a comment is anyone's to add; only its author or an owner (owner: by's role as its call proves it) edits or deletes it.
func guard(by, author string, mid int64, owner bool) error {
	if by == author || owner {
		return nil
	}
	return refusal(fmt.Sprintf("comment %d is %s's: only its author or an owner edits or deletes it", mid, author))
}

func personWordsRefusal(by, author string) string {
	if actor.IsPerson(author) && by != author {
		return fmt.Sprintf("this is %s's own message and stays as they wrote it: add a comment instead", author)
	}
	return ""
}

// keepOwners keeps comment mid, which an owner's call just added on task tid, as theirs where no agent writes: after the commit, so a
// record never names a comment that is not there. A task closed meanwhile has its records forgotten again, as its close would have.
// The role is the caller's as the connection proved it: the founder key, or a paired device of a person whose role is owner.
func keepOwners(q db.Q, home string, tid, mid int64, author string, out map[string]any) {
	err := ownercomments.Keep(home, tid, mid, author)
	if err == nil {
		var t *db.Task
		if t, err = db.GetTask(q, tid); err == nil && (t == nil || t.DoneAt.Valid || t.DiscardedAt.Valid) {
			err = ownercomments.Forget(home, tid)
		}
	}
	if err != nil {
		addTail(out, fmt.Sprintf("comment %d could not be kept as yours where agents cannot write, so it approves no change: %v", mid, err))
	}
}

// ownerNotes are the comments an owner's write added on task tid as theirs, for keepOwners: from is the newest comment when the write
// began, read under the write's lock (the store begins every transaction immediate), so a newer comment of theirs is one this write added.
type ownerNotes struct {
	tid, from int64
	by        string
	ids       []int64
}

// effect runs fn as the write, noting what it added as the owner's.
func (n *ownerNotes) effect(fn func(*sql.Tx) (map[string]any, error)) func(*sql.Tx) (map[string]any, error) {
	return func(tx *sql.Tx) (map[string]any, error) {
		var err error
		if n.from, err = db.NewestComment(tx); err != nil {
			return nil, err
		}
		out, err := fn(tx)
		if err != nil {
			return out, err
		}
		n.ids, err = db.CommentsAfter(tx, n.tid, n.by, n.from)
		return out, err
	}
}

func (n *ownerNotes) keep(q db.Q, home string, out map[string]any) {
	for _, mid := range n.ids {
		keepOwners(q, home, n.tid, mid, n.by, out)
	}
}

// The holder of a doing task is not told of a comment change here: the telling is a typed say, the delivery layer's.

func commentAdd(home string, tell Teller, pages Pages) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		me := c.Caller.Actor()
		req, err := commentParams(p, home, me)
		if err != nil {
			return nil, err
		}
		store := attachments.New(home)
		files, err := store.AddFiles(c.Server().DB, home, me, c.Caller.Role == "owner", req.filePaths) // read before the write: a video is large
		if err != nil {
			return nil, err
		}
		e := &commentRun{commentReq: req, c: c, home: home, tell: tell, me: me, store: store, pages: pages, files: files}
		out, err := c.Effect(e.write)
		if err == nil && c.Caller.Role == "owner" && e.added > 0 {
			keepOwners(c.Server().DB, home, e.tid, e.added, me, out)
		}
		e.after(out, err)
		return out, err
	}
}

// turnPerson refuses a turn to a removed person; human was resolved to the task's person with the turn's other words.
func turnPerson(tx *sql.Tx, to string) error {
	if !actor.IsPerson(to) {
		return nil
	}
	var removed sql.NullInt64
	if err := tx.QueryRow("SELECT removed_at FROM people WHERE id = ?", to[1:]).Scan(&removed); errors.Is(err, sql.ErrNoRows) || removed.Valid {
		return refusal(to + " is no person here")
	} else if err != nil {
		return err
	}
	return nil
}

// turnParams are a comment's turn: who it hands the task to ("" for none) and, for a review, the evidence a pass of it closes the task with.
func turnParams(p map[string]any, home string) (to, evidence string, err error) {
	if to, err = optText(p, "turn"); err != nil {
		return "", "", err
	}
	if evidence, err = optText(p, "done"); err != nil {
		return "", "", err
	}
	switch {
	case evidence != "" && (to == "" || actor.IsPerson(to)):
		return "", "", rpc.BadParam("done goes with a turn to an agent: a review whose pass closes the task", "done")
	case to != "" && !actor.IsPerson(to) && !contains(paths.ListAgents(home), to):
		e := rpc.NotFoundError("no agent named " + to)
		e.Data = map[string]any{"what": "agent", "name": to}
		return "", "", e
	}
	return to, evidence, nil
}

// commentRecipients is task.comment.recipients: who task.comment.add would tell, by the same rule (Teller.CommentRecipients), nothing written.
func commentRecipients(tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		tid, err := taskID(p)
		if err != nil {
			return nil, err
		}
		body, err := text(p, "text")
		if err != nil {
			return nil, err
		}
		if body, err = c.MentionsOn(tid, body); err != nil { // as add would store it
			return nil, err
		}
		now, err := optionalBool(p, "now")
		if err != nil {
			return nil, err
		}
		out := []Recipient{}
		if tell != nil {
			got, found := tell.CommentRecipients(tid, c.Caller.Actor(), body, now)
			if !found {
				return nil, refusal(fmt.Sprintf("no task T%d", tid))
			}
			out = append(out, got...)
		}
		return map[string]any{"recipients": out}, nil
	}
}

func commentEdit(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		tid, err := taskID(p)
		if err != nil {
			return nil, err
		}
		body, err := text(p, "text")
		if err != nil {
			return nil, err
		}
		mid, err := commentID(p)
		if err != nil {
			return nil, err
		}
		out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			if ok, err := hasTask(tx, tid); err != nil || !ok {
				if err != nil {
					return nil, err
				}
				return nil, refusal(fmt.Sprintf("no task T%d", tid))
			}
			author, was, err := commentOf(tx, tid, mid)
			if err != nil {
				return nil, err
			}
			if err := guard(c.Caller.Actor(), author, mid, c.Caller.Role == "owner"); err != nil {
				return nil, err
			}
			if why := personWordsRefusal(c.Caller.Actor(), author); why != "" {
				return nil, refusal(why)
			}
			if body, err = c.MentionsOn(tid, body); err != nil {
				return nil, err
			}
			if body == was {
				return nil, refusal(fmt.Sprintf("comment %d already reads that way - nothing to edit", mid))
			}
			if err := claimImages(tx, home, c.Caller.Actor(), body, was, "text"); err != nil {
				return nil, err
			}
			if err := db.EditComment(tx, mid, c.Caller.Actor(), body); err != nil {
				return nil, err
			}
			return accepted(fmt.Sprintf("comment %d on T%d edited", mid, tid), nil), nil
		})
		if err == nil && tell != nil {
			tell.CommentChanged(tid, mid, c.Caller.Actor(), "edited", body, false, nil)
		}
		return out, err
	}
}

func commentDelete(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		tid, err := taskID(p)
		if err != nil {
			return nil, err
		}
		mid, err := commentID(p)
		if err != nil {
			return nil, err
		}
		out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			if ok, err := hasTask(tx, tid); err != nil || !ok {
				if err != nil {
					return nil, err
				}
				return nil, refusal(fmt.Sprintf("no task T%d", tid))
			}
			author, _, err := commentOf(tx, tid, mid)
			if err != nil {
				return nil, err
			}
			if err := guard(c.Caller.Actor(), author, mid, c.Caller.Role == "owner"); err != nil {
				return nil, err
			}
			var hung int
			if err := tx.QueryRow("SELECT COUNT(*) FROM task_turns WHERE comment = ?", mid).Scan(&hung); err != nil {
				return nil, err
			}
			if hung > 0 {
				return nil, refusal(fmt.Sprintf("comment %d is what a turn on T%d asks: edit it instead; the turn comes off with its answer", mid, tid))
			}
			if err := db.DeleteComment(tx, mid, c.Caller.Actor()); err != nil {
				return nil, err
			}
			if err := attachments.UnlinkComment(tx, mid); err != nil {
				return nil, err
			}
			if err := ownercomments.Drop(home, tid, mid); err != nil { // before the commit: a rollback leaves the comment, unkept
				return nil, err
			}
			return accepted(fmt.Sprintf("comment %d deleted from T%d", mid, tid), nil), nil
		})
		if err == nil && tell != nil {
			tell.CommentChanged(tid, mid, c.Caller.Actor(), "deleted", "", false, nil)
		}
		return out, err
	}
}

// asksOthers is whether by's comment on task tid names agents, none of them the one below the top of turns: it asks them, not the holder.
func asksOthers(tx *sql.Tx, home string, tid int64, by, text string, turns []db.Turn) bool {
	t, err := getTask(tx, tid)
	if err != nil || t == nil {
		return false
	}
	if w, err := addr.Of(tx, by, ""); err == nil {
		if m, err := addr.Mentions(tx, w, text); err == nil {
			text = m
		}
	}
	below, err := paths.Reaches(tx, Below(turns, t.Owner))
	if err != nil {
		return false
	}
	agents := paths.ListAgents(home)
	named := false
	for _, k := range addr.Refs(text) {
		if !slices.Contains(agents, k) {
			continue
		}
		if r, err := paths.Reaches(tx, k); err != nil || k == below || r == below {
			return false
		}
		named = true
	}
	return named
}
