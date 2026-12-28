// Package chatwrites serves the chat page's write methods and the actions behind them:
// each writes its effect and its write_effects record in one transaction (rpc.Conn.Effect), so a retry after
// a crash answers and repeats nothing. The telling follows the commit, on the supervisor's Env.
package chatwrites

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/store"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/requestref"
	"github.com/handline/handline/go/taskboard/supervisor"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// Register adds the chat writes to the server's table.
// tell is what follows a task the writes open or settle once it has committed; runs is the terminal host's side of the founder's `!`
// messages (nil: none); spoke is told each person's chat message that went to an agent (nil: no one is); answers answers the question an
// agent waits on with a person's message (nil: none is).
func Register(s *rpc.Server, e *supervisor.Env, tell taskwrites.Teller, runs Runner, spoke func(c *rpc.Conn, agent string), answers Answerer) {
	w := &writes{e, tell, attachments.New(e.Home), runs, spoke, answers}
	s.Register("chat.send", rpc.Method{Waits: true, Handler: w.send, Refresh: w.refreshSend})
	s.Register("chat.send_now", rpc.Method{Waits: true, Handler: w.sendNow})
	s.Register("chat.cancel", rpc.Method{Waits: true, Handler: w.cancel})
	s.Register("chat.seen", rpc.Method{Handler: w.seen})
	s.Register("chat.seen_all", rpc.Method{Handler: w.seenAll})
	s.Register("inbox.mark_read", rpc.Method{Handler: w.markRead})
	w.registerMessages(s)
	w.registerAnswers(s)
	w.registerRequests(s)
}

type writes struct {
	e       *supervisor.Env
	tell    taskwrites.Teller
	images  *attachments.Store
	runs    Runner
	spoke   func(c *rpc.Conn, agent string)
	answers Answerer
}

// said tells spoke a person's message to agent that went.
func (w *writes) said(c *rpc.Conn, agent string, err error) {
	if err == nil && w.spoke != nil && actor.IsPerson(c.Caller.Actor()) {
		w.spoke(c, agent)
	}
}

// requestParam is a message number: an integer, never a boolean.
func requestParam(p map[string]any, key string) (int64, error) {
	n, ok := rpc.AsInt(p[key])
	if !ok {
		return 0, rpc.BadParam(key+" is a message number", key)
	}
	return n, nil
}

// refParam is the request p[key] names, by id or ref. One the caller may not read gets missing's answer, so it is told what a missing
// one is told.
func (w *writes) refParam(q db.Q, c *rpc.Conn, p map[string]any, key string, missing func(name string) error) (int64, error) {
	rid, err := requestref.Resolve(q, p[key], requestref.Viewer(c), key)
	if name, ok := requestref.Missing(err); ok {
		return 0, missing(name)
	}
	return rid, err
}

func noMessage(name string) error { return notFound("message", name, "no message "+name) }

func text(p map[string]any, key string) (string, error) {
	s, ok := p[key].(string)
	if !ok || strings.TrimSpace(s) == "" {
		return "", rpc.BadParam(key+" is text and not empty", key)
	}
	return s, nil
}

func notFound(what, name, message string) *rpc.Error {
	e := rpc.NotFoundError(message)
	e.Data = map[string]any{"what": what, "name": name}
	return e
}

func message(q db.Q, rid int64) (*db.Request, error) {
	row, err := db.GetRequest(q, rid)
	if err != nil {
		return nil, err
	}
	if row == nil {
		return nil, notFound("message", strconv.FormatInt(rid, 10), fmt.Sprintf("no message %d", rid))
	}
	return row, nil
}

func (w *writes) agentNamed(p map[string]any) (string, error) {
	name, ok := p["agent"].(string)
	if !ok || name == "" {
		return "", rpc.BadParam("agent is an agent's name", "agent")
	}
	for _, a := range paths.ListAgents(w.e.Home) {
		if a == name {
			return name, nil
		}
	}
	return "", notFound("agent", name, "no such agent: "+name)
}

