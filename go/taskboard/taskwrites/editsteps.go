package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// editReq is task.edit's params, read and checked before the write.
type editReq struct {
	tid                                    int64
	owner, reporter, title, body, evidence *string
	timeoutS, priority, estimate           *int64
	blockers                               []int64
	unblockOn                              int64
	hasUnblock                             bool
	parent                                 int64
	moveParent                             bool
	serves                                 int64
	setReq                                 bool
	addTags, removeTags                    []string
	pr                                     int64
	prRepo                                 string
	lines                                  []lineEdit
	covers                                 []int64
	hasCovers                              bool
}

// fields is whether the edit changes the task's own columns (editTask).
func (r *editReq) fields() bool {
	return r.owner != nil || r.reporter != nil || r.title != nil || r.body != nil || r.evidence != nil || r.timeoutS != nil || r.priority != nil || r.estimate != nil
}

func (r *editReq) empty() bool {
	return !r.fields() && len(r.blockers) == 0 && !r.hasUnblock && len(r.addTags) == 0 && len(r.removeTags) == 0 && r.pr == 0 &&
		!r.moveParent && !r.setReq && len(r.lines) == 0 && !r.hasCovers
}

func editParams(q db.Q, p map[string]any, home string) (*editReq, error) {
	if err := unserved(p, "relation", "response", "reply", "waits_on"); err != nil {
		return nil, err
	}
	r := &editReq{}
	var err error
	if r.tid, err = taskID(p); err != nil {
		return nil, err
	}
	for _, read := range []func(map[string]any) error{r.readFields, r.readLinks, r.readMarks} {
		if err := read(p); err != nil {
			return nil, err
		}
	}
	if r.empty() {
		return nil, rpc.BadParam("edit needs an owner, a reporter, a title, a priority, an estimate, a body, an evidence, a time_box, blocked_by, unblock, add_tags, remove_tags, pr, parent, no_parent, request, no_request, lines or covers", "")
	}
	for _, who := range []*string{r.owner, r.reporter} {
		if who == nil {
			continue
		}
		if ok, err := assignable(q, home, *who); err != nil {
			return nil, err
		} else if !ok {
			return nil, agentNotFound(*who)
		}
	}
	return r, nil
}

// textRef is the text param under key, nil when it is absent.
func textRef(p map[string]any, key string) (*string, error) {
	if p[key] == nil {
		return nil, nil
	}
	s, ok := p[key].(string)
	if !ok {
		return nil, rpc.BadParam(key+" is text", key)
	}
	return &s, nil
}

// readFields reads the params editTask writes.
func (r *editReq) readFields(p map[string]any) error {
	var err error
	for _, f := range []struct {
		key string
		dst **string
	}{{"owner", &r.owner}, {"reporter", &r.reporter}, {"title", &r.title}, {"body", &r.body}, {"evidence", &r.evidence}} {
		if *f.dst, err = textRef(p, f.key); err != nil {
			return err
		}
	}
	secs, err := timeBox(p, "time_box")
	if err != nil {
		return err
	}
	if secs != 0 {
		r.timeoutS = &secs
	}
	if p["priority"] != nil {
		n, ok := rpc.AsInt(p["priority"])
		if !ok || n < 1 || n > 3 {
			return rpc.BadParam("priority is 1, 2 or 3", "priority")
		}
		r.priority = &n
	}
	points, hasEstimate, err := estimateParam(p)
	if err != nil {
		return err
	}
	if hasEstimate {
		r.estimate = &points
	}
	return nil
}

// readLinks reads the params that tie the task to others: what it waits on, its parent, the request it serves.
func (r *editReq) readLinks(p map[string]any) error {
	var err error
	if r.blockers, err = blockersParam(p); err != nil {
		return err
	}
	if r.unblockOn, r.hasUnblock, err = optionalTask(p, "unblock"); err != nil {
		return err
	}
	var hasParent, noParent, hasServes, noRequest bool
	if r.parent, hasParent, err = optionalTask(p, "parent"); err != nil {
		return err
	}
	if noParent, err = optionalBool(p, "no_parent"); err != nil {
		return err
	}
	if noParent && hasParent {
		return rpc.BadParam("no_parent and parent together: choose one", "no_parent")
	}
	r.moveParent = hasParent || noParent
	if r.serves, hasServes, err = optionalTask(p, "request"); err != nil {
		return err
	}
	if noRequest, err = optionalBool(p, "no_request"); err != nil {
		return err
	}
	if noRequest && hasServes {
		return rpc.BadParam("no_request and request together: choose one", "no_request")
	}
	r.setReq = hasServes || noRequest
	return nil
}

// readMarks reads the params kept beside the task: tags, pull request, done lines and the parent's lines it covers.
func (r *editReq) readMarks(p map[string]any) error {
	var err error
	if r.addTags, err = TagList(p, "add_tags"); err != nil {
		return err
	}
	if r.removeTags, err = TagList(p, "remove_tags"); err != nil {
		return err
	}
	if r.pr, r.prRepo, err = prParam(p); err != nil {
		return err
	}
	if r.lines, err = linesParam(p); err != nil {
		return err
	}
	r.covers, r.hasCovers, err = coversParam(p)
	return err
}

