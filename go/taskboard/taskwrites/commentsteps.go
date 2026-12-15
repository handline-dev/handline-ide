package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// commentReq is task.comment.add's params, read and checked before the write.
type commentReq struct {
	tid       int64
	body      string
	now       bool
	reply     int64
	hasReply  bool
	revises   int64
	filePaths []string
	to        string // who the comment hands the task to, "" for none
	evidence  string // what a pass of the review it hands closes the task with
	later     string // the person a later step is for
	owner     string // the new assignee the comment goes with
	page      bool   // the comment carries its writer's browser page to the person it asks
}

func commentParams(p map[string]any, home, me string) (*commentReq, error) {
	r := &commentReq{}
	var err error
	if r.tid, err = taskID(p); err != nil {
		return nil, err
	}
	if r.body, err = text(p, "text"); err != nil {
		return nil, err
	}
	if r.now, err = optionalBool(p, "now"); err != nil {
		return nil, err
	}
	if r.reply, r.hasReply, err = optionalTask(p, "reply"); err != nil {
		return nil, err
	}
	if r.revises, err = revisesParam(p); err != nil {
		return nil, err
	}
	if r.filePaths, err = attachments.FilePaths(p); err != nil {
		return nil, err
	}
	if r.to, r.evidence, err = turnParams(p, home); err != nil {
		return nil, err
	}
	if r.later, err = optText(p, "later"); err != nil {
		return nil, err
	}
	switch {
	case r.later != "" && !actor.IsPerson(r.later):
		return nil, badParam("later names the person the step is for: human", "later")
	case r.later != "" && (r.to != "" || r.evidence != ""):
		return nil, badParam("later asks nothing now, so it goes with no turn and no done", "later")
	case r.later != "" && actor.IsPerson(me):
		return nil, badParam("later is an agent's step for a person", "later")
	}
	if r.owner, err = ownerParam(p, home, r.to != "" || r.evidence != "" || r.later != ""); err != nil {
		return nil, err
	}
	if r.page, err = optionalBool(p, "page"); err != nil {
		return nil, err
	}
	if r.page && (!actor.IsPerson(r.to) || actor.KindOf(me) != actor.Agent) {
		return nil, badParam("page goes with an agent's turn to a person: it puts the agent's browser page before them", "page")
	}
	return r, nil
}

// onPass is what a pass of the turn the comment hands does: close the task when it carries a done.
func (r *commentReq) onPass() string {
	if r.evidence != "" {
		return db.TurnOnPassDone
	}
	return ""
}

// commentRun is one task.comment.add's write and what it leaves for the telling after the commit.
type commentRun struct {
	*commentReq
	c      *rpc.Conn
	home   string
	tell   Teller
	me     string
	store  *attachments.Store
	pages  Pages
	files  []attachments.Info
	added  int64
	popped *Popped // the founder's comment that ended the founder's turn
	pushed Handover
	asked  *Asked    // the turn the comment hands over, when it carries one
	noted  *seatNote // a seat's comment, gone to its agent instead
	given  assigned  // the new assignee the comment goes with
	sent   *sentBack // the founder's Send back the comment with a new assignee is
}

func (e *commentRun) write(tx *sql.Tx) (map[string]any, error) {
	if err := e.check(tx); err != nil {
		return nil, err
	}
	if origin, err := seatAgent(tx, e.me, e.tid); err != nil {
		return nil, err
	} else if origin != "" { // a seat at work speaks on its task only through its agent
		return e.toAgent(tx, origin)
	}
	if !actor.IsPerson(e.me) {
		if why, err := e.askerRefusal(tx); err != nil || why != "" {
			if err != nil {
				return nil, err
			}
			return nil, refusal(why)
		}
	}
	if err := e.add(tx); err != nil {
		return nil, err
	}
	if actor.IsPerson(e.me) {
		if out, err := e.personTurn(tx); err != nil || out != nil {
			return out, err
		}
	}
	if err := e.store.AttachComment(tx, e.added, e.files); err != nil {
		return nil, err
	}
	said := fmt.Sprintf("comment %d added to T%d", e.added, e.tid)
	if e.owner != "" {
		if err := e.given.assign(tx, e.tell, e.home, e.tid, e.me, e.owner, e.body, e.added); err != nil {
			return nil, err
		}
		said += e.given.said
	}
	if e.later != "" {
		said += fmt.Sprintf(", a later step for %s: keep working; your done or handoff brings every open one to them at once", addr.Ref(e.later))
	}
	if e.to != "" {
		turn, err := e.handTurn(tx)
		if err != nil {
			return nil, err
		}
		said += turn
	}
	return accepted(said, map[string]any{"comment": e.added}), nil
}

