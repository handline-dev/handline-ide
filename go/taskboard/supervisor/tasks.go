package supervisor

import (
	"database/sql"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// The task calls the supervisor makes: the owner's current task and advancing it, the "unblocked" and result notices,
// comment says. They run after the write that caused them has committed, on the database itself.

// linkDelivery links a task to the request that delivers it, and makes it the owner's current task if it holds none yet.
func (e *Env) linkDelivery(q db.Q, tid int64, owner string, rid int64) {
	check(db.LinkRequest(q, tid, rid))
	if !actor.IsPerson(owner) {
		if _, held := ok2(db.CurrentTask(q, owner)); !held {
			check(db.SetCurrentTask(q, owner, tid, true))
		}
	}
}

// noteRefusal: a delivery of tid was refused. refused (the caller's, if it wants to say so) gets the text, and the event log gets it once -
// not again while the task's latest event is this same refusal, since every advance for its owner retries it.
func (e *Env) noteRefusal(q db.Q, agent string, tid int64, msg string, refused map[int64]string) {
	if refused != nil {
		refused[tid] = msg
	}
	var kind, payload sql.NullString
	err := q.QueryRow("SELECT kind, payload FROM events WHERE CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END = ? ORDER BY id DESC LIMIT 1", tid).Scan(&kind, &payload)
	if err != nil && err != sql.ErrNoRows {
		check(err)
	}
	if err == nil && kind.String == "task_deliver_refused" {
		var why sql.NullString
		check(q.QueryRow("SELECT json_extract(?, '$.why')", payload.String).Scan(&why))
		if why.Valid && why.String == msg {
			return
		}
	}
	must(db.AddEvent(q, agent, "task_deliver_refused", db.KV{K: "task_id", V: tid}, db.KV{K: "why", V: msg}))
	e.tellRefusal(q, agent, tid, msg)
}

// tellRefusal tells the agent that opened tid (db.NoticeTo) that it sits queued because its delivery was refused; when that is no agent
// it is a warning on the founder's turn. Not TellAbout: a say, and NoteUndelivered is the founder's side.
func (e *Env) tellRefusal(q db.Q, agent string, tid int64, msg string) {
	now := time.Now().Unix()
	to := db.NoticeTo(must(db.GetTask(q, tid)), agent)
	if actor.IsPerson(to) || !e.registered(to) {
		check(db.NoteUndelivered(q, db.RefusedTaskPrefix, tid, now, agent, msg))
		return
	}
	text := fmt.Sprintf("T%d could not be delivered to %s and is waiting: %s", tid, addr.Ref(agent), msg)
	rid := must(db.AddRequest(q, db.NewRequest{Requester: db.NoticeRequester, Target: to, Body: text, Kind: "say"}))
	check(db.LinkRequest(q, tid, rid))
	check(db.WatchNotice(q, tid, to, text, now))
	e.Push(q, to, rid)
}

// selfDelivery is a task handed back to the agent that queued it: not a request to itself but its own work, carrying the answers that came
// back on the task so far.
func (e *Env) selfDelivery(q db.Q, agent string, task *db.Task) int64 {
	body := task.Title
	for _, linked := range must(db.TaskRequests(q, task.ID)) {
		r := must(db.GetRequest(q, linked.ID))
		if r.Reason.Valid && r.Reason.String != "" {
			body += fmt.Sprintf("\n\nanswer to %s: %s", db.MsgName(q, r.ID), r.Reason.String)
		}
	}
	return must(db.AddRequest(q, db.NewRequest{Requester: db.NoticeRequester, Target: agent, Body: body, Kind: "task"}))
}

// queuedBody is what a queued task's delivery says: its title, or for a story's sub-task the branch it is committed on, after its brief and
// plan when it has one (marked OK or not, with its version, which plan answers; 0 for none), so the agent works to the plan the founder read.
// base is asked for the default branch of the agent's repository (landsOn), only when a branch is named.
func queuedBody(q db.Q, t *db.Task, base func() string) (body string, plan int) {
	brief := briefOf(q, t)
	branch := must(db.StoryBranch(q, t.ID))
	if branch == "" {
		return brief, 0
	}
	where := branchLine(branch, base())
	p := must(db.TaskPlan(q, t.ID))
	if p == nil {
		return brief + "\n\n" + where + ".", 0
	}
	mark := "not yet OK by the founder"
	if p.OK != nil {
		mark = "OK by the founder"
	}
	return fmt.Sprintf("%s\n\nPlan, version %d (%s):\n%s\n\n%s. In your result, say what you changed from the plan.", strings.TrimSpace(brief),
		len(p.Versions), mark, strings.TrimSpace(p.Current().Text), where), len(p.Versions)
}

// briefOf is what task t asks: the brief its opener wrote (a draft's, or one held for a temp), else its title.
func briefOf(q db.Q, t *db.Task) string {
	rid, requester, body, err := db.TaskBrief(q, t.ID)
	check(err)
	if rid != 0 && requester == t.OpenedBy && strings.TrimSpace(body) != "" {
		return strings.TrimSpace(body)
	}
	return t.Title
}

// AdvanceCurrentTask moves the agent on to its next open task, by priority then age, once the current one stops being worth holding. True if
// anything changed: the caller's cue to push a delivery now. The founder holds no current-task row, so this is a no-op for it. A candidate with
// nothing out yet is delivered here, through the same Ask task_new used (on behalf of queued_by, read from our own db). A refusal is recorded and
// skipped; refused, if given, is filled with {task id: the refusal text} for a caller that owes it to whoever queued the task. Run it after the
// write that made it due has committed.
func (e *Env) AdvanceCurrentTask(q db.Q, agent string) (changed bool, refused map[int64]string, err error) {
	defer Catch(&err)
	refused = map[int64]string{}
	if actor.IsPerson(agent) || must(db.CurrentTaskStillAsking(q, agent)) {
		return false, refused, nil
	}
	_, hadBefore := ok2(db.CurrentTask(q, agent))
	busy := e.seatsBusy(agent) // a seat of it works: what a seat would take waits for one (hireTemps)
	for _, w := range must(db.WaitingTasks(q, agent)) {
		if busy && !ownTask(w.Task, agent) {
			continue
		}
		if e.makeCurrent(q, agent, w, refused) {
			return true, refused, nil
		}
	}
	check(db.SetCurrentTask(q, agent, 0, false))
	return hadBefore, refused, nil
}

// makeCurrent makes w the agent's current task and delivers it: its own queued request goes to the front, or a new one is asked. False when
// the routing refused the ask (noted in refused).
func (e *Env) makeCurrent(q db.Q, agent string, w db.WaitingTask, refused map[int64]string) bool {
	if w.Req != nil {
		check(db.SetCurrentTask(q, agent, w.Task.ID, true))
		check(db.PromoteToFront(q, w.Req.ID))
		return true
	}
	if w.Task.QueuedBy.String == agent {
		rid := e.selfDelivery(q, agent, w.Task)
		check(db.SetCurrentTask(q, agent, w.Task.ID, true))
		e.linkDelivery(q, w.Task.ID, agent, rid)
		if movedOff(q, agent, w.Task.ID, rid) {
			return false
		}
		e.Push(q, agent, rid)
		return true
	}
	body, plan := queuedBody(q, w.Task, func() string { return e.landsOn(q, agent) })
	out, aerr := e.Ask(q, AskIn{Target: agent, Body: body, Requester: w.Task.QueuedBy.String, Kind: "task", OnBehalfOf: true, Notify: true,
		Forward: Forward{Task: w.Task.ID, Carries: db.ForwardQueue}})
	check(aerr)
	if !out.OK {
		e.noteRefusal(q, agent, w.Task.ID, out.Finish(), refused)
		return false
	}
	if plan != 0 {
		check(db.AddPlanSent(q, w.Task.ID, out.RID, plan))
	}
	check(db.SetCurrentTask(q, agent, w.Task.ID, true))
	e.linkDelivery(q, w.Task.ID, agent, out.RID)
	if movedOff(q, agent, w.Task.ID, out.RID) {
		return false
	}
	out.Finish()
	return true
}

// movedOff takes back delivery rid of tid when a write that committed after agent's waiting tasks were read gave tid to someone else (an
// edit or a handoff on another goroutine). It runs after the link and the current-task row are written, so a move committed later finds
// both and undoes them itself.
func movedOff(q db.Q, agent string, tid, rid int64) bool {
	if t := must(db.GetTask(q, tid)); t != nil && t.Acting == agent {
		return false
	}
	must(db.CloseIfQueued(q, rid, "withdrawn", "moved before it went out"))
	if cur, held := ok2(db.CurrentTask(q, agent)); held && cur == tid {
		check(db.SetCurrentTask(q, agent, 0, false))
	}
	return true
}

// AdvanceToDormantBlocker delivers, while the agent's current task is still asking, a task that current task waits on through a dormant
// self-block (one agent holds both, so the wait does not count) and that waits behind it: otherwise the held task waits on its own blocker
// and the blocker on the held task, and everything else of the agent's waits behind both. True when one was delivered.
func (e *Env) AdvanceToDormantBlocker(q db.Q, agent string) (changed bool, err error) {
	defer Catch(&err)
	cur, ok := ok2(db.CurrentTask(q, agent))
	if !ok {
		return false, nil
	}
	dormant := map[int64]bool{}
	for _, b := range must(db.DormantBlockers(q, cur)) {
		dormant[b] = true
	}
	if len(dormant) == 0 {
		return false, nil
	}
	refused := map[int64]string{}
	for _, w := range must(db.WaitingTasks(q, agent)) {
		if dormant[w.Task.ID] && e.makeCurrent(q, agent, w, refused) {
			return true, nil
		}
	}
	return false, nil
}

// QueueDeliver is what queuing does after its write commits: the task goes out now if its owner is free. row is the task as it was before.
func (e *Env) QueueDeliver(q db.Q, tid int64, by string, queued bool, row *db.Task) (msg string, err error) {
	defer Catch(&err)
	if queued && actor.IsPerson(row.Acting) {
		// The founder holds no current task, so nothing advances it: queuing is putting the card back on their board.
		out, aerr := e.Ask(q, AskIn{Target: row.Acting, Body: row.Title, Requester: row.OpenedBy, Kind: "task", OnBehalfOf: true, Notify: true,
			Forward: Forward{Task: tid, Carries: db.ForwardQueue}})
		if aerr != nil {
			return "", aerr
		}
		text := out.Finish()
		if !out.OK {
			return fmt.Sprintf("task T%d is queued (%s) but its card was not raised: %s", tid, addr.Ref(by), text), nil
		}
		e.linkDelivery(q, tid, actor.OwnerKey, out.RID)
		return fmt.Sprintf("task T%d is queued (%s) - its card is on the founder's board", tid, addr.Ref(by)), nil
	}
	word := "draft"
	if queued {
		word = "queued"
		// advance's own answer says whether the owner's current task moved on at all, not whether it landed on tid; the task's state says which happened.
		changed, refused, aerr := e.AdvanceCurrentTask(q, row.Acting)
		if aerr != nil {
			return "", aerr
		}
		if changed {
			e.Push(q, row.Acting, 0)
		}
		if st := must(db.TaskState(q, must(db.GetTask(q, tid)))); st == "doing" {
			return fmt.Sprintf("task T%d is queued (%s) - %s was free, so it went out now", tid, addr.Ref(by), addr.Ref(row.Acting)), nil
		}
		if why, ok := refused[tid]; ok { // queued, but not sent, and the approver is told why
			return fmt.Sprintf("task T%d is queued (%s) but was not sent to %s: %s", tid, addr.Ref(by), addr.Ref(row.Acting), why), nil
		}
	}
	return fmt.Sprintf("task T%d is %s (%s)", tid, word, addr.Ref(by)), nil
}

// ---------------------------------------------------------------- unblocked and result notices

// notifyUnblocked is told once, as a durable request linked to the task. Never called when the closer is the owner.
func (e *Env) notifyUnblocked(q db.Q, depTID int64, owner, closer string, closedTID int64, how string) db.Notice {
	text := fmt.Sprintf("task T%d is unblocked - T%d, its last open blocker, %s", depTID, closedTID, how)
	closed := must(db.GetTask(q, closedTID))
	if closed.DoneEvidence.Valid && closed.DoneEvidence.String != "" && !(closed.ParentTask.Valid && closed.ParentTask.Int64 == depTID) {
		text += ": " + closed.DoneEvidence.String // a child's result is told on its own, by childResultNotice
	}
	rid := must(db.AddRequest(q, db.NewRequest{Requester: db.NoticeRequester, Target: owner, Body: text, Kind: "say"}))
	check(db.LinkRequest(q, depTID, rid))
	must(db.AddEvent(q, closer, "task_unblocked", db.KV{K: "task_id", V: depTID}, db.KV{K: "request_id", V: rid}, db.KV{K: "closed_task", V: closedTID},
		db.KV{K: "after_request", V: must(db.NewestRequest(q))}))
	return db.Notice{RID: rid, To: owner, Text: text, Unblocked: depTID}
}

func oneSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

// tellAssigneeIdle: a done that leaves its assignee with nothing it can start (no task doing, and none queued without an open blocker) is
// something gone wrong for whoever hands that agent work, not information, so the task's reporter is told at once (a closed session is
// woken), the way a failed result is. Other dones wait for the reporter's next delivery; one that waits on the done blocks on it and is told
// by its unblock. A task this done freed is startable, and the daemon starts it. Nobody is told when the reporter closed the task, is its
// assignee or the founder, or was told this done itself (a notice an idle reporter is not woken for; an unblocked say does not carry it).
func (e *Env) tellAssigneeIdle(q db.Q, tid int64, by, assignee string, told []db.Notice) {
	t := must(db.GetTask(q, tid))
	if t == nil || !e.registered(assignee) { // the founder is not a registered agent
		return
	}
	reporter := t.AnswersTo()
	if reporter == by || reporter == assignee || actor.IsPerson(reporter) {
		return
	}
	for _, n := range told {
		if n.To == reporter && n.Unblocked == 0 {
			return
		}
	}
	for _, open := range must(db.OpenTasksOf(q, assignee)) {
		st := must(db.TaskState(q, open))
		if st == "doing" || st == "queued" && len(must(db.TaskBlockers(q, open.ID))) == 0 {
			return
		}
	}
	who := addr.Ref(by)
	if actor.IsPerson(by) {
		who = "the founder"
	}
	text := strings.TrimRight(fmt.Sprintf("T%d done by %s: %s", tid, who, oneSpace(t.DoneEvidence.String)), ": ") +
		fmt.Sprintf(" - %s has nothing it can start now.", addr.Ref(assignee))
	e.tellNowSay(q, reporter, text, "assignee idle")
}

// childResultNotice: when a child of dep's task ends, the task's owner is told how, whether or not other blockers remain. Once per finish (a
// reopen voids it).
func (e *Env) childResultNotice(q db.Q, dep *db.Task, by string, tid int64) *db.Notice {
	child := must(db.GetTask(q, tid))
	if child == nil || !child.ParentTask.Valid || child.ParentTask.Int64 != dep.ID || dep.Acting == by || actor.IsPerson(dep.Acting) {
		return nil
	}
	var since sql.NullInt64
	check(q.QueryRow("SELECT MAX(id) FROM events WHERE kind = 'reopen_task' AND CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END = ?", tid).Scan(&since))
	var one int
	err := q.QueryRow("SELECT 1 FROM events WHERE kind = 'child_result_told' AND CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END = ? "+
		"AND json_extract(payload, '$.child') = ? AND id > ? LIMIT 1", dep.ID, tid, since.Int64).Scan(&one)
	if err == nil {
		return nil
	}
	if err != sql.ErrNoRows {
		check(err)
	}
	var text string
	switch {
	case child.DoneEvidence.Valid && child.DoneEvidence.String != "":
		text = fmt.Sprintf("T%d done by %s: %s", tid, addr.Ref(child.Acting), oneSpace(child.DoneEvidence.String))
	case child.DiscardedBy.Valid && child.DiscardedBy.String != "":
		text = fmt.Sprintf("T%d discarded by %s: %s", tid, addr.Ref(child.DiscardedBy.String), oneSpace(child.DiscardReason.String))
	default:
		return nil
	}
	text = strings.TrimRight(text, ": ")
	if delivery.ClassOf(delivery.Result, false, delivery.Failed(child.DoneEvidence.String)) != delivery.ClassNow {
		return nil // a child's result that did not fail is on the parent's board, not in its owner's inbox
	}
	rid := must(db.AddRequest(q, db.NewRequest{Requester: db.NoticeRequester, Target: dep.Acting, Body: text, Kind: "say"}))
	check(db.LinkRequest(q, dep.ID, rid))
	must(db.AddEvent(q, by, "child_result_told", db.KV{K: "task_id", V: dep.ID}, db.KV{K: "child", V: tid}, db.KV{K: "request_id", V: rid}))
	return &db.Notice{RID: rid, To: dep.Acting, Text: text}
}

// ClearBlocksOn runs after tid is discarded: drop every block row naming it, and for each task that leaves with no open blocker, write a notice
// for its owner (skipped for the closer's own task) and collect that owner to advance. Dropping the row here is what makes "once" true. Returns
// the notices to deliver, and the owners to advance, once the caller's transaction commits.
func (e *Env) clearBlocksOn(q db.Q, tid int64, closer, how string) ([]db.Notice, []string) {
	var notices []db.Notice
	var freed []string
	seen := map[string]bool{}
	for _, depID := range must(db.TasksBlockedBy(q, tid)) {
		must(db.RemoveBlock(q, depID, tid))
		dep := must(db.GetTask(q, depID))
		if dep == nil || dep.Ended() || isDraft(q, dep) {
			continue
		}
		if n := e.childResultNotice(q, dep, closer, tid); n != nil {
			notices = append(notices, *n)
		}
		if len(must(db.TaskBlockers(q, depID))) > 0 {
			continue
		}
		if !seen[dep.Acting] {
			seen[dep.Acting] = true
			freed = append(freed, dep.Acting)
		}
		if dep.Acting == closer {
			// No notice for the closer, but the task still comes due again.
			must(db.AddEvent(q, closer, "unblock_task", db.KV{K: "task_id", V: depID}, db.KV{K: "blocks_on", V: tid}, db.KV{K: "after_request", V: must(db.NewestRequest(q))}))
			continue
		}
		if !actor.IsPerson(dep.Acting) {
			notices = append(notices, e.notifyUnblocked(q, depID, dep.Acting, closer, tid, how))
		}
	}
	return notices, freed
}

// isDraft: dep is not queued yet, so nothing linked to it may be sent (a linked request marks it sent).
func isDraft(q db.Q, dep *db.Task) bool { return must(db.TaskState(q, dep)) == "draft" }

// releasedAtDone: was dep already released for blocker tid's latest finish? A reopen voids it.
func (e *Env) releasedAtDone(q db.Q, tid, dep int64) bool {
	var since sql.NullInt64
	check(q.QueryRow("SELECT MAX(id) FROM events WHERE kind = 'reopen_task' AND CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END = ?", tid).Scan(&since))
	var one int
	err := q.QueryRow("SELECT 1 FROM events WHERE kind = 'released_at_done' AND CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END = ? "+
		"AND json_extract(payload, '$.blocks_on') = ? AND id > ? LIMIT 1", dep, tid, since.Int64).Scan(&one)
	if err != nil && err != sql.ErrNoRows {
		check(err)
	}
	return err == nil
}

// freeBlockedBy runs after tid is done: the tasks it blocked and that now have no open blocker are released - a notice for their owner (not
// by's own) and the owner to advance. Once per finish and dependent. The block rows stay, so a reopened tid blocks them again.
func (e *Env) freeBlockedBy(q db.Q, tid int64, by string) ([]db.Notice, []string) {
	var notices []db.Notice
	var freed []string
	seen := map[string]bool{}
	for _, depID := range must(db.TasksBlockedBy(q, tid)) {
		dep := must(db.GetTask(q, depID))
		if dep == nil || dep.Ended() || e.releasedAtDone(q, tid, depID) {
			continue
		}
		draft := isDraft(q, dep) // released for this finish with nothing sent: a queue delivers it
		if !draft {
			if n := e.childResultNotice(q, dep, by, tid); n != nil {
				notices = append(notices, *n)
			}
		}
		free := !draft && len(must(db.TaskBlockers(q, depID))) == 0
		told := free && dep.Acting != by && !actor.IsPerson(dep.Acting) // the one who finished it does not need telling, and the board tells the founder nothing
		must(db.AddEvent(q, by, "released_at_done", db.KV{K: "task_id", V: depID}, db.KV{K: "blocks_on", V: tid}, db.KV{K: "freed", V: free}, db.KV{K: "told", V: told}))
		if free && !seen[dep.Acting] {
			seen[dep.Acting] = true
			freed = append(freed, dep.Acting)
		}
		if told {
			notices = append(notices, e.notifyUnblocked(q, depID, dep.Acting, by, tid, "done"))
		}
	}
	return notices, freed
}

// deliverUnblocked is the half of a release that happens after the write: tell the owners, and give each freed owner its next task now. An
// "unblocked" notice is typed (it tells a waiting owner to go on), unless that task goes out to its owner in this step; a result notice is
// not - it rides on the owner's next delivery.
func (e *Env) deliverUnblocked(q db.Q, notices []db.Notice, freed []string) {
	told := map[int64]bool{} // before this step: what goes out again in it reaches no one anew
	for _, n := range notices {
		if n.Unblocked != 0 {
			told[n.Unblocked] = reachedOwner(q, n.Unblocked, n.To)
		}
	}
	moved := map[string]bool{}
	for _, owner := range freed {
		changed, _, err := e.AdvanceCurrentTask(q, owner)
		if err != nil {
			panic(dbFailure{err})
		}
		moved[owner] = changed
	}
	for _, n := range notices {
		if n.Unblocked != 0 && moved[n.To] && !told[n.Unblocked] {
			if cur, ok := ok2(db.CurrentTask(q, n.To)); ok && cur == n.Unblocked {
				must(db.RetireIfUndelivered(q, n.RID, "withdrawn", "the task itself went out to its owner in the same step"))
				continue
			}
		}
		queued := must(db.GetRequest(q, n.RID)).State == "queued" // a notice is born landed
		if queued {
			must(db.MarkSendNow(q, n.RID))
		}
		if queued {
			e.Push(q, n.To, n.RID)
		}
	}
	for _, owner := range freed {
		if moved[owner] {
			e.Push(q, owner, 0)
		}
	}
}

// reachedOwner is whether a request of the task that still asks was delivered to owner: a task it was told before it was blocked does
// not go out again when it is current again, so the unblock notice is what tells it.
func reachedOwner(q db.Q, tid int64, owner string) bool {
	for _, r := range must(db.TaskRequests(q, tid)) {
		if r.Target == owner && db.Asks(r) && r.Kind.String != "say" && r.DeliveredAt.Valid && r.DeliveredAt.Int64 != 0 {
			return true
		}
	}
	return false
}

// ReleaseEndedBlockers releases the tasks a done or discarded task was still blocking, the way a done or a discard releases them. A decision task
// settles with its card at the db layer, which cannot run the release: its dependents were left with a block row, no notice and no next turn. Read
// from the rows left behind. One blocker that fails is logged and left for the next tick. Returns the tasks released.
func (e *Env) ReleaseEndedBlockers() (freed []int64, err error) {
	defer Catch(&err)
	for _, step := range []struct{ query, how string }{
		{"SELECT DISTINCT b.blocks_on FROM task_blocks b JOIN tasks t ON t.id = b.blocks_on WHERE t.discarded_by IS NOT NULL", "discarded"},
		{"SELECT DISTINCT b.blocks_on FROM task_blocks b JOIN tasks t ON t.id = b.blocks_on JOIN tasks d ON d.id = b.task_id " +
			"WHERE t.done_evidence IS NOT NULL AND t.discarded_by IS NULL AND d.done_evidence IS NULL AND d.discarded_by IS NULL", "done"},
	} {
		for _, tid := range must(db.IDs(e.DB, step.query)) {
			waiting, ferr := e.releaseOne(tid, step.how)
			if ferr != nil {
				e.log("  T%d: releasing the tasks it blocked failed: %v", tid, ferr)
				continue
			}
			freed = append(freed, waiting...)
		}
	}
	return freed, nil
}

func (e *Env) releaseOne(tid int64, how string) (waiting []int64, err error) {
	defer Catch(&err)
	row := must(db.GetTask(e.DB, tid))
	tx, err := e.DB.Begin()
	if err != nil {
		return nil, err
	}
	var notices []db.Notice
	var owners []string
	func() {
		defer func() {
			if r := recover(); r != nil {
				tx.Rollback()
				panic(r)
			}
		}()
		waiting = must(db.TasksBlockedBy(tx, tid))
		if how == "discarded" {
			notices, owners = e.clearBlocksOn(tx, tid, row.DiscardedBy.String, how)
		} else {
			notices, owners = e.freeBlockedBy(tx, tid, row.Acting)
		}
		check(tx.Commit())
	}()
	e.deliverUnblocked(e.DB, notices, owners)
	return waiting, nil
}

// ---------------------------------------------------------------- comments

// typeSay writes a say from the task board to owner, typed at once.
func (e *Env) typeSay(q db.Q, owner, body, why string) int64 {
	if actor.IsPerson(owner) {
		return 0
	}
	owner = must(paths.Reaches(q, owner))
	rid := e.queueSay(q, owner, body)
	e.Push(q, owner, rid)
	return rid
}

// SayNow is a say to owner, delivered at once: it wakes a closed session.
func (e *Env) SayNow(q db.Q, owner, body, why string) { e.typeSay(q, owner, body, why) }

// SayNowWithNotices is SayNow with the notices waiting for owner appended as their digest, so nothing batched waits past a say that wakes it.
// It answers the say's request, 0 for none.
func (e *Env) SayNowWithNotices(q db.Q, owner, body, why string) int64 {
	if rows := must(db.PendingNotices(q, owner)); len(rows) > 0 {
		body += "\n\n" + DigestText(q, rows)
		check(db.MarkNoticesDigested(q, requestIDs(rows)))
	}
	return e.typeSay(q, owner, body, why)
}

// queueSay writes the say, and does not tell the owner: that is Push's, which a caller in a transaction runs after the commit.
func (e *Env) queueSay(q db.Q, owner, body string) int64 {
	rid := must(db.AddRequest(q, db.NewRequest{Requester: db.NoticeRequester, Target: owner, Body: body, Kind: "say"}))
	must(db.MarkSendNow(q, rid))
	return rid
}

// TellComment types a comment's change, like a say, to each reader commentRecipients picks.
func (e *Env) TellComment(q db.Q, tid int64, by, what, text, to string, now bool) error {
	return e.TellCommentOf(q, tid, 0, by, what, text, to, now)
}

// TellCommentOf is TellComment for comment mid, whose tell to each reader is kept (db.LinkCommentTell) so the comment can show who has read it; mid 0 keeps none.
func (e *Env) TellCommentOf(q db.Q, tid, mid int64, by, what, text, to string, now bool) error {
	return e.TellCommentSkipping(q, tid, mid, by, what, text, to, now, nil)
}

// TellCommentSkipping is TellCommentOf that leaves the agents in skip out.
func (e *Env) TellCommentSkipping(q db.Q, tid, mid int64, by, what, text, to string, now bool, skip []string) (err error) {
	defer Catch(&err)
	row := must(db.GetTask(q, tid))
	if row == nil {
		return nil
	}
	ready := what == "added" && must(readyBelow(q, row, by)) // the founder's question on a task Ready for them: told to the agent below their turn
	along := e.alongside(q, row, by)
	for _, r := range e.commentRecipients(q, row, by, text, to, now, ready) {
		if slices.Contains(skip, r.Agent) {
			continue
		}
		who := addr.For(q, r.Agent, by)
		line := commentLine(tid, mid, what, who, text)
		if r.Agent == along {
			line += fmt.Sprintf("\nYour temp holds T%d and answers this; it is for you to know.", tid)
		}
		if ready && r.Agent == row.Acting {
			line += fmt.Sprintf("\nT%d stays Ready for %s: answer in a comment, or hand it off again with the change they asked for to replace the Ready; only their Approve or Send back moves it on", tid, who)
		}
		rid := e.typeSay(q, r.Agent, line, "task comment")
		e.linkCommentTell(q, mid, r.Agent, rid)
	}
	return nil
}

// readyBelow is whether row is Ready for the founder (by) now; then the agent below their turn is made its holder, which answers their comment.
func readyBelow(q db.Q, row *db.Task, by string) (bool, error) {
	if !actor.IsPerson(by) {
		return false, nil
	}
	r, err := db.TaskReview(q, row.ID)
	if err != nil || r == nil || !r.Ready {
		return false, err
	}
	return true, toldBelow(q, row, by)
}

// toldBelow makes the agent below the founder's top turn row's holder, for telling the founder's (by) comment.
func toldBelow(q db.Q, row *db.Task, by string) error {
	if !actor.IsPerson(by) || !actor.IsPerson(row.Acting) {
		return nil
	}
	turns, err := db.Turns(q, row.ID)
	if len(turns) > 0 {
		row.Acting = taskwrites.Below(turns, row.Owner)
	}
	return err
}

// commentRecipients is the one rule for whom a comment on row is told. A comment that names agents with @, or that was said to one (to), is
// told to those only: each is asked. One that names no one is told to the task's holder (its assignee); who the task answers to (owner) is
// told only when it is sent now, or when the founder wrote it on a task no agent holds (the founder does, or the holder has retired):
// otherwise answering is the holder's. The founder's comment that names no one on a task they hold is told to the last agent that commented
// there (last_writer): the one who spoke to them. back is the founder's comment that answers their turn (passes it back, or asks on a
// task Ready for them): the agent below it is told whomever it names.
func (e *Env) commentRecipients(q db.Q, row *db.Task, by, text, to string, now, back bool) []taskwrites.Recipient {
	seat := e.seatFor(q, row, by)
	named := mapOnce(e.mentioned(by, text), seat)
	if to != "" {
		named = mapOnce(append(named, to), seat)
	}
	named = slices.DeleteFunc(named, func(a string) bool { return must(paths.Reaches(e.DB, a)) == by }) // naming only oneself names no one
	unheld := actor.IsPerson(by) && !e.registered(row.Acting)
	raw := e.commentReaders(row, by, named, back)
	if len(named) == 0 && actor.IsPerson(by) && row.Acting == row.Owner && !actor.IsPerson(row.Owner) && !row.QueuedBy.Valid && !row.SentAt.Valid && isDraft(q, row) {
		return draftReaders(raw, must(paths.Reaches(e.DB, row.AnswersTo())))
	}
	readers := mapOnce(raw, seat)
	last := ""
	if len(named) == 0 && actor.IsPerson(by) && row.Acting == by {
		if last = seat(e.lastWriter(q, row.ID, by)); last != "" && !slices.Contains(readers, last) {
			readers = append(readers, last)
		}
	}
	along := e.alongside(q, row, by)
	if along != "" && slices.Contains(readers, row.Acting) && !slices.Contains(readers, along) { // the seat answers it; its agent knows it
		readers = append(readers, along)
	}
	var out []taskwrites.Recipient
	for _, a := range readers {
		asked := slices.Contains(named, a)
		if delivery.ClassOf(delivery.Comment, now || asked || a == row.Acting || a == last || a == along || unheld, false) != delivery.ClassNow {
			continue
		}
		why := "owner"
		switch {
		case asked:
			why = "asked"
		case a == last:
			why = "last_writer"
		case a == row.Acting:
			why = "assignee"
		}
		out = append(out, taskwrites.Recipient{Agent: a, Why: why})
	}
	return out
}

// draftReaders is whom a person's comment that names no one on an agent's draft with no turn is told: its opener, now, who can answer or change
// it, and no one when a person opened it; the assignee hears of the draft only when it is queued.
func draftReaders(readers []string, opener string) []taskwrites.Recipient {
	var out []taskwrites.Recipient
	for _, a := range readers {
		if a == opener {
			out = append(out, taskwrites.Recipient{Agent: a, Why: "owner"})
		}
	}
	return out
}

// seatFor is, for a person's (by) comment on row while a seat at work holds it, the seat in place of the agent it stands in for: the seat is
// who answers, and the agent hears it only through the seat. Anyone else is themselves.
func (e *Env) seatFor(q db.Q, row *db.Task, by string) func(string) string {
	origin := e.alongside(q, row, by)
	return func(a string) string {
		if origin != "" && a == origin {
			return row.Acting
		}
		return a
	}
}

// alongside is, for a person's (by) comment on row while a seat at work holds it, the agent the seat stands in for: told it too, to know
// it, while the seat answers it. "" for anyone else.
func (e *Env) alongside(q db.Q, row *db.Task, by string) string {
	if !actor.IsPerson(by) {
		return ""
	}
	return must(paths.StandsInFor(q, row.Acting))
}

// mapOnce is keys through f, each once, in order.
func mapOnce(keys []string, f func(string) string) []string {
	var out []string
	for _, k := range keys {
		if k = f(k); !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// linkCommentTell keeps that request rid told reader of comment mid; a failure is logged, since the tell itself went out.
func (e *Env) linkCommentTell(q db.Q, mid int64, reader string, rid int64) {
	if mid == 0 {
		return
	}
	if err := db.LinkCommentTell(q, mid, reader, rid); err != nil {
		e.log("  comment %d: its tell to %s was not kept: %v", mid, reader, err)
	}
}

// commentReaders is whom a comment on row concerns, each once: the agents it names (named), with the task's assignee when it gives a turn back
// (back); naming no one, who the task answers to (its reporter) and its assignee whatever the task's state. Never the writer, or the
// founder, who reads the board.
func (e *Env) commentReaders(row *db.Task, by string, named []string, back bool) []string {
	list := []string{row.AnswersTo(), row.Acting}
	if len(named) > 0 {
		list = nil
		if back {
			list = []string{row.Acting}
		}
	}
	list = append(list, named...)
	skip := map[string]bool{"": true, by: true, actor.OwnerKey: true}
	var out []string
	for _, a := range list {
		a = must(paths.Reaches(e.DB, a)) // an idle seat's word goes to the agent it is of
		if !skip[a] {
			skip[a] = true
			out = append(out, a)
		}
	}
	return out
}

// lastWriter is the registered agent other than by that last commented on task tid, "" for none.
func (e *Env) lastWriter(q db.Q, tid int64, by string) string {
	rows := must(q.Query("SELECT author FROM task_comments WHERE task_id = ? AND author != ? ORDER BY id DESC", tid, by))
	defer rows.Close()
	agents := e.agents()
	for rows.Next() {
		var a string
		check(rows.Scan(&a))
		if slices.Contains(agents, a) {
			return a
		}
	}
	check(rows.Err())
	return ""
}

// mentioned is the key of every registered agent text names with <@key>. A comment writer that tells before it stores (a handoff note, a
// turn's) hands the text as typed, so by's @words are resolved here too.
func (e *Env) mentioned(by, text string) []string {
	if w, err := addr.Of(e.DB, by, ""); err == nil {
		if t, err := addr.Mentions(e.DB, w, text); err == nil {
			text = t
		}
	}
	var out []string
	for _, k := range addr.Refs(text) {
		if e.registered(k) {
			out = append(out, k)
		}
	}
	return out
}

// commentLine is the line comment mid's reader is told: `T<n> comment <id> by <who>: <text>`, "edited by" or "deleted by" for those, the text
// on one line and cut at 400 runes, then its file lines whole. Mid 0 leaves the id out.
func commentLine(tid, mid int64, what, by, text string) string {
	line := fmt.Sprintf("T%d comment", tid)
	if mid != 0 {
		line += fmt.Sprintf(" %d", mid)
	}
	if what != "added" {
		line += " " + what
	}
	line += " by " + by
	if text == "" {
		return line
	}
	text, files := attachments.SplitFileLines(text)
	t := textsafe.Oneline(text)
	if r := []rune(t); len(r) > 400 {
		t = attachments.KeepRefs(string(r[:400]), t)
	}
	return strings.Join(append([]string{line + ": " + t}, files...), "\n")
}

// CommentLeadS is how long a comment held for its reader's digest may go unread before its writer is told.
const CommentLeadS = 3600

// SweepHeldComments tells the comment's writer once, in its digest, of each comment held for the reader's digest that has gone CommentLeadS unread: the
// writer is the one waiting on it. The comment stays held for the reader.
func (e *Env) SweepHeldComments(now int64) (err error) {
	defer Catch(&err)
	q := db.Q(e.DB)
	rows := must(db.UnreadCommentsBefore(q, now-CommentLeadS))
	if len(rows) == 0 {
		return nil
	}
	for _, r := range rows {
		key := fmt.Sprintf("comment_lead:%d", r.ID)
		if must(db.Cursor(q, key)) != 0 {
			continue
		}
		check(db.SetCursor(q, key, 1))
		if writer := must(db.CommentWriter(q, r.ID)); writer != r.Target && !actor.IsPerson(writer) && e.registered(writer) {
			must(e.Notice(q, writer, fmt.Sprintf("%s has not read this comment in an hour, held for its next digest (%s): %s", addr.Ref(r.Target), db.MsgName(q, r.ID), r.Body), "comment unread 1h"))
		}
	}
	return nil
}