// refuse is an action's "no": its writes stand when it says so (a denied request is kept as a row), else nothing is written.
func refuse(r *Result) error {
	err := rpc.Refused(r.Msg, "", "")
	if r.Keep {
		return &rpc.CommitThen{Err: err}
	}
	return err
}

// stateRefusal is refuse with the gate "state": the message is not in a condition the call can act on.
func stateRefusal(r *Result) error {
	err := rpc.Refused(r.Msg, "state", "")
	if r.Keep {
		return &rpc.CommitThen{Err: err}
	}
	return err
}

// writeResult runs fn in the call's transaction and replies with what the action told once it committed. fn answers the action's result and the
// extra members the reply carries; a refusal is turned into the error that word is, by refusal.
func (w *writes) writeResult(c *rpc.Conn, refusal func(*Result) error, fn func(tx *sql.Tx) (*Result, map[string]any, error)) (any, error) {
	var res *Result
	_, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		var more map[string]any
		var err error
		if res, more, err = fn(tx); err != nil {
			return nil, err
		}
		if !res.OK {
			return nil, refusal(res)
		}
		out := map[string]any{"accepted": true, "said": res.Note}
		for k, v := range more {
			out[k] = v
		}
		return out, nil
	})
	if res != nil && !res.OK && res.Keep && res.Tell != nil {
		res.Tell() // the refusal's writes stood: what follows them still runs
	}
	if err != nil {
		return nil, err
	}
	out := map[string]any{"accepted": true, "said": res.Tell()}
	if res.Request != 0 {
		out["request"] = res.Request
	}
	return out, nil
}

// imageIDs is send's attachments: up to attachments.MaxPerMessage ids, and none with a task.
func imageIDs(p map[string]any) ([]string, error) {
	v := p["attachments"]
	if v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok || len(list) == 0 || len(list) > attachments.MaxPerMessage || p["task"] != nil {
		return nil, rpc.BadParam(fmt.Sprintf("attachments is 1 to %d attachment ids, and not with a task", attachments.MaxPerMessage), "attachments")
	}
	ids := make([]string, len(list))
	for i, x := range list {
		if ids[i], ok = x.(string); !ok || !attachments.ValidID(ids[i]) {
			return nil, rpc.BadParam("attachments holds attachment ids", "attachments")
		}
	}
	return ids, nil
}

// refPaths is send's refs: the founder's, up to attachments.MaxPerMessage with the attachments, and none with a task.
func refPaths(c *rpc.Conn, p map[string]any, ids int) ([]string, error) {
	v := p["refs"]
	if v == nil {
		return nil, nil
	}
	if c.Caller.Role != "owner" {
		return nil, rpc.Refused("refs name paths on the daemon's machine: the owner's only", "role", "")
	}
	list, ok := v.([]any)
	if !ok || len(list) == 0 || len(list)+ids > attachments.MaxPerMessage || p["task"] != nil {
		return nil, rpc.BadParam(fmt.Sprintf("refs is 1 to %d paths, with the attachments, and not with a task", attachments.MaxPerMessage), "refs")
	}
	paths := make([]string, len(list))
	seen := map[string]bool{}
	for i, x := range list {
		if paths[i], ok = x.(string); !ok || paths[i] == "" || len(paths[i]) > 4096 || seen[paths[i]] {
			return nil, rpc.BadParam("refs holds distinct paths", "refs")
		}
		seen[paths[i]] = true
	}
	return paths, nil
}

