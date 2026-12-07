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
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskresult"
	"github.com/handline/handline/go/taskboard/watch"
)

// newForFounder is the refusal when an agent opens a task for the founder: the task is the agent's, and the founder's decision is a turn on it.
const newForFounder = "An agent opens no task for the founder. Open it as yours, and when only the founder can decide, " +
	"put them on it: hl task comment T<n> add \"<the decision, and what you recommend>\" --turn human."

// unserved are the parameters the contract names and no action is behind yet.
func unserved(p map[string]any, keys ...string) error {
	for _, k := range keys {
		if p[k] != nil {
			return badParam(k+" is not served yet", k)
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
		return 0, badParam(key+" is text", key)
	}
	secs, err := timefmt.ParseSpan(v)
	if err == nil && secs > db.MaxTaskTimeoutS {
		err = fmt.Errorf("a task timeout is at most %s (%s is longer)", timefmt.Span(db.MaxTaskTimeoutS, false), v)
	}
	if err != nil {
		return 0, badParam(err.Error(), key)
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
		return false, badParam(key+" is true or false", key)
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
		return 0, false, badParam(key+" is a task number", key)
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
			return nil, badParam("blocked_by is a task number or a list of them", "blocked_by")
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
		if err := unserved(p, "relation", "response", "reply", "waits_on"); err != nil {
			return nil, err
		}
		owner, err := text(p, "owner")
		if err != nil {
			return nil, err
		}
		title, err := text(p, "title")
		if err != nil {
			return nil, err
		}
		body := ""
		if p["body"] != nil {
			b, ok := p["body"].(string)
			if !ok {
				return nil, badParam("body is text", "body")
			}
			body = strings.TrimSpace(textsafe.Text(b))
		}
		secs, err := timeBox(p, "time_box")
		if err != nil {
			return nil, err
		}
		if owner != actor.OwnerKey && owner != db.Gate && !contains(paths.ListAgents(home), owner) {
			return nil, agentNotFound(owner)
		}
		if owner, err = paths.TakesTask(c.Server().DB, owner, 0); err != nil { // a task given to a seat goes to its agent
			return nil, err
		}
		watched, err := watchParam(p, owner)
		if err != nil {
			return nil, err
		}
		if watched != nil && secs == 0 {
			secs = gateDeadline(home, watched)
		}
		reporter := ""
		if p["reporter"] != nil {
			if reporter, err = text(p, "reporter"); err != nil {
				return nil, err
			}
			if reporter != actor.OwnerKey && !contains(paths.ListAgents(home), reporter) {
				return nil, agentNotFound(reporter)
			}
		}
		prio := int64(db.DefaultPriority)
		if p["priority"] != nil {
			if prio, err = parsePriority(p["priority"]); err != nil {
				return nil, err
			}
		}
		points, _, err := estimateParam(p)
		if err != nil {
			return nil, err
		}
		ui, err := optionalBool(p, "ui")
		if err != nil {
			return nil, err
		}
		draft, err := optionalBool(p, "draft")
		if err != nil {
			return nil, err
		}
		if draft && (actor.IsPerson(owner) || owner == db.Gate) {
			return nil, refusal("only an agent's task can be a draft: a draft waits for its assignee's plan and for someone to queue it")
		}
		duplicateOK := false
		if v := p["duplicate_ok"]; v != nil {
			b, isBool := v.(bool)
			if !isBool {
				return nil, badParam("duplicate_ok is true or false", "duplicate_ok")
			}
			duplicateOK = b
		}
		parent, hasParent, err := optionalTask(p, "parent")
		if err != nil {
			return nil, err
		}
		noParent, err := optionalBool(p, "no_parent")
		if err != nil {
			return nil, err
		}
		if noParent && hasParent {
			return nil, badParam("no_parent and parent together: choose one", "no_parent")
		}
		serves, hasServes, err := optionalTask(p, "request")
		if err != nil {
			return nil, err
		}
		if hasServes && hasParent {
			return nil, badParam("request and parent together: a sub-task serves its parent's request; choose one", "request")
		}
		if actor.IsPerson(owner) && c.Caller.Role != "owner" {
			return nil, refusal(newForFounder)
		}
		tags, err := TagList(p, "tags")
		if err != nil {
			return nil, err
		}
		if len(tags) > maxTags {
			return nil, badParam(fmt.Sprintf("a task carries at most %d tags", maxTags), "tags")
		}
		blockers, err := blockersParam(p)
		if err != nil {
			return nil, err
		}
		lines, err := newLines(p)
		if err != nil {
			return nil, err
		}
		covers, _, err := coversParam(p)
		if err != nil {
			return nil, err
		}
		summary, err := summaryParam(p)
		if err != nil {
			return nil, err
		}
		me := c.Caller.Actor()
		say, err := optText(p, "say")
		if err != nil {
			return nil, err
		}
		if say = strings.TrimSpace(textsafe.Text(say)); say != "" {
			if c.Caller.Role != "agent" || tell == nil {
				return nil, badParam("say is an agent's word to the founder about the task it opens", "say")
			}
			if strings.Contains(say, "\n") {
				return nil, badParam("say is one line: the line of the task's card", "say")
			}
			if say, err = c.Mentions(say); err != nil {
				return nil, err
			}
		}
		expects := "report"
		if actor.IsPerson(owner) && me != actor.OwnerKey { // a task given to the founder is a decision
			expects = "decision"
		}
		clean := strings.TrimSpace(textsafe.Oneline(title))
		var (
			tid   int64
			asked *Asked
			freed []string
			said  func() // the say's typing, after the commit
			took  sql.NullInt64 // the request a task with no parent took by inference, not by request
		)
		out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
			freed, said, took = nil, nil, sql.NullInt64{}
			if err := claimImages(tx, home, me, body, "", "body"); err != nil {
				return nil, err
			}
			var err error
			req := sql.NullInt64{}
			if hasServes {
				if err := tx.QueryRow("SELECT request FROM tasks WHERE id = ?", serves).Scan(&req); errors.Is(err, sql.ErrNoRows) {
					return nil, refusal(fmt.Sprintf("there is no T%d", serves))
				} else if err != nil {
					return nil, err
				}
				if !req.Valid {
					return nil, refusal(fmt.Sprintf("T%d serves no founder request: open the task without --request", serves))
				}
			}
			if !hasParent && !noParent && !hasServes && owner != db.Gate {
				if parent, err = requestHeld(tx, me); err != nil {
					return nil, err
				}
				hasParent = parent != 0
			}
			tid, asked, err = OpenTask(tx, tell, me, NewIn{Owner: owner, Title: clean, Body: body, Secs: secs, Prio: prio, Estimate: points, Expects: expects,
				Parent: parent, HasParent: hasParent, Blockers: blockers, Reporter: reporter, UI: ui, DuplicateOK: duplicateOK, Tags: tags,
				Watch: watched, Request: req, Serves: serves, Draft: draft, ForTemps: true, Lines: lines, Covers: covers, Summary: summary})
			if err != nil {
				return nil, err
			}
			if !asked.OK {
				return nil, &rpc.CommitThen{Err: refusal(asked.Msg)}
			}
			if !hasParent && !hasServes && !actor.IsPerson(me) {
				if err := tx.QueryRow("SELECT request FROM tasks WHERE id = ?", tid).Scan(&took); err != nil {
					return nil, err
				}
			}
			if say != "" {
				if why, err := db.MissingTaskRef(tx, say); err != nil || why != "" {
					if err != nil {
						return nil, err
					}
					return nil, refusal("task not opened, its say " + why)
				}
				ok, why, after, err := tell.SayOnTask(tx, tid, me, say)
				if err != nil {
					return nil, err
				}
				if !ok { // the task and its say are one write: neither stands
					return nil, refusal("task not opened, its say " + why)
				}
				said = after
			}
			// The new task blocks its parent, and its own blocker may block it.
			for _, blocked := range []int64{parent, tid} {
				if o, err := freeHolder(tx, blocked); err != nil {
					return nil, err
				} else if o != "" {
					freed = append(freed, o)
				}
			}
			return accepted(fmt.Sprintf("task T%d opened for %s", tid, addr.Ref(owner)), map[string]any{"task": tid}), nil
		})
		if err == nil && tell != nil && len(freed) > 0 {
			tell.Edited(Edited{Task: tid, By: me, Freed: freed})
		}
		if asked != nil && !asked.OK && asked.After != nil {
			asked.After() // the refusal's writes stood: what follows them still runs
		}
		if err != nil {
			return nil, err
		}
		limit := ""
		if secs != 0 {
			limit = ", timeout " + timefmt.Span(secs, false)
		}
		msg := asked.Msg
		if actor.IsPerson(owner) { // the one line the telling gives a founder's task needs no session
			msg += "\nit is on the founder's screen (`hl`)"
		}
		if asked.After != nil {
			// The telling can start a closed session and wait on it: the task is open, so it runs off the call, one the daemon waits on.
			after := asked.After
			tell.Background("task.new", func() { after() })
		}
		if said != nil {
			said()
			msg += "\nyour say is in the founder's chat, on this task's card"
		}
		if took.Valid {
			what := fmt.Sprintf("it serves the founder's request T%d", took.Int64)
			if took.Int64 == tid {
				what = "it is a founder's request, from the message he sent you this turn"
			}
			msg += fmt.Sprintf("\n%s; if not, `hl task edit T%d --request T<n>|none`", what, tid)
		}
		out["said"] = fmt.Sprintf("task T%d opened for %s (P%d%s): %s", tid, addr.Ref(owner), prio, limit, msg)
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
	Summary            *string       // its one line for the founder; nil or "" for none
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
			return nil, badParam("a new task's lines are numbered in order: give each line's text only", "lines")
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
		return nil, badParam("a gate watches something: watch {vendor, target, until}", "watch")
	case owner != db.Gate && given:
		return nil, badParam("watch goes with owner gate", "watch")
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
		return nil, badParam("watch is {vendor, target, until}", "watch")
	}
	vendor, _ := m["vendor"].(string)
	target, _ := m["target"].(string)
	until, isText := m["until"].(string)
	if m["until"] != nil && !isText {
		return nil, badParam("watch.until is text", "watch")
	}
	w, err := watch.Parse(vendor, target, until)
	if err != nil {
		return nil, badParam(err.Error(), "watch")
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
	owner, err := paths.TakesTask(tx, in.Owner, 0)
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
		reporter := in.Reporter
		if reporter == me {
			reporter = ""
		}
		if tid, err = db.NewTaskServing(tx, clean, owner, me, parent, prio, expects, secs, reporter, in.Request); err != nil {
			return err
		}
		if in.Estimate != 0 {
			if _, err := tx.Exec("UPDATE tasks SET estimate = ? WHERE id = ?", in.Estimate, tid); err != nil {
				return err
			}
		}
		if in.UI {
			if err := taskresult.MarkUI(tx, tid); err != nil {
				return err
			}
		}
		if me == actor.OwnerKey && !in.Draft { // the founder's own task needs no one's approval
			if _, err := db.SetTaskQueued(tx, tid, actor.OwnerKey); err != nil {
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
		if in.Summary != nil && *in.Summary != "" {
			if _, err := tx.ExecContext(context.Background(), "UPDATE tasks SET summary = ? WHERE id = ?", *in.Summary, tid); err != nil {
				return err
			}
			payload = append(payload, kv{"summary", *in.Summary})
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
	if me == actor.OwnerKey && actor.IsPerson(owner) {
		// Routing has no founder-to-founder edge, so the brief is written as the request any task to the founder carries, without being
		// routed or told: queued on their screen for a decision the daemon asks them (AskFounder); any other asks them nothing, so its
		// brief is kept settled, as a draft's is.
		state := ""
		if expects != "decision" {
			state = "withdrawn"
		}
		rid, err := db.AddRequest(tx, db.NewRequest{Requester: actor.OwnerKey, Target: actor.OwnerKey, Body: body, Kind: "task", State: state})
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
			if me != actor.OwnerKey { // the founder's own task is queued by open
				if _, err := db.SetTaskQueued(tx, tid, me); err != nil {
					return 0, nil, err
				}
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