// editRun is one task.edit's write and what it leaves for the telling after the commit.
type editRun struct {
	*editReq
	home     string
	tell     Teller
	me       string
	done     Edited
	msgs     []string // the reply's lines
	tellMsgs []string // the lines told to whom the task concerns
	notes    []told
	moved    *Handover
	movedA   *Asked
	reparent reparented
}

// write is every part of the edit in one transaction, so a later refusal undoes the earlier parts.
func (e *editRun) write(tx *sql.Tx) (map[string]any, error) {
	if ok, err := hasTask(tx, e.tid); err != nil || !ok {
		if err == nil {
			err = refusal(fmt.Sprintf("no task T%d", e.tid))
		}
		return nil, err
	}
	if err := refusePerson(tx, e.home, e.tid, e.me, "edit"); err != nil {
		return nil, err
	}
	if err := e.begin(tx); err != nil {
		return nil, err
	}
	for _, step := range e.steps() {
		if err := step(tx); err != nil {
			return nil, err
		}
	}
	if err := e.tellEdit(tx); err != nil {
		return nil, err
	}
	return accepted(strings.Join(e.msgs, "; "), nil), nil
}

// begin reads who held the task before the edit; a new assignee is a seat's agent, and takes any open turn.
func (e *editRun) begin(tx *sql.Tx) error {
	e.done = Edited{Task: e.tid, By: e.me}
	if t, err := getTask(tx, e.tid); err != nil {
		return err
	} else if t != nil {
		e.done.WasOwner = t.Owner
	}
	if e.owner == nil {
		return nil
	}
	to, err := taskSeat(tx, *e.owner, e.tid)
	if err != nil {
		return err
	}
	e.owner = &to
	return e.moveTurn(tx)
}

// moveTurn: a new assignee while turns are open replaces the one acting, and an agent's to the founder is the founder's turn: both move as a
// handoff does, and the rest of the edit goes on without it.
func (e *editRun) moveTurn(tx *sql.Tx) error {
	turns, err := db.Turns(tx, e.tid)
	if err != nil {
		return err
	}
	if asked, err := draftAsked(tx, e.tid); err != nil {
		return err
	} else if asked { // a draft is delivered to no one: a new assignee is a plain edit, and its opener's question goes with the old one
		if _, err := clearStack(tx, e.tid, e.me, ""); err != nil {
			return err
		}
		turns = nil
	}
	toFounder := actor.IsPerson(*e.owner) && !actor.IsPerson(e.me)
	if len(turns) == 0 && !toFounder {
		return nil
	}
	var h Handover
	var asked *Asked
	if toFounder {
		h, asked, err = pushTurn(tx, e.home, e.tell, e.tid, e.me, *e.owner, "", 0, "", "")
	} else {
		h, asked, err = handOff(tx, e.home, e.tell, e.tid, e.me, *e.owner, "", paths.ListAgents(e.home), notSystem)
	}
	if err != nil {
		return err
	}
	if !asked.OK {
		return &rpc.CommitThen{Err: refusal(asked.Msg)}
	}
	e.moved, e.movedA, e.owner, e.done.WasOwner = &h, asked, nil, ""
	e.msgs = append(e.msgs, fmt.Sprintf("T%d is %s's turn now", e.tid, addr.Ref(h.To)))
	return nil
}

// toldAs is whether a part's line is told to whom the task concerns, or only put in the reply.
type toldAs bool

const (
	toldToo   toldAs = true
	replyOnly toldAs = false
)

// steps are the parts of the edit in order, after begin: a move first, so covers name the lines of the parent the task has now and a task
// taken to the top can be given its request in the same edit. A tag and a done line are bookkeeping: in the reply and the history, and
// nobody is told.
func (e *editRun) steps() []func(*sql.Tx) error {
	return []func(*sql.Tx) error{
		e.part(e.fields(), toldToo, func(tx *sql.Tx) (string, string, error) {
			return editTask(tx, e.tid, e.me, e.home, e.owner, e.reporter, e.title, e.body, e.evidence, e.priority, e.estimate, e.timeoutS)
		}),
		e.part(len(e.addTags) > 0 || len(e.removeTags) > 0, replyOnly, func(tx *sql.Tx) (string, string, error) {
			return retag(tx, e.tid, e.me, e.addTags, e.removeTags)
		}),
		e.part(len(e.lines) > 0, replyOnly, func(tx *sql.Tx) (string, string, error) { return editLines(tx, e.tid, e.me, e.lines) }),
		e.part(e.pr != 0, toldToo, func(tx *sql.Tx) (string, string, error) { return setPR(tx, e.tid, e.me, e.pr, e.prRepo) }),
		e.addBlockers,
		e.moveUnder,
		e.part(e.hasCovers, replyOnly, func(tx *sql.Tx) (string, string, error) { return setCovers(tx, e.tid, e.me, e.covers) }),
		e.part(e.setReq, replyOnly, func(tx *sql.Tx) (string, string, error) { return setRequest(tx, e.home, e.tid, e.me, e.serves) }),
		e.removeBlocker,
	}
}

