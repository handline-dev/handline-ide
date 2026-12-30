package taskwrites

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/protocol/rpc"
)

// newReq is task.new's params, read and checked before the write.
type newReq struct {
	owner, title, body, reporter string
	say                          string // the agent's line to the founder about the task, "" for none
	secs, prio, points           int64
	watched                      *db.Watch
	ui, draft, duplicateOK       bool
	parent                       int64
	hasParent, noParent          bool
	placementOnly                bool
	serves                       int64
	hasServes                    bool
	tags                         []string
	blockers                     []int64
	lines                        []string
	covers                       []int64
	thisDevice                   bool   // task.new this_device: its session runs on the machine the caller gives it from
	device                       string // that machine's node id
}

func newParams(c *rpc.Conn, p map[string]any, home string, tell Teller) (*newReq, error) {
	if err := unserved(p, "relation", "response", "reply", "waits_on"); err != nil {
		return nil, err
	}
	r := &newReq{}
	if err := r.readWho(c, p, home); err != nil {
		return nil, err
	}
	if err := r.readShape(p); err != nil {
		return nil, err
	}
	if r.thisDevice {
		var err error
		if r.device, err = callerNode(c, home); err != nil {
			return nil, err
		}
	}
	if err := r.readLinks(c, p); err != nil {
		return nil, err
	}
	if err := r.readSay(c, p, tell); err != nil {
		return nil, err
	}
	return r, nil
}

// readWho reads the task's title, brief and time box, who it is for and who it answers to.
func (r *newReq) readWho(c *rpc.Conn, p map[string]any, home string) error {
	var err error
	if r.owner, err = text(p, "owner"); err != nil {
		return err
	}
	if r.title, err = text(p, "title"); err != nil {
		return err
	}
	if p["body"] != nil {
		b, ok := p["body"].(string)
		if !ok {
			return rpc.BadParam("body is text", "body")
		}
		r.body = strings.TrimSpace(textsafe.Text(b))
	}
	if r.secs, err = timeBox(p, "time_box"); err != nil {
		return err
	}
	if ok, err := assignable(c.Server().DB, home, r.owner); err != nil || !ok && r.owner != db.Gate {
		if err != nil {
			return err
		}
		return agentNotFound(r.owner)
	}
	if r.owner, err = paths.TakesTask(c.Server().DB, r.owner, 0); err != nil { // a task given to a seat goes to its agent
		return err
	}
	if r.watched, err = watchParam(p, r.owner); err != nil {
		return err
	}
	if r.watched != nil && r.secs == 0 {
		r.secs = gateDeadline(r.watched)
	}
	if p["reporter"] != nil {
		if r.reporter, err = text(p, "reporter"); err != nil {
			return err
		}
		if ok, err := assignable(c.Server().DB, home, r.reporter); err != nil || !ok {
			if err != nil {
				return err
			}
			return agentNotFound(r.reporter)
		}
	}
	return nil
}

// readShape reads the task's priority, estimate and marks.
func (r *newReq) readShape(p map[string]any) error {
	r.prio = int64(db.DefaultPriority)
	var err error
	if p["priority"] != nil {
		if r.prio, err = parsePriority(p["priority"]); err != nil {
			return err
		}
	}
	if r.points, _, err = estimateParam(p); err != nil {
		return err
	}
	if r.ui, err = optionalBool(p, "ui"); err != nil {
		return err
	}
	if r.draft, err = optionalBool(p, "draft"); err != nil {
		return err
	}
	if r.draft && (actor.IsPerson(r.owner) || r.owner == db.Gate) {
		return refusal("only an agent's task can be a draft: a draft waits for someone to queue it")
	}
	if r.thisDevice, err = optionalBool(p, "this_device"); err != nil {
		return err
	}
	if v := p["duplicate_ok"]; v != nil {
		b, isBool := v.(bool)
		if !isBool {
			return rpc.BadParam("duplicate_ok is true or false", "duplicate_ok")
		}
		r.duplicateOK = b
	}
	return nil
}

