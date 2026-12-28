package taskwrites

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskresult"
	"github.com/handline/handline/go/taskboard/watch"
)

// newForFounder is the refusal when an agent opens a task for the founder: the task is the agent's, and the founder's decision is a turn on it.
const newForFounder = "An agent opens no task for the owner. Open it as yours, and when only the owner can decide, " +
	"put them on it: hl task comment T<n> add \"<the decision, and what you recommend>\" --turn human."

// unserved are the parameters the contract names and no action is behind yet.
func unserved(p map[string]any, keys ...string) error {
	for _, k := range keys {
		if p[k] != nil {
			return rpc.BadParam(k+" is not served yet", k)
		}
	}
	return nil
}

// timeBox is the task timeout under key in seconds, 0 when it is not given.
func timeBox(p map[string]any, key string) (int64, error) {
	if p[key] == nil {
		return 0, nil
	}
	v, ok := p[key].(string)
	if !ok {
		return 0, rpc.BadParam(key+" is text", key)
	}
	secs, err := timefmt.ParseSpan(v)
	if err == nil && secs > db.MaxTaskTimeoutS {
		err = fmt.Errorf("a task timeout is at most %s (%s is longer)", timefmt.Span(db.MaxTaskTimeoutS, false), v)
	}
	if err != nil {
		return 0, rpc.BadParam(err.Error(), key)
	}
	return secs, nil
}

// optionalBool is a true or false param, false when absent.
func optionalBool(p map[string]any, key string) (bool, error) {
	if p[key] == nil {
		return false, nil
	}
	b, ok := p[key].(bool)
	if !ok {
		return false, rpc.BadParam(key+" is true or false", key)
	}
	return b, nil
}

// optionalTask is the param under key as a task number, ok false when it is absent.
func optionalTask(p map[string]any, key string) (int64, bool, error) {
	if p[key] == nil {
		return 0, false, nil
	}
	n, ok := rpc.AsInt(p[key])
	if !ok {
		return 0, false, rpc.BadParam(key+" is a task number", key)
	}
	return n, true, nil
}

// blockersParam is blocked_by: one task number, or a list of them; the numbers in order, repeats once.
func blockersParam(p map[string]any) ([]int64, error) {
	raw, many := p["blocked_by"].([]any)
	if !many {
		n, has, err := optionalTask(p, "blocked_by")
		if !has || err != nil {
			return nil, err
		}
		return []int64{n}, nil
	}
	var out []int64
	for _, v := range raw {
		n, ok := rpc.AsInt(v)
		if !ok {
			return nil, rpc.BadParam("blocked_by is a task number or a list of them", "blocked_by")
		}
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out, nil
}

func agentNotFound(name string) error {
	e := rpc.NotFoundError("no agent named " + name)
	e.Data = map[string]any{"what": "agent", "name": name}
	return e
}

// newMethod is task.new: the task is opened and its owner asked in one call, through the routing table. The delivery, the
// task row, its link and the record of the result are one transaction, so a refused owner leaves no task row behind.
func newMethod(home string, tell Teller) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		req, err := newParams(c, p, home, tell)
		if err != nil {
			return nil, err
		}
		n := &newRun{newReq: req, home: home, tell: tell, me: c.Caller.Actor()}
		out, err := c.Effect(n.write)
		n.after(err)
		if err != nil {
			return nil, err
		}
		out["said"] = n.opened()
		return out, nil
	}
}

// requestHeld is the request task an agent is working on, which a task it opens hangs under unless it says otherwise: its current task, when
// that is the root of a request (made from a founder's message). 0 for none.
func requestHeld(tx *sql.Tx, agent string) (int64, error) {
	if actor.IsPerson(agent) {
		return 0, nil
	}
	tid, held, err := db.CurrentTask(tx, agent)
	if err != nil || !held {
		return 0, err
	}
	var n int
	err = tx.QueryRow("SELECT COUNT(*) FROM tasks WHERE id = ? AND from_request IS NOT NULL AND done_evidence IS NULL AND discarded_by IS NULL", tid).Scan(&n)
	if n == 0 {
		return 0, err
	}
	return tid, err
}