// part is a step that runs when on and answers a refusal and a line: the refusal ends the edit; the line goes in the reply, and in what
// is told when told.
func (e *editRun) part(on bool, told toldAs, do func(*sql.Tx) (string, string, error)) func(*sql.Tx) error {
	return func(tx *sql.Tx) error {
		if !on {
			return nil
		}
		why, msg, err := do(tx)
		if err != nil {
			return err
		}
		if why != "" {
			return refusal(why)
		}
		e.msgs = append(e.msgs, msg)
		if told == toldToo {
			e.tellMsgs = append(e.tellMsgs, msg)
		}
		return nil
	}
}

func (e *editRun) addBlockers(tx *sql.Tx) error {
	for _, blocker := range e.blockers {
		why, err := recordBlock(tx, e.tid, blocker, e.me)
		if err != nil {
			return err
		}
		if why != "" {
			return refusal(why)
		}
		freed, err := freeHolders(tx, e.tid)
		if err != nil {
			return err
		}
		e.done.Freed = append(e.done.Freed, freed...)
		if err := e.waitNote(tx, fmt.Sprintf("task T%d now waits on T%d", e.tid, blocker), blocker); err != nil {
			return err
		}
	}
	return nil
}

func (e *editRun) removeBlocker(tx *sql.Tx) error {
	if !e.hasUnblock {
		return nil
	}
	why, err := unblock(tx, e.tid, e.unblockOn, e.me)
	if err != nil {
		return err
	}
	if why != "" {
		return refusal(why)
	}
	if err := e.waitNote(tx, fmt.Sprintf("task T%d no longer waits on T%d", e.tid, e.unblockOn), e.unblockOn); err != nil {
		return err
	}
	left, err := taskBlockers(tx, e.tid)
	if err != nil || len(left) > 0 {
		return err
	}
	t, err := getTask(tx, e.tid)
	if err != nil {
		return err
	}
	e.done.Freed = append(e.done.Freed, t.Acting)
	return nil
}

// waitNote puts a change of what the task waits on in the reply, and tells it unless it is the team's own bookkeeping.
func (e *editRun) waitNote(tx *sql.Tx, msg string, other int64) error {
	e.msgs = append(e.msgs, msg)
	own, err := waitIsOwnBookkeeping(tx, e.home, e.tid, other)
	if err != nil {
		return err
	}
	if !own {
		e.tellMsgs = append(e.tellMsgs, msg)
	}
	return nil
}

func (e *editRun) moveUnder(tx *sql.Tx) error {
	if !e.moveParent {
		return nil
	}
	why, m, err := setParent(tx, e.home, e.tid, e.parent, e.me)
	if err != nil {
		return err
	}
	if why != "" {
		return refusal(why)
	}
	e.reparent = m
	e.done.Freed = append(e.done.Freed, m.freed...)
	e.msgs = append(e.msgs, m.msg)
	return nil
}

// tellEdit tells the told lines to the task's opener, its assignee before the edit and, when it did not change hands, its assignee (a new
// one is asked the brief itself, Teller.Edited); a parent that starts or stops waiting on it gets one line to its owner.
func (e *editRun) tellEdit(tx *sql.Tx) error {
	e.done.Body = e.body != nil
	if e.owner == nil {
		e.done.WasOwner = ""
	}
	t, err := getTask(tx, e.tid)
	if err != nil {
		return err
	}
	to := []string{t.OpenedBy, e.done.WasOwner}
	if e.done.WasOwner == "" || e.done.WasOwner == t.Owner {
		to = append(to, t.Owner)
	}
	if len(e.tellMsgs) > 0 {
		if e.notes, err = tellTask(tx, e.home, e.me, strings.Join(e.tellMsgs, "; "), to...); err != nil {
			return err
		}
	}
	if len(e.reparent.owners) > 0 {
		parents, err := tellTask(tx, e.home, e.me, e.reparent.msg, e.reparent.owners...)
		if err != nil {
			return err
		}
		e.notes = append(e.notes, parents...)
	}
	return nil
}

// after is what the committed edit leaves: the moved turn told, the edit and its notices.
func (e *editRun) after(err error) {
	if e.movedA != nil && !e.movedA.OK && e.movedA.After != nil {
		e.movedA.After()
	}
	if err != nil || e.tell == nil {
		return
	}
	if e.moved != nil {
		e.moved.After = e.movedA.After
		e.tell.HandedOver(*e.moved)
	}
	e.tell.Edited(e.done)
	e.tell.Notified(e.notes)
}