func (w *writes) send(c *rpc.Conn, p map[string]any) (any, error) {
	ids, err := imageIDs(p)
	if err != nil {
		return nil, err
	}
	named := map[string]bool{} // what counts toward attachments.MaxPerMessage: the images the body names and those listed
	body0, _ := p["body"].(string)
	for _, r := range attachments.Refs(body0) {
		named[r.ID] = true
	}
	for _, id := range ids {
		named[id] = true
	}
	refPathList, err := refPaths(c, p, len(named))
	if err != nil {
		return nil, err
	}
	refs, err := attachments.CheckPathRefs(refPathList)
	if err != nil {
		return nil, err
	}
	var body string
	if len(ids)+len(refs) > 0 { // the pictures or the paths may be the whole message
		body, _ = p["body"].(string)
	} else if body, err = text(p, "body"); err != nil {
		return nil, err
	}
	agent, _ := p["agent"].(string)
	if agent == "" {
		return nil, rpc.BadParam("agent is an agent's name", "agent")
	}
	d, err := deliveryParam(p)
	if err != nil {
		return nil, err
	}
	task := p["task"]
	var parent int64
	if v := p["parent"]; v != nil {
		if task != nil {
			return nil, rpc.BadParam("a message under another is not a task", "parent")
		}
		if parent, err = w.refParam(w.e.DB, c, p, "parent", noMessage); err != nil {
			return nil, err
		}
	}
	quote, err := quoteParam(p, parent)
	if err != nil {
		return nil, err
	}
	if task != nil {
		if err := checkTask(task); err != nil {
			return nil, err
		}
	}
	if _, err := w.agentNamed(p); err != nil {
		return nil, err
	}
	if agent, err = paths.Reaches(w.e.DB, agent); err != nil {
		return nil, err
	}
	if task != nil {
		out, err := w.sendTask(c, agent, body, task)
		w.said(c, agent, err)
		return out, err
	}
	if agent, err = w.seatFor(c, agent); err != nil {
		return nil, err
	}
	body = strings.TrimSpace(textsafe.Text(body))
	if cmdruns.IsCommand(body) && c.Caller.Role == "owner" { // a command runs on the daemon's machine: the founder's, as shell.open
		return w.sendCommand(c, p, agent, body)
	}
	if actor.IsPerson(c.Caller.Actor()) && len(ids)+len(refs) == 0 && parent == 0 && len(attachments.Refs(body)) == 0 {
		if out, handled, err := w.sendAnswer(c, agent, body); handled || err != nil {
			w.said(c, agent, err)
			return out, err
		}
	}
	if w.runs != nil && actor.IsPerson(c.Caller.Actor()) {
		if err := w.runs.SettleRuns(); err != nil { // a command that just ended rides on this message, not a later one
			return nil, err
		}
	}
	var act func(rid int64)
	var receipt map[string]any
	if w.e.StructuredAgent(agent) {
		act = w.sendAct(agent, d, &receipt)
	}
	out, err := w.writeResult(c, refuse, func(tx *sql.Tx) (*Result, map[string]any, error) {
		images, err := w.images.CheckMessage(tx, body, "body", ids, false)
		if err != nil {
			return nil, nil, err
		}
		var res *Result
		if parent != 0 {
			res, err = w.sendUnder(tx, c.Caller.Actor(), agent, parent, quote, body, act)
		} else {
			res, err = sayWrite(w.e, tx, c.Caller.Actor(), agent, body, 0, nil, act)
		}
		if res != nil {
			if err == nil && res.OK && len(images) > 0 {
				err = attachments.Record(tx, res.Request, images)
			}
			if err == nil && res.OK && len(refs) > 0 {
				err = attachments.RecordPathRefs(tx, res.Request, refs)
			}
			// The connection proved the founder (the founder key, or a paired device): these are the founder's own words.
			if err == nil && res.OK && res.Request != 0 && c.Caller.Role == "owner" {
				err = db.MarkFounderAuthored(tx, res.Request)
			}
			if err == nil && res.OK && res.Request != 0 && actor.IsPerson(c.Caller.Actor()) {
				err = cmdruns.Carry(tx, agent, res.Request)
			}
			return res, map[string]any{"request": res.Request}, err
		}
		return nil, nil, err
	})
	if m, ok := out.(map[string]any); ok && receipt != nil {
		m["receipt"] = receipt
	}
	w.said(c, agent, err)
	return w.awaitTyped(c, out, err)
}