// NewIn is what OpenTask opens: the fields task.new has checked. Owner is an agent or the founder; Expects and Prio are set.
type NewIn struct {
	Home               string // the handline home, where an owner is proved: needed with a Parent
	Owner, Title, Body string
	Reporter           string // who the task answers to; "" is the opener
	Tags               []string
	Secs, Prio         int64
	Estimate           int64 // story points, 0 for none
	Expects            string
	Parent             int64
	HasParent          bool
	Blockers           []int64
	UI                 bool          // the task shows something on a screen (a label; done never requires a screenshot)
	DuplicateOK        bool          // open it even when an open task under the parent has nearly its title
	Request            sql.NullInt64 // the founder request it serves, given (task.new request); else SetTaskRequest finds it
	Serves             int64         // the task whose founder comment it serves (task.new request), 0 for none
	Watch              *db.Watch     // what a gate (Owner db.Gate) watches; nil for any other owner
	Draft              bool          // opened as a draft: its brief is kept and nobody is asked until it is queued
	ForTemps           bool          // task.new: held for a temp while the owner is busy (Teller.ForTemps); a message's task is asked at once
	Lines              []string      // its done lines, numbered from 1 in order
	Covers             []int64       // the lines of its parent it carries
	Device             string        // the machine (node id) its session starts on; "" lets placement pick a shared one
}

// newLines are task.new's lines: each a new line's text, numbered in order.
func newLines(p map[string]any) ([]string, error) {
	edits, err := linesParam(p)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(edits))
	for i, e := range edits {
		if e.n != 0 {
			return nil, rpc.BadParam("a new task's lines are numbered in order: give each line's text only", "lines")
		}
		out[i] = e.text
	}
	return out, nil
}

// watchParam is task.new's watch {vendor, target, until?}: required with owner gate, refused with any other.
func watchParam(p map[string]any, owner string) (*db.Watch, error) {
	raw, given := p["watch"]
	switch {
	case owner == db.Gate && !given:
		return nil, rpc.BadParam("a gate watches something: watch {vendor, target, until}", "watch")
	case owner != db.Gate && given:
		return nil, rpc.BadParam("watch goes with owner gate", "watch")
	case !given:
		return nil, nil
	}
	w, err := parseWatch(raw)
	if err != nil {
		return nil, err
	}
	return w, watchReady(w)
}

// parseWatch is a watch param made whole by its vendor without reading anything (watch.Parse); every refusal is a bad watch.
func parseWatch(raw any) (*db.Watch, error) {
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, rpc.BadParam("watch is {vendor, target, until}", "watch")
	}
	vendor, _ := m["vendor"].(string)
	target, _ := m["target"].(string)
	until, isText := m["until"].(string)
	if m["until"] != nil && !isText {
		return nil, rpc.BadParam("watch.until is text", "watch")
	}
	w, err := watch.Parse(vendor, target, until)
	if err != nil {
		return nil, rpc.BadParam(err.Error(), "watch")
	}
	return &w, nil
}

// watchReady refuses a watch whose vendor is not set up (watch.Ready), which may read the outside.
func watchReady(w *db.Watch) error {
	if err := watch.Ready(context.Background(), *w); err != nil {
		return refusal(err.Error())
	}
	return nil
}