// readLinks reads where the task hangs and what it serves, waits on, carries and is tagged.
func (r *newReq) readLinks(c *rpc.Conn, p map[string]any) error {
	var err error
	if r.parent, r.hasParent, err = optionalTask(p, "parent"); err != nil {
		return err
	}
	if r.noParent, err = optionalBool(p, "no_parent"); err != nil {
		return err
	}
	if r.noParent && r.hasParent {
		return rpc.BadParam("no_parent and parent together: choose one", "no_parent")
	}
	if r.serves, r.hasServes, err = optionalTask(p, "request"); err != nil {
		return err
	}
	if r.hasServes && r.hasParent {
		return rpc.BadParam("request and parent together: a sub-task serves its parent's request; choose one", "request")
	}
	if actor.IsPerson(r.owner) && c.Caller.Role != "owner" {
		return refusal(newForFounder)
	}
	if r.tags, err = TagList(p, "tags"); err != nil {
		return err
	}
	if len(r.tags) > maxTags {
		return rpc.BadParam(fmt.Sprintf("a task carries at most %d tags", maxTags), "tags")
	}
	if r.blockers, err = blockersParam(p); err != nil {
		return err
	}
	if r.lines, err = newLines(p); err != nil {
		return err
	}
	r.covers, _, err = coversParam(p)
	return err
}

// readSay reads an agent's one line to the founder about the task it opens.
func (r *newReq) readSay(c *rpc.Conn, p map[string]any, tell Teller) error {
	say, err := optText(p, "say")
	if err != nil {
		return err
	}
	if r.say = strings.TrimSpace(textsafe.Text(say)); r.say == "" {
		return nil
	}
	if c.Caller.Role != "agent" || tell == nil {
		return rpc.BadParam("say is an agent's word to the owner about the task it opens", "say")
	}
	if strings.Contains(r.say, "\n") {
		return rpc.BadParam("say is one line: the line of the task's card", "say")
	}
	r.say, err = c.Mentions(r.say)
	return err
}

func agentNotFound(name string) error {
	e := rpc.NotFoundError("no agent named " + name)
	e.Data = map[string]any{"what": "agent", "name": name}
	return e
}

// requestHeld is the request task the agent is working on, or zero when it has none.
func requestHeld(tx *sql.Tx, agent string) (int64, error) {
	if actor.IsPerson(agent) {
		return 0, nil
	}
	tid, held, err := db.CurrentTask(tx, agent)
	if err != nil || !held {
		return 0, err
	}
	root, err := (db.Story{Q: tx}).HeldRoot(tid)
	if !root {
		return 0, err
	}
	return tid, err
}

// newRun is one task.new's write and what it leaves for the telling after the commit.
type newRun struct {
	*newReq
	home  string
	tell  Teller
	me    string
	tid   int64
	asked *Asked
	freed []string
	said  func()        // the say's typing, after the commit
	took  sql.NullInt64 // the request a task with no parent took by inference, not by request
	plan  *messagePlan
}

func (n *newRun) write(tx *sql.Tx) (map[string]any, error) {
	n.freed, n.said, n.took, n.plan = nil, nil, sql.NullInt64{}, nil
	if err := claimImages(tx, n.home, n.me, n.body, "", "body"); err != nil {
		return nil, err
	}
	req, err := n.servedRequest(tx)
	if err != nil {
		return nil, err
	}
	if n.hasServes && req.Valid {
		part, err := (db.Story{Q: tx}).Part(req.Int64)
		if err != nil {
			return nil, err
		}
		if part.Valid {
			n.parent, n.hasParent, n.placementOnly = req.Int64, true, true
		}
	}
	if !n.hasParent && !n.noParent && !n.hasServes && n.owner != db.Gate && !actor.IsPerson(n.me) && !actor.IsPerson(n.owner) && !actor.IsPerson(n.reporter) {
		req, err = n.inferMessageRequest(tx, req)
		if err != nil {
			return nil, err
		}
	}
	in := n.newIn(req)
	if n.plan != nil && n.plan.promote {
		in.DuplicateParent = n.plan.task
		in.Prepare = func() (int64, sql.NullInt64, error) {
			story, err := promoteMessage(tx, n.plan, n.me, n.draft)
			if err != nil {
				return 0, sql.NullInt64{}, err
			}
			n.parent, n.hasParent, n.placementOnly = story, true, true
			return story, sql.NullInt64{Int64: story, Valid: true}, nil
		}
	} else if n.plan != nil && n.plan.task == 0 {
		in.Created = func(tid int64) error {
			return db.ClaimMessage(tx, tid, n.plan.message.ID)
		}
	}
	if n.tid, n.asked, err = OpenTask(tx, n.tell, n.me, in); err != nil {
		return nil, err
	}
	if !n.asked.OK {
		return nil, &rpc.CommitThen{Err: refusal(n.asked.Msg)}
	}
	if n.plan != nil {
		if n.took, err = db.TaskRequest(tx, n.tid); err != nil {
			return nil, err
		}
	}
	if err := n.sayOnTask(tx); err != nil {
		return nil, err
	}
	if n.freed, err = freeHolders(tx, n.parent, n.tid); err != nil { // the new task blocks its parent, and its own blocker may block it
		return nil, err
	}
	if n.parent != 0 {
		freed, err := freeStoryHolders(tx, n.parent)
		if err != nil {
			return nil, err
		}
		n.freed = append(n.freed, freed...)
	}
	return accepted(fmt.Sprintf("task T%d opened for %s", n.tid, addr.Ref(n.owner)), map[string]any{"task": n.tid}), nil
}