// checkTask is the shape of send's task: {title, time_box}.
func checkTask(task any) error {
	t, ok := task.(map[string]any)
	if !ok {
		return rpc.BadParam("task is {title, time_box}", "task")
	}
	if _, err := text(t, "title"); err != nil {
		return err
	}
	if t["time_box"] == nil {
		return nil
	}
	s, err := text(t, "time_box")
	if err != nil {
		return err
	}
	secs, err := timefmt.ParseSpan(s)
	if err == nil && secs > db.MaxTaskTimeoutS {
		err = fmt.Errorf("a task timeout is at most %s (%s is longer)", timefmt.Span(db.MaxTaskTimeoutS, false), s)
	}
	if err != nil {
		return rpc.BadParam(err.Error(), "time_box")
	}
	return nil
}

// quoteMax is the longest quote chat.send takes, in characters as sent, before whitespace is collapsed: the schema's maxLength.
const quoteMax = 1000

// quoteParam is send's quote with its whitespace collapsed, "" for none: words picked from the parent, so never without one.
func quoteParam(p map[string]any, parent int64) (string, error) {
	v, has := p["quote"]
	if !has {
		return "", nil
	}
	s, ok := v.(string)
	quote := collapsed(s)
	if !ok || quote == "" || utf8.RuneCountInString(s) > quoteMax || parent == 0 {
		return "", rpc.BadParam(fmt.Sprintf("quote is up to %d characters of the parent message, and goes with parent", quoteMax), "quote")
	}
	return quote, nil
}

// collapsed is s with each run of whitespace one space, trimmed.
func collapsed(s string) string { return strings.Join(strings.Fields(s), " ") }

// sendUnder is a message that replies to parent: a say to the agent with the parent link, whoever it is between. It settles nothing.
// A quote must be words of the parent, whitespace aside, so the message never shows the parent saying what it did not.
func (w *writes) sendUnder(tx *sql.Tx, me, agent string, parent int64, quote, body string, act func(rid int64)) (*Result, error) {
	row, err := message(tx, parent)
	if err != nil {
		return nil, err
	}
	if quote != "" && !strings.Contains(collapsed(row.Body), quote) {
		return nil, rpc.BadParam("quote is not in the parent message", "quote")
	}
	res, err := sayWrite(w.e, tx, me, agent, body, parent, nil, act)
	if err != nil || res == nil || !res.OK || res.Request == 0 {
		return res, err
	}
	if quote != "" {
		if err = db.SetQuote(tx, res.Request, quote); err != nil {
			return nil, err
		}
	}
	return res, nil
}