// check refuses a comment on a missing task, to a removed person, naming a missing task, or replying to a comment the task lacks; it
// resolves the comment's mentions and claims its images.
func (e *commentRun) check(tx *sql.Tx) error {
	if ok, err := hasTask(tx, e.tid); err != nil || !ok {
		if err != nil {
			return err
		}
		return refusal(fmt.Sprintf("no task T%d", e.tid))
	}
	var err error
	if e.body, err = e.c.MentionsOn(e.tid, e.body); err != nil {
		return err
	}
	if err = turnPerson(tx, e.to); err != nil {
		return err
	}
	if err := claimImages(tx, e.home, e.me, e.body, "", "text"); err != nil {
		return err
	}
	if e.c.Caller.Role == "agent" {
		if why, err := db.MissingTaskRef(tx, e.body); err != nil || why != "" {
			if err != nil {
				return err
			}
			return refusal(why)
		}
	}
	if e.hasReply {
		if _, _, err := commentOf(tx, e.tid, e.reply); err != nil {
			return err
		}
	}
	return nil
}

// askerRefusal is why the agent that put the person's turn on top of the task, and may still take it back, may not add this comment, or
// "": only it knows whether an answer it got elsewhere settles its question, so it asks again (a person's turn), takes it back, writes to
// agents only, or adds a later step.
func (e *commentRun) askerRefusal(tx *sql.Tx) (string, error) {
	if actor.IsPerson(e.to) || e.later != "" || namesOnlyOtherAgents(e.body, e.me) {
		return "", nil
	}
	turns, err := db.Turns(tx, e.tid)
	if err != nil || len(turns) == 0 {
		return "", err
	}
	top := turns[len(turns)-1]
	if !actor.IsPerson(top.Agent) || top.By != e.me {
		return "", nil
	}
	t, err := getTask(tx, e.tid)
	if err != nil {
		return "", err
	}
	if cannot, err := takeBackRefusal(tx, t, e.tid, e.me, db.TurnPass, "settled", turns); err != nil || cannot != "" {
		return "", err
	}
	question := "your question"
	if top.Comment != 0 {
		question = fmt.Sprintf("your comment %d", top.Comment)
	}
	return fmt.Sprintf("T%d still waits on %s's answer to %s. Still open: ask again with --turn human. Settled (here or on another task): "+
		`hl task pass T%d "<where it was answered>" takes it back; start the note with @human to tell them.`,
		e.tid, addr.Ref(top.Agent), question, e.tid), nil
}

// namesOnlyOtherAgents is whether a comment mentions an agent other than its writer me and no one but agents: a memo to others.
func namesOnlyOtherAgents(body, me string) bool {
	others := false
	for _, k := range addr.Refs(body) {
		if actor.KindOf(k) != actor.Agent {
			return false
		}
		others = others || k != me
	}
	return others
}