// OpenTask opens a task in the caller's transaction: the owner is asked through the routing table and the task row, its link and
// the event land with the delivery. A refusal before anything is opened is the error; an owner the routing refuses is asked.OK false, with
// the writes of the refusal standing, and the caller decides how to commit them. The caller calls tell.Opened once it has committed.
func OpenTask(tx *sql.Tx, tell Teller, me string, in NewIn) (tid int64, asked *Asked, err error) {
	reporter := in.Reporter
	if reporter == me {
		reporter = ""
	}
	owner, err := newTaskSeat(tx, in.Owner, addr.NewTask{Reporter: reporter, OpenedBy: me, Parent: in.Parent, Request: in.Request.Int64})
	if err != nil {
		return 0, nil, err
	}
	body, prio, expects, secs := in.Body, in.Prio, in.Expects, in.Secs
	parent, hasParent := in.Parent, in.HasParent
	clean := in.Title
	for _, blocker := range in.Blockers { // refused before anything is opened, as the command does
		if why, err := blockerRefusal(tx, blocker); err != nil {
			return 0, nil, err
		} else if why != "" {
			return 0, nil, refusal(why)
		}
		if hasParent { // the parent waits on the new task, so a blocker that waits on the parent would close a loop
			loop, err := cyclePath(tx, parent, blocker)
			if err != nil {
				return 0, nil, err
			}
			if blocker == parent || loop != nil {
				ring := []string{"the new task"}
				for _, n := range loop {
					ring = append(ring, fmt.Sprintf("T%d", n))
				}
				ring = append(ring, fmt.Sprintf("T%d", parent), "the new task")
				return 0, nil, refusal(fmt.Sprintf("a child of T%d cannot wait on T%d: that would be a cycle, %s", parent, blocker, strings.Join(ring, " -> ")))
			}
		}
	}
	if hasParent {
		if ok, err := hasTask(tx, parent); err != nil {
			return 0, nil, err
		} else if !ok {
			return 0, nil, refusal(fmt.Sprintf("no task T%d", parent))
		}
		if err := refusePerson(tx, in.Home, parent, me, "open a sub-task under"); err != nil {
			return 0, nil, err
		}
		if !in.DuplicateOK {
			if err := duplicateRefusal(tx, parent, clean); err != nil {
				return 0, nil, err
			}
		}
	}
	if len(in.Covers) > 0 {
		at := int64(0)
		if hasParent {
			at = parent
		}
		if why, err := coversWhy(tx, at, in.Covers); err != nil {
			return 0, nil, err
		} else if why != "" {
			return 0, nil, refusal(why)
		}
	}
	unsent := false // queued for a temp: not the owner's current task
	open := func(rid int64) error {
		var err error
		if tid, err = db.NewTaskServing(tx, clean, owner, me, parent, prio, expects, secs, reporter, in.Request); err != nil {
			return err
		}
		if in.Estimate != 0 {
			if _, err := tx.Exec("UPDATE tasks SET estimate = ? WHERE id = ?", in.Estimate, tid); err != nil {
				return err
			}
		}
		if in.Device != "" {
			if err := db.SetTaskDevice(tx, tid, in.Device); err != nil {
				return err
			}
		}
		if in.UI {
			if err := taskresult.MarkUI(tx, tid); err != nil {
				return err
			}
		}
		if !in.Draft && (actor.IsPerson(me) || owner != db.Gate) { // a draft waits for task.queue, and an agent's gate is the daemon's to hold
			if _, err := db.SetTaskQueued(tx, tid, me); err != nil {
				return err
			}
		}
		if rid != 0 {
			if err := db.LinkRequest(tx, tid, rid); err != nil {
				return err
			}
		}
		if _, held, err := db.CurrentTask(tx, owner); err != nil {
			return err
		} else if !actor.IsPerson(owner) && owner != db.Gate && !held && !in.Draft && !unsent {
			if err := db.SetCurrentTask(tx, owner, tid, true); err != nil {
				return err
			}
		}
		payload := []kv{{"task_id", tid}, {"request_id", rid}, {"owner", owner}, {"expects", expects}}
		if in.Draft {
			payload = append(payload, kv{"draft", true})
		}
		if in.Serves != 0 {
			payload = append(payload, kv{db.TaskServes, in.Serves})
		}
		if len(in.Tags) > 0 {
			payload = append(payload, kv{"tags", in.Tags})
		}
		for _, text := range in.Lines {
			if _, err := db.AddTaskLine(tx, tid, text); err != nil {
				return err
			}
		}
		if len(in.Lines) > 0 {
			payload = append(payload, kv{"lines", in.Lines})
		}
		if len(in.Covers) > 0 {
			if err := db.SetTaskCovers(tx, tid, parent, in.Covers); err != nil {
				return err
			}
			payload = append(payload, kv{"covers", numbersText(in.Covers)})
		}
		for _, tag := range in.Tags {
			if _, err := tx.Exec("INSERT INTO task_tags(task_id, tag) VALUES(?, ?)", tid, tag); err != nil {
				return err
			}
		}
		if err := addEvent(tx, me, "task_new", payload...); err != nil {
			return err
		}
		if hasParent { // a child task always blocks its parent
			if err := db.AddBlock(tx, parent, tid); err != nil {
				return err
			}
			if err := addEvent(tx, me, "block_task", kv{"task_id", parent}, kv{"blocks_on", tid}); err != nil {
				return err
			}
		}
		for _, blocker := range in.Blockers {
			if why, err := recordBlock(tx, tid, blocker, me); err != nil {
				return err
			} else if why != "" {
				return refusal(why)
			}
		}
		return nil
	}
	if owner == db.Gate {
		// A gate asks no one: the daemon holds it and closes it, when what it watches changes or, with no watch, when the part that
		// opened it is done (a lease reserved).
		if err := open(0); err != nil {
			return 0, nil, err
		}
		if in.Watch == nil {
			return tid, &Asked{OK: true, Msg: in.Title}, db.OpenGate(tx, tid, me, db.Watch{})
		}
		if err := db.OpenGate(tx, tid, me, *in.Watch); err != nil {
			return 0, nil, err
		}
		return tid, &Asked{OK: true, Msg: "watching " + in.Watch.Label}, nil
	}
	if in.Draft {
		// The brief is a request withdrawn from the start, so nobody is asked; task.queue delivers the task.
		rid, err := db.AddRequest(tx, db.NewRequest{Requester: me, Target: owner, Body: body, Kind: "task", State: "withdrawn"})
		if err != nil {
			return 0, nil, err
		}
		if err := open(rid); err != nil {
			return 0, nil, err
		}
		return tid, &Asked{OK: true, Msg: fmt.Sprintf("a draft: %s is not asked until it is queued (`hl task queue T%d`)", addr.Ref(owner), tid)}, nil
	}
	if actor.IsPerson(me) && actor.IsPerson(owner) {
		// A task one person gives a person is not routed or told: its brief is written as the request any task to a person carries,
		// queued on their screen for one that asks them a decision; any other asks them nothing, so its brief is kept
		// settled, as a draft's is.
		state := ""
		if expects != "decision" {
			state = "withdrawn"
		}
		rid, err := db.AddRequest(tx, db.NewRequest{Requester: me, Target: owner, Body: body, Kind: "task", State: state})
		if err != nil {
			return 0, nil, err
		}
		if err := open(rid); err != nil {
			return 0, nil, err
		}
		return tid, &Asked{OK: true, Msg: fmt.Sprintf("a todo of your own, %s", db.MsgName(tx, rid)), RID: rid}, nil
	}
	if tell == nil {
		return 0, nil, fmt.Errorf("task.new needs the supervisor to route its ask")
	}
	if in.ForTemps && me != owner && len(in.Blockers) == 0 && !actor.IsPerson(owner) {
		if hold, where := tell.ForTemps(tx, me, owner); hold {
			// The brief is kept as a draft's is, and the task queued and unsent: a temp of the owner takes it (hireTemps), or the owner
			// when it is free and none can start (AdvanceCurrentTask).
			unsent = true
			rid, err := db.AddRequest(tx, db.NewRequest{Requester: me, Target: owner, Body: body, Kind: "task", State: "withdrawn"})
			if err != nil {
				return 0, nil, err
			}
			if err := open(rid); err != nil {
				return 0, nil, err
			}
			return tid, &Asked{OK: true, Msg: where}, nil
		}
	}
	asked, err = tell.TaskAsk(tx, AskReq{From: me, To: owner, Body: body, Kind: "task", NoCard: true, Notify: true, Within: open})
	if err != nil {
		return 0, nil, err
	}
	return tid, asked, nil
}