func (w *writes) cancel(c *rpc.Conn, p map[string]any) (any, error) {
	rid, err := w.refParam(w.e.DB, c, p, "request", noMessage)
	if err != nil {
		return nil, err
	}
	confirm := false
	if v, ok := p["confirm"]; ok && v != nil {
		if confirm, ok = v.(bool); !ok {
			return nil, rpc.BadParam("confirm is true or false", "confirm")
		}
	}
	needsConfirm := func(plan string) error {
		e := rpc.Refused(plan, "confirm", "")
		e.Data["plan"] = plan
		return e
	}
	after := &supervisor.After{}
	if err := w.withdrawHeld(rid, c.Caller.Actor()); err != nil {
		return nil, err
	}
	res, err := w.writeResult(c, refuse, func(tx *sql.Tx) (*Result, map[string]any, error) {
		row, err := message(tx, rid)
		if err != nil {
			return nil, nil, err
		}
		if row.Requester != c.Caller.Actor() {
			return nil, nil, rpc.Refused("that message is not one the person sent", "state", "")
		}
		if _, err := w.e.ReopenConfirmed(tx, row); err != nil { // rolled back with the transaction when the confirm is missing
			return nil, nil, err
		}
		if now, err := message(tx, rid); err != nil {
			return nil, nil, err
		} else if now.State != "queued" {
			if end := w.settledCancel(now); end != nil {
				return nil, nil, end
			}
		}
		ok, plan, err := CancelPlan(tx, rid)
		if err != nil {
			return nil, nil, err
		}
		if !ok {
			return nil, nil, rpc.Refused(plan, "state", "")
		}
		if row.DeliveredAt.Valid && !confirm {
			return nil, nil, needsConfirm(plan)
		}
		// a delivery between the check above and this write needs the confirm too
		var late string
		guard := func(q db.Q, now *db.Request) string {
			if now.DeliveredAt.Valid && !confirm {
				_, late, _ = CancelPlan(q, rid)
				return late
			}
			return ""
		}
		var note string
		cp, ok, msg, err := w.e.CancelWrite(tx, c.Caller.Actor(), after, rid, func(_ db.Q, m string) error { note = m; return nil }, guard)
		if err != nil {
			return nil, nil, err
		}
		if late != "" {
			return nil, nil, needsConfirm(late)
		}
		if !ok {
			return refusal(msg), nil, nil
		}
		return &Result{OK: true, Note: note, Tell: func() string {
			if cp == nil { // never delivered: withdrawn, and nobody is told
				return note
			}
			return guarded(w.e, fmt.Sprintf("telling after the cancel of request %d", rid), func() (string, error) { return w.e.CancelTell(w.e.DB, cp) })
		}}, nil, nil
	})
	if err == nil {
		after.Run()
	}
	return res, err
}

// settledCancel is the settled refusal of a cancel of a message that is not waiting any more: withdrawn or cancelled already is the end
// the cancel asked for, by the person who sent it; one that went out was sent, and cannot be taken back.
func (w *writes) settledCancel(row *db.Request) error {
	end := rpc.Settled{Outcome: "sent", At: row.StateAt.Int64}
	if row.State != "withdrawn" && row.State != "landed" && row.State != "done" && row.Reason.String != supervisor.CancelVerdict {
		return nil // closed some other way (rejected, failed): CancelPlan says how
	}
	if row.State == "withdrawn" || row.Reason.String == supervisor.CancelVerdict { // a delivered one is closed with that verdict
		end.Outcome, end.Same = "withdrawn", true
		if row.State != "withdrawn" {
			end.Outcome = "cancelled"
		}
		if kind, id, ok := actor.Parse(row.Requester); ok && kind == actor.Person {
			end.By, _, _ = team.Named(w.e.DB, id)
		}
	}
	return rpc.SettledRefusal(end)
}

func (w *writes) seen(c *rpc.Conn, p map[string]any) (any, error) {
	upto, err := requestParam(p, "up_to")
	if err != nil {
		return nil, err
	}
	agent, err := w.agentNamed(p)
	if err != nil {
		return nil, err
	}
	said := fmt.Sprintf("%s's messages are marked seen", addr.Ref(agent))
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if err := ForYouSeen(tx, c.Caller.Actor(), agent, upto); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "said": said}, nil
	})
}

// seenAll is chat.seen for every agent that ever wrote to the person, up to the newest message when it runs.
func (w *writes) seenAll(c *rpc.Conn, _ map[string]any) (any, error) {
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		var newest int64
		newest, err := store.NewestRequest(tx)
		if err != nil {
			return nil, fmt.Errorf("newest message: %w", err)
		}
		agents, err := writersToPerson(tx, c.Caller.Actor())
		if err != nil {
			return nil, fmt.Errorf("who wrote to the person: %w", err)
		}
		for _, a := range agents {
			if err := ForYouSeen(tx, c.Caller.Actor(), a, newest); err != nil {
				return nil, fmt.Errorf("marking %s seen: %w", a, err)
			}
		}
		return map[string]any{"accepted": true, "said": "every agent's messages are marked seen"}, nil
	})
}