// servedRequest is the founder request of the task named by request, which the new task serves; null when none is named.
func (n *newRun) servedRequest(tx *sql.Tx) (sql.NullInt64, error) {
	if !n.hasServes {
		return sql.NullInt64{}, nil
	}
	req, err := db.TaskRequest(tx, n.serves)
	if errors.Is(err, sql.ErrNoRows) {
		return req, refusal(fmt.Sprintf("there is no T%d", n.serves))
	} else if err != nil {
		return req, err
	}
	if !req.Valid {
		return req, refusal(fmt.Sprintf("T%d serves no owner request: open the task without --request", n.serves))
	}
	return req, nil
}

func (n *newRun) newIn(req sql.NullInt64) NewIn {
	expects := "report"
	if actor.IsPerson(n.owner) && !actor.IsPerson(n.me) { // a task an agent gives a person is a decision
		expects = "decision"
	}
	return NewIn{Home: n.home, Owner: n.owner, Title: strings.TrimSpace(textsafe.Oneline(n.title)), Body: n.body, Secs: n.secs, Prio: n.prio, Estimate: n.points,
		Expects: expects, Parent: n.parent, HasParent: n.hasParent, PlacementOnly: n.placementOnly, Blockers: n.blockers, Reporter: n.reporter, UI: n.ui, DuplicateOK: n.duplicateOK,
		Tags: n.tags, Watch: n.watched, Request: req, Serves: n.serves, Draft: n.draft, ForTemps: true, Lines: n.lines, Covers: n.covers, Device: n.device}
}

// sayOnTask writes the agent's say to the founder on the new task: the task and its say are one write, so a refused say opens no task.
func (n *newRun) sayOnTask(tx *sql.Tx) error {
	if n.say == "" {
		return nil
	}
	if why, err := db.MissingTaskRef(tx, n.say); err != nil || why != "" {
		if err != nil {
			return err
		}
		return refusal("task not opened, its say " + why)
	}
	ok, why, after, err := n.tell.SayOnTask(tx, n.tid, n.me, n.say)
	if err != nil {
		return err
	}
	if !ok {
		return refusal("task not opened, its say " + why)
	}
	n.said = after
	return nil
}

// after is what the write leaves once it is over: the owners it freed moved on, and what follows a refused ask, whose writes stood.
func (n *newRun) after(err error) {
	if err == nil && n.tell != nil && len(n.freed) > 0 {
		n.tell.Edited(Edited{Task: n.tid, By: n.me, Freed: n.freed})
	}
	if n.asked != nil && !n.asked.OK && n.asked.After != nil {
		n.asked.After()
	}
}

// roughSpan is timefmt.Span's whole units, as a reply gives a timeout.
const roughSpan = false

// opened tells the opened task and answers the reply's line.
func (n *newRun) opened() string {
	limit := ""
	if n.secs != 0 {
		limit = ", timeout " + timefmt.Span(n.secs, roughSpan)
	}
	msg := n.asked.Msg
	if actor.IsPerson(n.owner) { // the one line the telling gives a founder's task needs no session
		msg += "\nit is on " + addr.Ref(n.owner) + "'s screen (`hl`)"
	}
	if n.asked.After != nil {
		// The telling can start a closed session and wait on it: the task is open, so it runs off the call, one the daemon waits on.
		after := n.asked.After
		n.tell.Background("task.new", func() { after() })
	}
	if n.said != nil {
		n.said()
		msg += "\nyour say is in the owner's chat, on this task's card"
	}
	if n.took.Valid {
		what := fmt.Sprintf("it serves the owner's request T%d", n.took.Int64)
		if n.took.Int64 == n.tid {
			what = "it is an owner's request, from the message they sent you this turn"
		}
		msg += fmt.Sprintf("\n%s; to take it out, `hl task edit T%d --no-parent`", what, n.tid)
	}
	return fmt.Sprintf("task T%d opened for %s (P%d%s): %s", n.tid, addr.Ref(n.owner), n.prio, limit, msg)
}