// toAgent sends a seat's comment to the agent it stands in for (origin) instead of the task.
func (e *commentRun) toAgent(tx *sql.Tx, origin string) (map[string]any, error) {
	if e.owner != "" {
		return nil, refusal("a temp gives its task to no one with a comment: its words go to the agent it stands in for")
	}
	if e.revises != 0 {
		return nil, refusal("a temp revises no comment: its words go to the agent it stands in for")
	}
	if e.page {
		return nil, refusal("a temp puts no page before a person: its words go to the agent it stands in for")
	}
	n, said, err := noteToAgent(tx, e.tell, e.store, e.files, e.tid, e.me, origin, e.told(), e.to, e.later, e.onPass(), e.evidence)
	if err != nil {
		return nil, err
	}
	e.noted = n
	return accepted(said, nil), nil
}

// add writes the comment with the later step, the reply and the revision it carries.
func (e *commentRun) add(tx *sql.Tx) error {
	if e.revises != 0 {
		if err := checkRevises(tx, e.tid, e.me, e.revises); err != nil {
			return err
		}
	}
	mid, err := db.AddComment(tx, e.tid, e.me, e.body)
	if err != nil {
		return err
	}
	e.added = mid
	if e.page {
		if e.pages == nil || !e.pages.Open(e.me) {
			return refusal("you have no browser page open to put before them: open it with hl browser, then ask")
		}
		if err := db.SetCommentPage(tx, mid, e.me); err != nil {
			return err
		}
	}
	if e.later != "" {
		if err := turnPerson(tx, e.later); err != nil {
			return err
		}
		if err := db.SetCommentLater(tx, mid, e.later); err != nil {
			return err
		}
	}
	if e.hasReply {
		if err := db.SetCommentReplyTo(tx, mid, e.reply); err != nil {
			return err
		}
	}
	if e.revises != 0 {
		return db.SetCommentRevises(tx, mid, e.revises)
	}
	return nil
}

// personTurn is what a person's comment answers: the asks and later steps before it, and the person's turn on top. While the founder's
// turn is on top, their comment passes it, the comment its note; on a task Ready for them it is a question to its assignee, and the turn
// stays for their verdict. One that names only other agents asks them, and the turn stays. Giving a task that waits on their verdict to
// someone else sends it back, and that is the whole reply (out).
func (e *commentRun) personTurn(tx *sql.Tx) (out map[string]any, err error) {
	switch {
	case e.to == e.me:
		return nil, refusal("you do not hand a turn to yourself: name an agent")
	case actor.IsPerson(e.to):
		return nil, refusal("a person's comment hands no turn to a person: name an agent")
	}
	if err := answerCommentAsks(tx, e.tid, e.me); err != nil {
		return nil, err
	}
	if err := db.AnswerLater(tx, e.tid, e.me, e.added); err != nil {
		return nil, err
	}
	if e.owner != "" && e.to == "" && e.c.Caller.Allows("member") {
		if out, err := e.sendBack(tx); err != nil || out != nil {
			return out, err
		}
	}
	acting, err := db.Acting(tx, e.tid)
	if err != nil {
		return nil, err
	}
	turns, err := db.Turns(tx, e.tid)
	if err != nil {
		return nil, err
	}
	// a person answers their own turn; the owner answers any person's
	if !actor.IsPerson(acting) || len(turns) == 0 || (acting != e.me && e.c.Caller.Role != "owner") {
		return nil, nil
	}
	ready, err := readyNow(tx, e.tid)
	switch {
	case err != nil:
		return nil, err
	case ready && e.to != "":
		return nil, refusal(readyRefusal(e.tid))
	case e.to != "":
		return nil, refusal(fmt.Sprintf("T%d waits on you: answer with a comment and no turn, and it goes back to the agent that asked", e.tid))
	case !ready && (e.owner != "" || !asksOthers(tx, e.home, e.tid, e.me, e.body, turns)):
		e.given.passed, e.popped, err = endTurn(tx, e.home, e.tell, e.tid, e.me, e.body, e.added, e.owner, turns)
		return nil, err
	}
	return nil, nil
}