func writersToPerson(tx *sql.Tx, person string) ([]string, error) {
	rows, err := tx.QueryContext(context.Background(), "SELECT DISTINCT requester FROM requests WHERE target = ? AND requester != ?", person, person)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func (w *writes) sendNow(c *rpc.Conn, p map[string]any) (any, error) {
	rid, err := w.refParam(w.e.DB, c, p, "request", func(name string) error {
		return notFound("request", name, "no message "+name+" of yours")
	})
	if err != nil {
		return nil, err
	}
	if out, handled, err := w.promoteHeld(c, rid); handled {
		if out != nil {
			out["request"] = rid
		}
		return w.awaitTyped(c, out, err)
	}
	var target string
	out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		row, err := db.GetRequest(tx, rid)
		if err != nil {
			return nil, err
		}
		if row == nil || row.Requester != c.Caller.Actor() {
			return nil, notFound("request", strconv.FormatInt(rid, 10), fmt.Sprintf("no message %d of yours", rid))
		}
		marked, err := db.MarkSendNow(tx, rid)
		if err != nil {
			return nil, err
		}
		if !marked {
			return nil, rpc.Refused(fmt.Sprintf("message %d is no longer waiting: it was sent or closed", rid), "", "")
		}
		target = row.Target
		return map[string]any{"accepted": true, "said": fmt.Sprintf("message %d is told to %s now", rid, addr.Ref(target))}, nil
	})
	if err != nil {
		return nil, err
	}
	if w.e.Wired() {
		w.e.PushVerb(target, 0)
	}
	out["request"] = rid
	return w.awaitTyped(c, out, nil)
}

// sendTask is chat.send with a task: the message is the task's brief, and the agent is asked and the task row written in one transaction
// with the call's record, so a retry opens no second task.
func (w *writes) sendTask(c *rpc.Conn, agent, body string, task any) (any, error) {
	t := task.(map[string]any)
	title, _ := t["title"].(string)
	var secs int64
	if s, ok := t["time_box"].(string); ok {
		secs, _ = timefmt.ParseSpan(s)
	}
	if w.tell == nil {
		return nil, fmt.Errorf("a message that opens a task needs the task teller")
	}
	me := c.Caller.Actor()
	var (
		tid   int64
		asked *taskwrites.Asked
	)
	brief := strings.TrimSpace(textsafe.Text(body))
	out, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if _, err := w.images.CheckMessage(tx, brief, "body", nil, false); err != nil {
			return nil, err
		}
		var err error
		tid, asked, err = taskwrites.OpenTask(tx, w.tell, me, taskwrites.NewIn{Home: w.e.Home, Owner: agent, Title: strings.TrimSpace(textsafe.Oneline(title)),
			Body: brief, Secs: secs, Prio: db.DefaultPriority, Expects: "report"})
		if err != nil {
			return nil, err
		}
		if !asked.OK {
			return nil, &rpc.CommitThen{Err: rpc.Refused(asked.Msg, "", "")}
		}
		opened, err := db.GetTask(tx, tid) // a seat's task went to its agent, and an agent's to the seat that serves its person
		if err != nil {
			return nil, err
		}
		to := opened.Owner
		return map[string]any{"accepted": true, "said": fmt.Sprintf("task T%d opened for %s", tid, addr.Ref(to)), "request": asked.RID}, nil
	})
	if asked != nil && !asked.OK && asked.After != nil {
		guarded(w.e, "telling after a refused task", func() (string, error) { return asked.After(), nil }) // the refusal's writes stood
	}
	if err != nil {
		return nil, err
	}
	msg := asked.Msg
	if asked.After != nil {
		if extra := guarded(w.e, fmt.Sprintf("telling after T%d opened", tid), func() (string, error) { return asked.After(), nil }); extra != "" {
			msg += "\n" + extra
		}
	}
	out["said"] = msg
	return out, nil
}