// sendBack sends a task Ready for the founder back to the new assignee with the comment as the note; nil when it is not Ready for them.
func (e *commentRun) sendBack(tx *sql.Tx) (map[string]any, error) {
	r, err := readyReview(tx, e.tid, e.me)
	if err != nil || r == nil {
		return nil, err
	}
	var said string
	if e.sent, said, err = sendBack(tx, e.home, e.tell, e.tid, e.me, e.body, e.added, e.owner, r, notSkipped); err != nil {
		return nil, err
	}
	if err := e.store.AttachComment(tx, e.added, e.files); err != nil {
		return nil, err
	}
	return accepted(said, map[string]any{"comment": e.added}), nil
}

// handTurn hands the task to the comment's turn and answers what the reply adds.
func (e *commentRun) handTurn(tx *sql.Tx) (string, error) {
	asked0 := e.to
	var ask, drop string
	var err error
	if e.to, ask, drop, err = seatTurn(tx, e.tid, e.me, e.to, e.body); err != nil {
		return "", err
	}
	relayed := e.to != asked0 // a temp's question to a person goes first to the agent it stands in for
	if e.pushed, e.asked, err = pushTurn(tx, e.tell, e.tid, e.me, e.to, ask, e.added, e.onPass(), e.evidence); err != nil {
		return "", err
	}
	if !e.asked.OK { // the comment and the denied ask roll back together: a refused comment is not left on the task
		return "", refusal(e.asked.Msg)
	}
	if drop != "" && !e.asked.Reask {
		if err := dropRelay(tx, e.tid, drop, e.to); err != nil {
			return "", err
		}
	}
	switch {
	case e.asked.Reask:
		return ": " + e.asked.Msg, nil
	case relayed:
		return fmt.Sprintf("; your question goes first to %s, the agent you stand in for: it answers or puts it to the founder, and the answer comes back to you", addr.Ref(e.to)), nil
	}
	return fmt.Sprintf(", and T%d is %s's turn now: %s", e.tid, addr.Ref(e.to), e.asked.Msg), nil
}

// told is the comment as it is told: its text and a line for each file.
func (e *commentRun) told() string {
	if lines := e.store.FileLines(e.files); lines != "" {
		return e.body + "\n" + lines
	}
	return e.body
}

// after is what the committed comment leaves: the new assignee and the turn told, then the comment to the rest it concerns, each told
// once. Its lines go on the reply; what adds none runs off the call, as it may wake an agent.
func (e *commentRun) after(out map[string]any, err error) {
	if err != nil {
		return
	}
	if e.noted != nil {
		addTail(out, e.noted.after(e.tell))
		return
	}
	if e.tell == nil {
		return
	}
	if e.sent != nil {
		e.tell.Background("a comment's send back", func() { e.sent.after(e.tell) })
		e.tell.CommentChanged(e.tid, e.added, e.me, "added", e.told(), e.now, e.sent.carriers())
		return
	}
	var skip []string // agents another delivery already carries the comment to
	if e.owner != "" {
		var tail string
		skip, tail = e.given.after(e.tell)
		addTail(out, tail)
	}
	if e.asked != nil && !e.asked.Reask {
		e.pushed.After = e.asked.After
		addTail(out, e.tell.HandedOver(e.pushed))
		if !actor.IsPerson(e.to) {
			skip = append(skip, e.to) // the turn's delivery carries the comment
		}
	}
	if e.later != "" { // a later step tells no one: the done or handoff brings it
		return
	}
	if e.popped != nil {
		e.tell.Background("a comment's turn ended", func() { e.popped.tell(e.tell) })
		if e.popped.Done == nil && e.popped.Asked != nil && e.popped.Asked.OK {
			skip = append(skip, e.popped.To) // the task's return to it carries the comment
		}
	}
	e.tell.CommentChanged(e.tid, e.added, e.me, "added", e.told(), e.now, skip)
}

// addTail puts a line under a reply's said.
func addTail(out map[string]any, tail string) {
	if tail != "" {
		out["said"] = out["said"].(string) + "\n" + tail
	}
}
