package reads

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/chatcontinue"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/temps"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/requestref"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// chat.transcript, chat.locate and chat.search, and the messages and items they and chat.page are made of.

const (
	searchDefault = 20
	searchMax     = 100
	itemPrompt    = 1
	itemTask      = 2
)

// neverReached are the states of a request that was never delivered: withdrawn, replaced, denied.
const neverReached = "('denied', 'withdrawn', 'replaced')"

const reachedSQL = "state NOT IN " + neverReached

// isNeverReached is whether a request in state was never delivered (neverReached).
func isNeverReached(state any) bool {
	return state == "denied" || state == "withdrawn" || state == "replaced"
}

const carriesTask = "(kind = 'task' AND EXISTS (SELECT 1 FROM task_requests l WHERE l.request_id = requests.id))"

// openedTask is whether a request is the brief its task's opener wrote (briefSQL), with no later delivery of that task from the opener
// (a move sends the brief again) that reached its target.
const openedTask = "(kind = 'task' AND EXISTS (SELECT 1 FROM task_requests l JOIN tasks t ON t.id = l.task_id WHERE l.request_id = requests.id " +
	"AND t.opened_by = requests.requester AND l.rowid = (SELECT MIN(f.rowid) FROM task_requests f WHERE f.task_id = l.task_id) " +
	"AND NOT EXISTS (SELECT 1 FROM task_requests n JOIN requests r2 ON r2.id = n.request_id WHERE n.task_id = l.task_id " +
	"AND r2.id > requests.id AND r2.requester = requests.requester AND r2.kind = 'task' AND r2." + reachedSQL + ")))"

const requestSelect = "SELECT id, ref, ts, state_at, requester, target, state, body, " +
	"delivered_at, typed_at, landed_at, parent_id, quote, kind, answers_prompt, " +
	"(SELECT first_seen FROM prompt_blocks WHERE id = requests.answers_prompt) AS answers_seen, " +
	"(SELECT group_concat(task_id) FROM task_requests WHERE request_id = requests.id) AS tasks, " +
	"(SELECT t.title FROM tasks t JOIN task_requests q ON q.task_id = t.id WHERE q.request_id = requests.id ORDER BY t.id LIMIT 1) AS task_title, " +
	"(SELECT MIN(task_id) FROM task_requests WHERE request_id = requests.id) AS task_id FROM requests"

// chat is what one call reads with.
type chat struct {
	e      *Env
	agent  bool   // the caller is an agent: an image part carries its path
	viewer string // who reads (chatLists)
}

func isAgent(c *rpc.Conn) bool { return c != nil && c.Caller.Role == "agent" }

// personKeys is every person's key, removed ones too: their words stay in the thread.
const personKeys = "(SELECT 'p' || id FROM people)"

// chatLists is the one rule for the requests agent's chat lists, which its page, live events, chat.locate and chat.search follow. Listed: a
// person's words with it, either way, save a person's task delivery (its task card); what it says to another agent; what another agent
// sends it with a task; what it was sent on a schedule. Never the board's own words, a notice a digest listed, a forward
// (db.ForwardedSQL), or talk with its own temps. Never one not delivered (reachedSQL), save the brief of a task it opened (openedTask).
// viewer is who reads: a person reads no other person's chat with it (requestref.OthersChatSQL); anyone else, it or the daemon (""), all.
func chatLists(agent, viewer string) (sqltext.SQL, []any) {
	var other sqltext.SQL = "requester NOT IN " + personKeys + " AND requester NOT IN ('" + actor.Sys + "', '" + actor.Schedule + "')"
	where, args := "(("+
		"(requester IN "+personKeys+" AND target = ? AND NOT "+carriesTask+")"+
		" OR (requester = ? AND target IN "+personKeys+")"+
		" OR (requester = ? AND target NOT IN "+personKeys+")"+
		" OR (target = ? AND "+other+" AND "+carriesTask+")"+
		" OR (requester = '"+actor.Schedule+"' AND target = ?)"+
		") AND ("+reachedSQL+" OR (requester = ? AND "+openedTask+"))"+
		" AND NOT "+tempTalkSQL+" AND NOT "+db.Digested("")+" AND id NOT IN ("+db.ForwardedSQL+"))",
		[]any{agent, agent, agent, agent, agent, agent, agent, agent, agent, agent}
	if actor.IsPerson(viewer) {
		where = "(" + where + " AND NOT " + requestref.OthersChatSQL + ")"
		args = append(args, viewer)
	}
	return where, args
}

// HasChat is whether n has a chat of its own: an agent, not a person and not the task board, the scheduler or the gate, which only send.
func HasChat(n string) bool {
	return n != "" && !actor.IsPerson(n) && n != actor.Sys && n != actor.Schedule && n != actor.Gate
}

// chatListed is whether agent's chat lists request id for viewer (chatLists).
func (e *Env) chatListed(id int64, agent, viewer string) (bool, error) {
	where, args := chatLists(agent, viewer)
	var n int
	err := e.DB.QueryRowContext(context.Background(), string("SELECT COUNT(*) FROM requests WHERE id = ? AND "+where), append([]any{id}, args...)...).Scan(&n)
	return n > 0, err
}

func landingOf(r row) string {
	if isNeverReached(r.str("state")) {
		return "withdrawn"
	}
	state := "queued"
	if r.i("landed_at") != 0 {
		state = "delivered"
	} else if r.i("typed_at") != 0 {
		state = "typed"
	}
	return state
}

func orEmpty(v any) any {
	if v == nil {
		return ""
	}
	return v
}

// landingIsLedger is whether a message that landed so far has a receipt to read: one never delivered has none.
func landingIsLedger(landing string) bool {
	return landing == "queued" || landing == "typed" || landing == "delivered"
}

// receiptIn is the receipt of a message to a structured agent, from sends: the state its session's ledger holds for the message, nil for
// a message the session never took. Landing follows it: queued is queued, sent and unknown are typed, confirmed is delivered.
func receiptIn(sends map[string]row, r row) (map[string]any, string) {
	landing := landingOf(r)
	if !landingIsLedger(landing) {
		return nil, landing
	}
	op := sends[sendID(r)]
	state := op.str("state")
	var kept struct {
		UUID string `json:"uuid"`
	}
	if state == "" {
		state = string(supervisor.SendStateFromCursor(op.i("row_id")))
		kept.UUID = delivery.UUIDFor(supervisor.RequestOp(r.i("id")))
	} else {
		_ = json.Unmarshal([]byte(op.str("result_json")), &kept)
	}
	if state == "" || state == "withdrawn" {
		return nil, landing
	}
	switch state {
	case "queued":
		landing = "queued"
	case "confirmed":
		if landing == "queued" || landing == "typed" {
			landing = "delivered"
		}
	default: // sent, unknown, and a word a later daemon adds
		landing = "typed"
	}
	return map[string]any{"state": state, "uuid": kept.UUID}, landing
}

// decisionActions are the one-tap buttons a message to the founder carries for its task, from the task's state alone: an open task of the
// founder's is answered OK or No (No hands it back to whoever opened it).
func decisionActions(id int64, t row) []any {
	act := func(key, label, verb string, params map[string]any, needs string) any {
		params["task"] = id
		a := map[string]any{"key": key, "label": label, "verb": verb, "task": id, "params": params}
		if needs != "" {
			a["needs"] = needs
		}
		return a
	}
	if t.str("done_evidence") != "" || t.str("discarded_by") != "" {
		return nil
	}
	if !actor.IsPerson(t.str("owner")) {
		return nil
	}
	out := []any{act("ok", "OK", "task.done", map[string]any{"evidence": "OK"}, "")}
	if opener := t.str("opened_by"); !actor.IsPerson(opener) {
		out = append(out, act("no", "No", "task.handoff", map[string]any{"to": opener, "note": "No"}, ""))
	}
	return out
}

func (c *chat) messageOf(r row, f *msgFacts) map[string]any {
	receipt, state := receiptIn(f.sends, r)
	tasks := []any{}
	var actions []any
	for _, id := range linkedTasks(r) {
		t := f.tasks[id]
		tasks = append(tasks, map[string]any{"id": id, "title": t.str("title")})
		if actor.IsPerson(r.str("target")) {
			actions = append(actions, decisionActions(id, t)...)
		}
	}
	var why any
	if (state == "queued" || state == "typed") && !actor.IsPerson(r.str("target")) {
		why = f.reasons[r.i("id")]
		if receipt != nil && receipt["state"] == "unknown" {
			why = "unknown"
		}
	}
	stateAt := r["state_at"]
	if r.i("state_at") == 0 {
		stateAt = r["ts"]
	}
	m := map[string]any{"id": r.i("id"), "ref": r.str("ref"), "at": ts(r["ts"]), "state_at": ts(stateAt), "from": r.str("requester"), "to": r.str("target"),
		"state": r.str("state"), "landing": state, "sending_reason": why, "body": orEmpty(r["body"]),
		"delivered_at": ts(r["delivered_at"]), "typed_at": ts(r["typed_at"]), "landed_at": ts(r["landed_at"]),
		"parent": r.intOrNil("parent_id"), "kind": orEmpty(r["kind"]), "tasks": tasks}
	if r["quote"] != nil {
		m["quote"] = r.str("quote")
	}
	if r.set("answers_seen") {
		m["answers"] = itemID(r.i("answers_seen"), itemPrompt, r.i("answers_prompt"))
	}
	if words := f.parents[r.i("id")]; words != "" {
		m["parent_text"] = words
	}
	if len(actions) > 0 {
		m["actions"] = actions
	}
	if actor.IsPerson(r.str("requester")) && !actor.IsPerson(r.str("target")) {
		m["request_task"] = nil
		if tid, ok := f.requestTask[r.i("id")]; ok {
			m["request_task"] = tid
		}
	}
	if receipt != nil {
		m["receipt"] = receipt
	}
	if runs := f.runs[r.i("id")]; len(runs) > 0 {
		m["runs"] = runMaps(runs)
	}
	images := attachments.New(c.e.Home)
	sent := f.kept.Sent[r.i("id")]
	if pictures := images.MapsWith(sent, r.str("body")); pictures != nil {
		m["attachments"] = pictures
	}
	if parts := images.PartsWith(sent, r.str("body"), c.agent); parts != nil {
		m["parts"] = parts
	}
	return m
}

// replyItemOf is a reply as a transcript item, with the images its text names and the runs of its command blocks when it has any.
func (e *Env) replyItemOf(t transcript.Reply, runs []cmdruns.Run) map[string]any {
	item := map[string]any{"id": t.ID, "at": ts(t.At), "kind": "reply", "text": t.Text}
	if pictures := attachments.New(e.Home).MapsWith(nil, t.Text); pictures != nil {
		item["attachments"] = pictures
	}
	if len(runs) > 0 {
		item["runs"] = runMaps(runs)
	}
	return item
}

// runMaps is a message's runs as ChatMessage.runs: seconds and exit only for a run that ended with a status, output only for a person's
// command that ended.
func runMaps(runs []cmdruns.Run) []any {
	out := make([]any, 0, len(runs))
	for _, r := range runs {
		m := map[string]any{"block": r.Block, "terminal": r.Terminal, "started_at": ts(r.Started), "state": r.State}
		if r.Exit != nil {
			m["exit"], m["seconds"] = *r.Exit, r.Seconds()
		}
		if r.Output != "" {
			m["output"] = r.Output
		}
		addRemovedDevice(m, r)
		out = append(out, m)
	}
	return out
}

// addRemovedDevice sets removed_device on a run's view when its device's removal stopped it.
func addRemovedDevice(view map[string]any, r cmdruns.Run) {
	if r.RemovedDevice != nil {
		view["removed_device"] = *r.RemovedDevice
	}
}

func (c *chat) messagesOf(rs []row) ([]any, error) {
	f, err := c.factsOf(rs)
	if err != nil {
		return nil, err
	}
	out := make([]any, 0, len(rs))
	for _, r := range rs {
		out = append(out, c.messageOf(r, f))
	}
	return out, nil
}

// Param readers with the chat methods' messages.

func (e *Env) chatAgent(params map[string]any, required bool) (string, error) {
	v, has := params["agent"]
	if (!has || v == nil) && !required {
		return "", nil
	}
	name, ok := v.(string)
	if !ok || name == "" {
		return "", rpc.BadParam("agent is an agent's name", "agent")
	}
	for _, n := range e.listAgents() {
		if n == name {
			return name, nil
		}
	}
	err := rpc.NotFoundError("no such agent: " + name)
	err.Data = map[string]any{"what": "agent", "name": name}
	return "", err
}

func rangedInt(params map[string]any, key string, lo, hi int64) (*int64, error) {
	v, has := params[key]
	if !has || v == nil {
		return nil, nil
	}
	n, ok := rpc.AsInt(v)
	if _, isBool := v.(bool); !ok || isBool || (lo != 0 && n < lo) || (hi != 0 && n > hi) {
		msg := key + " is an integer"
		if hi != 0 {
			msg += fmt.Sprintf(" from %d to %d", lo, hi)
		}
		return nil, rpc.BadParam(msg, key)
	}
	return &n, nil
}

func limitOr(params map[string]any, hi int64, def int) (int, error) {
	n, err := rangedInt(params, "limit", 1, hi)
	if err != nil || n == nil {
		return def, err
	}
	return int(*n), nil
}

// What a task event moves a task to; doing is not stored, so the two events that put a task in its owner's hands stand for it. accept_task
// is from when a done waited on an accept: it reads as the done it was.
var stateAfter = map[string]string{"draft_task": "draft", "queue_task": "queued", "task_begin": "doing", "task_start": "doing",
	"mark_task_done": "done", "close_task": "closed", "discard_task": "discarded", "reopen_task": "queued",
	"accept_task": "done"}

// stateAfterEvent is stateAfter for one event: a reopened discarded task is a draft until it is queued again; an accept that waited on a
// PR's merge ended nothing.
func stateAfterEvent(kind string, p map[string]any) (string, bool) {
	switch {
	case kind == "reopen_task" && p["was"] == "discarded":
		return "draft", true
	case kind == "accept_task" && p["pr"] != nil:
		return "", false
	}
	s, ok := stateAfter[kind]
	return s, ok
}

func anySlice[T any](xs []T) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func jsonStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return setText(v)
}

func editNotes(p map[string]any) []string {
	var notes []string
	if o, ok := p["owner"].(map[string]any); ok {
		notes = append(notes, "assigned to "+jsonStr(o["new"]))
	}
	if _, ok := p["title"]; ok {
		notes = append(notes, "title changed")
	}
	if o, ok := p["priority"].(map[string]any); ok {
		notes = append(notes, fmt.Sprintf("priority %s -> %s", jsonStr(o["old"]), jsonStr(o["new"])))
	}
	if o, ok := p["request"].(map[string]any); ok {
		if r := taskRef(o["new"]); r != "" {
			notes = append(notes, "serves request "+r)
		} else {
			notes = append(notes, "serves no request")
		}
	}
	return notes
}

// chatStarts are the session starts a chat marks, of the session_starts rows where says, oldest first: each that began a conversation, and
// a resume that restarted it or changed its settings (a resume that only woke a closed session is no event in the chat).
func chatStarts(db *sql.DB, where sqltext.SQL, args ...any) ([]row, error) {
	starts, err := query(db, "SELECT id, agent, ts, session_id, cause, resumed, changed, changed_lines, text FROM session_starts WHERE (resumed = 0 OR cause IN ('restart', 'settings_applied', 'move') OR changed != '') AND "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	for _, s := range starts {
		if s.str("cause") != chatcontinue.EventKind {
			continue
		}
		// The takeover is the agent's newest chat_continued event at or before the start: the event is written before the restart that makes the start.
		ev, err := queryOne(db, "SELECT payload FROM events WHERE agent = ? AND kind = ? AND ts <= ? ORDER BY id DESC LIMIT 1", s.str("agent"), chatcontinue.EventKind, s.i("ts"))
		if err != nil {
			return nil, err
		}
		if ev != nil {
			s["takeover"] = decodeObject(ev.str("payload"))
		}
	}
	return starts, nil
}

// sessionFields are what a chat says of a session start. A resume's line offers no handoff: it is the same conversation, not one started
// from the note. It says instead what the agent wrote in the record its close took (handoff_note), null for nothing.
func sessionFields(s row) map[string]any {
	resumed, started := s.i("resumed") != 0, s.str("text")
	m := map[string]any{"cause": s.str("cause"), "handoff": nil, "resumed": resumed, "changed": s.str("changed")}
	if !resumed && started != "" {
		m["handoff"] = started
	}
	if resumed {
		var note any
		if n := handoff.NoteOf(started); n != "" {
			note = n
		}
		m["handoff_note"] = note
	}
	if p, ok := s["takeover"].(map[string]any); ok {
		m["takeover"] = map[string]any{"chat": text(p["chat"]), "tool": text(p["tool"]), "title": text(p["title"]), "note": p["outcome"] == "note"}
	}
	var lines []any
	if json.Unmarshal([]byte(s.str("changed_lines")), &lines) == nil && len(lines) > 0 {
		m["changed_lines"] = lines
	}
	return m
}

// sessionItemOf is a session start as a transcript item; false until its session id is known.
func sessionItemOf(s row) (map[string]any, bool) {
	if !s.set("session_id") {
		return nil, false
	}
	session := sessionFields(s)
	session["id"], session["started"] = s.str("session_id"), ts(s["ts"])
	return map[string]any{"id": itemID(s.i("ts"), transcript.ItemSession, s.i("id")), "at": ts(s["ts"]), "kind": "session", "session": session}, true
}

// ownerOfChat is the agent whose chat a request is part of when none is named: its non-person end, the target first.
func ownerOfChat(r row) string {
	for _, k := range []string{"target", "requester"} {
		if n := r.str(k); !actor.IsPerson(n) {
			return n
		}
	}
	return ""
}

type located struct {
	kind    string // here, chat or alone
	request int64
	agent   string
}

// locateMessage is the chat the request numbered mid is drawn in: agent's own when it lists it, else that of the request's other agent
// end that does, for viewer (chatLists).
func (e *Env) locateMessage(mid int64, agent, viewer string) (located, error) {
	r, err := queryOne(e.DB, "SELECT id, requester, target FROM requests WHERE id = ?", mid)
	if err != nil || r == nil {
		return located{kind: "alone"}, err
	}
	req := r.i("id")
	seen := map[string]bool{}
	for _, n := range []string{agent, r.str("target"), r.str("requester")} {
		if !HasChat(n) || seen[n] {
			continue
		}
		seen[n] = true
		listed, err := e.chatListed(req, n, viewer)
		if err != nil {
			return located{}, err
		}
		if listed {
			kind := "chat"
			if n == agent {
				kind = "here"
			}
			return located{kind, req, n}, nil
		}
	}
	return located{kind: "alone", request: req}, nil
}

func (e *Env) chatLocate(c *rpc.Conn, params map[string]any) (any, error) {
	mid, err := requestref.Resolve(e.DB, params["request"], requestref.Viewer(c), "request")
	if err != nil {
		return nil, err
	}
	limit, err := limitOr(params, maxLimit, pageParts)
	if err != nil {
		return nil, err
	}
	noMessage := func(msg string) error {
		err := rpc.NotFoundError(msg)
		err.Data = map[string]any{"what": "message", "name": strconv.FormatInt(mid, 10)}
		return err
	}
	r, err := queryOne(e.DB, "SELECT * FROM requests WHERE id = ?", mid)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return nil, noMessage(fmt.Sprintf("no message %d", mid))
	}
	agent, err := e.chatAgent(params, false)
	if err != nil {
		return nil, err
	}
	if agent == "" {
		agent = ownerOfChat(r)
	} else if agent, err = e.viewSeat(c, agent); err != nil {
		return nil, err
	}
	nothing := fmt.Sprintf("no chat shows message %d", mid)
	if agent == "" {
		return nil, noMessage(nothing)
	}
	found, err := e.locateMessage(mid, agent, requestref.Viewer(c))
	if err != nil {
		return nil, err
	}
	if found.kind == "alone" {
		return nil, noMessage(nothing)
	}
	chatAgent := found.agent
	ch := &chat{e: e, agent: isAgent(c), viewer: requestref.Viewer(c)}
	ps, err := ch.partsOf(chatAgent, nil, 0)
	if err != nil {
		return nil, err
	}
	at := ps.ofMessage(r.i("ts"), found.request)
	lo := ps.take(at, older, (limit+1)/2, pageSteps/2)
	hi := ps.take(at+1, newer, limit/2, pageSteps/2)
	page, items, _, err := ch.lines(ps, lo, hi)
	if err != nil {
		return nil, err
	}
	tasks, err := e.tasksNamed(c, page, items)
	if err != nil {
		return nil, err
	}
	slices.Reverse(page) // newest first
	var message any
	for _, m := range page {
		if m.(map[string]any)["id"] == found.request {
			message = m
			break
		}
	}
	return map[string]any{"agent": chatAgent, "message": message, "messages": page, "more_older": lo > 0, "more_newer": hi < len(ps.at)-1,
		"transcript": items, "tasks": tasks}, nil
}

func (e *Env) chatSearch(c *rpc.Conn, params map[string]any) (any, error) {
	query_, ok := params["query"].(string)
	if !ok || strings.TrimSpace(query_) == "" {
		return nil, rpc.BadParam("query is text and not empty", "query")
	}
	limit, err := limitOr(params, searchMax, searchDefault)
	if err != nil {
		return nil, err
	}
	agent, err := e.chatAgent(params, false)
	if err != nil {
		return nil, err
	}
	own, viewer := isAgent(c), requestref.Viewer(c)
	if own {
		// An agent searches its own messages only, every one it sent or received, each found in the chat that lists it.
		me := c.Caller.Key
		if agent != "" && agent != me {
			return nil, rpc.Refused("an agent searches only its own messages", "role", "leave out agent")
		}
		agent = me
	} else if agent != "" {
		if agent, err = e.viewSeat(c, agent); err != nil {
			return nil, err
		}
	}
	with, err := optStr(params, "with")
	if err != nil {
		return nil, err
	}
	since, err := optTime(params, "since")
	if err != nil {
		return nil, err
	}
	like := sqltext.LikeContains(strings.TrimSpace(query_))
	var where sqltext.SQL
	scopeArgs := []any{}
	switch {
	case own: // what its chat lists, and another agent's word to it, which the sender's chat lists
		where, scopeArgs = chatLists(agent, agent)
		where = "(" + where + " OR (target = ? AND requester NOT IN " + personKeys + " AND requester NOT IN ('" + actor.Sys + "', '" +
			actor.Schedule + "') AND " + reachedSQL + " AND NOT " + db.Digested("") + " AND id NOT IN (" + db.ForwardedSQL + ")))"
		scopeArgs = append(scopeArgs, agent)
	case agent != "":
		where, scopeArgs = chatLists(agent, viewer)
	default: // the board's own words are in no chat, and another person's chat with an agent is in none a person reads
		where = "requester NOT IN ('" + actor.Sys + "', '" + actor.Gate + "') AND (" + reachedSQL + " OR " + openedTask + ")"
		if actor.IsPerson(viewer) {
			where += " AND NOT " + requestref.OthersChatSQL
			scopeArgs = append(scopeArgs, viewer)
		}
	}
	switch {
	case with != nil && agent != "":
		where += " AND ((requester = ? AND target = ?) OR (requester = ? AND target = ?))"
		scopeArgs = append(scopeArgs, agent, *with, *with, agent)
	case with != nil:
		where += " AND (requester = ? OR target = ?)"
		scopeArgs = append(scopeArgs, *with, *with)
	}
	if since != nil {
		where += " AND ts >= ?"
		scopeArgs = append(scopeArgs, *since)
	}
	hits, err := query(e.DB, "SELECT id FROM requests WHERE "+where+
		` AND body LIKE ? ESCAPE '\' `+
		"ORDER BY id DESC LIMIT ?", append(scopeArgs, like, limit)...)
	if err != nil {
		return nil, err
	}
	ch := &chat{e: e, agent: isAgent(c), viewer: viewer}
	var rows []row
	var agents []string
	for _, h := range hits {
		r, err := queryOne(e.DB, "SELECT requester, target FROM requests WHERE id = ?", h.i("id"))
		if err != nil {
			return nil, err
		}
		chatAgent := agent
		if chatAgent == "" {
			chatAgent = ownerOfChat(r)
		}
		if chatAgent == "" {
			continue
		}
		found, err := e.locateMessage(h.i("id"), chatAgent, viewer)
		if err != nil {
			return nil, err
		}
		if found.kind == "alone" {
			continue
		}
		full, err := queryOne(e.DB, requestSelect+" WHERE id = ?", h.i("id"))
		if err != nil {
			return nil, err
		}
		if full == nil {
			continue
		}
		rows = append(rows, full)
		agents = append(agents, found.agent)
	}
	out, err := ch.messagesOf(rows)
	if err != nil {
		return nil, err
	}
	for i, m := range out {
		m.(map[string]any)["agent"] = agents[i]
	}
	return map[string]any{"messages": out}, nil
}

// ---------------------------------------------------------------- transcript

func itemID(at int64, source int64, n int64) int64 { return transcript.ItemID(at, source, n) }

var transcriptEvents = map[string]string{"task_new": "opened", "task_request": "opened", "task_begin": "changed", "task_start": "changed", "edit_task": "changed",
	"task_handoff": "changed", "queue_task": "changed", "draft_task": "changed", "reopen_task": "changed", "release_task": "changed",
	"merge_task": "changed", "mark_task_done": "done", "discard_task": "withdrawn", "close_task": "withdrawn", "task_unblocked": "unblocked"}

// batchKind is a batch discard's one event: the task_batch card, apart from transcriptEvents since it names no one task.
const batchKind = "discard_batch"

// promptItemOf is a prompt block as a transcript item. A closed one carries how it ended: the label prompt.answer kept on the block (at
// answered_at), or the one the daemon wrote when it closed it (at gone_at).
func promptItemOf(agent string, b row) map[string]any {
	item := map[string]any{"id": itemID(b.i("first_seen"), itemPrompt, b.i("id")), "at": ts(b["first_seen"]), "kind": "prompt",
		"prompt": promptOf(agent, b), "open": !b.set("gone_at")}
	if b.str("answer_label") != "" {
		at := b["answered_at"]
		if !b.set("answered_at") {
			at = b["gone_at"]
		}
		answer := map[string]any{"label": b.str("answer_label"), "by": b.str("answer_by"), "at": ts(at)}
		if b.str("answer_note") != "" {
			answer["note"] = b.str("answer_note")
		}
		item["answer"] = answer
	}
	return item
}

// commentBodySQL is, on an events row, the text of the comment its payload names (comment_body).
const commentBodySQL = "(SELECT body FROM task_comments WHERE id = json_extract(payload, '$.comment')) AS comment_body"

// commentCardOf is an event as a task_comment item and the agent whose chat shows it; false for an event that is none. A turn put on the
// founder is in the chat of the agent below it, the founder's comment that gives it back in the chat of the agent it returns to, a comment to the
// founder in its author's chat. The text is the comment's as it reads now.
func commentCardOf(ev row) (item map[string]any, agent string, ok bool) {
	p := decodeObject(ev.str("payload"))
	tid, isInt := rpc.AsInt(p["task_id"])
	comment, _ := rpc.AsInt(p["comment"])
	var kind, words string
	switch ev.str("kind") {
	case "task_turn_push", "task_turn_ask": // a push names who it puts on in to, a reask in agent
		if !actor.IsPerson(text(p["to"])) && !actor.IsPerson(text(p["agent"])) {
			return nil, "", false
		}
		// A turn put with a comment to the founder is that comment's line already: drawing it again would swap the line under the reader.
		if comment != 0 && !actor.IsPerson(ev.str("agent")) && db.ToPerson(ev.str("comment_body")) {
			return nil, "", false
		}
		kind, agent, words = "turn", ev.str("agent"), text(p["ask"])
	case "task_turn_pop":
		if !actor.IsPerson(ev.str("agent")) || comment == 0 || text(p["to"]) == "" || actor.IsPerson(text(p["to"])) {
			return nil, "", false
		}
		kind, agent = "answer", text(p["to"])
	case "comment_add":
		if actor.IsPerson(ev.str("agent")) || !db.ToPerson(text(p["now"])) {
			return nil, "", false
		}
		kind, agent, words = "note", ev.str("agent"), text(p["now"])
	default:
		return nil, "", false
	}
	if !isInt {
		return nil, "", false
	}
	return commentItem(ev, tid, comment, kind, words), agent, true
}

// commentItem is the task_comment item of event ev on task tid: comment 0 is none; words are its text when the comment is gone.
func commentItem(ev row, tid, comment int64, kind, words string) map[string]any {
	if ev.set("comment_body") {
		words = ev.str("comment_body")
	}
	var commentID any
	if comment != 0 {
		commentID = comment
	}
	return map[string]any{"id": itemID(ev.i("ts"), itemTask, ev.i("id")), "at": ts(ev["ts"]), "kind": "task_comment",
		"task_comment": map[string]any{"task": tid, "comment": commentID, "kind": kind, "who": ev.str("agent"), "text": textsafe.Text(words)}}
}

// taskItemOf is one task event of the events table as a transcript item; false when the chat does not show it. A
// batch discard is one task_batch item naming no one task, shown in its author's chat.
func taskItemOf(ev row) (item map[string]any, ok bool) {
	event, known := transcriptEvents[ev.str("kind")]
	p := decodeObject(ev.str("payload"))
	if ev.str("kind") == batchKind {
		var tasks []any
		list, _ := p["tasks"].([]any)
		for _, x := range list {
			t, _ := x.(map[string]any)
			tid, _ := rpc.AsInt(t["task_id"])
			tasks = append(tasks, map[string]any{"task": tid, "title": text(t["title"]), "reason": text(t["reason"])})
		}
		return map[string]any{"id": itemID(ev.i("ts"), itemTask, ev.i("id")), "at": ts(ev["ts"]), "kind": "task_batch",
			"task_batch": map[string]any{"batch": text(p["batch"]), "who": ev.str("agent"), "tasks": tasks}}, true
	}
	tid, isInt := rpc.AsInt(p["task_id"])
	if !known || !isInt {
		return nil, false
	}
	return taskEventItem(ev, event, tid, p), true
}

// taskEventItem is the task_event item of event ev, with payload p, on task tid.
func taskEventItem(ev row, event string, tid int64, p map[string]any) map[string]any {
	var evidence any
	if event == "done" {
		evidence = p["done"]
	} else if event == "withdrawn" {
		evidence = p["reason"]
	}
	body := map[string]any{"event": event, "task": tid, "request": p["request_id"], "evidence": evidence, "who": ev.str("agent")}
	if change := changeOf(ev.str("kind"), p); change != "" {
		body["change"] = change
	}
	if event == "unblocked" {
		body["closed_task"], _ = rpc.AsInt(p["closed_task"])
	}
	return map[string]any{"id": itemID(ev.i("ts"), itemTask, ev.i("id")), "at": ts(ev["ts"]), "kind": "task_event", "task_event": body}
}

// inBatchCard is whether a task event is already on the batch card agent's chat shows: a discard of a batch agent made.
func inBatchCard(ev row, agent string) bool {
	return ev.str("kind") == "discard_task" && ev.str("agent") == agent && text(decodeObject(ev.str("payload"))["batch"]) != ""
}

// changeOf is what a "changed" event changed, in the words a transcript item gives it: an edit's fields, "handed to X". "" for an event that says
// no more than its event word does.
func changeOf(kind string, p map[string]any) string {
	switch kind {
	case "edit_task":
		return strings.Join(editNotes(p), ", ")
	case "task_handoff":
		return "handed to " + jsonStr(p["to"])
	}
	return ""
}

// chatTranscript is chat.transcript: what seat did for one task, the newest limit items of its latest hire for it.
func (e *Env) chatTranscript(c *rpc.Conn, params map[string]any) (any, error) {
	limit, err := limitOr(params, maxLimit, defaultLimit)
	if err != nil {
		return nil, err
	}
	const agentRequired = true
	seat, err := e.chatAgent(params, agentRequired)
	if err != nil {
		return nil, err
	}
	if seat, err = e.viewSeat(c, seat); err != nil {
		return nil, err
	}
	task, err := rangedInt(params, "task", 1, 0)
	if err != nil {
		return nil, err
	}
	if task == nil {
		return nil, rpc.BadParam("task is required", "task")
	}
	from, to, err := e.hireSpan(seat, *task)
	if err != nil {
		return nil, err
	}
	working, err := e.working(seat)
	if err != nil {
		return nil, err
	}
	items, err := e.stepsIn(seat, from, to, working["turn_running"] == true, limit)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(items, func(a, b map[string]any) int { return cmp.Compare(a["id"].(int64), b["id"].(int64)) })
	return map[string]any{"items": anySlice(items[max(0, len(items)-limit):]), "working": working}, nil
}

// hireSpan is seat's latest hire for task tid, from its second up to, not in, the one after it left, or no end while it is at work. A seat
// never hired for it is not_found (what: task).
func (e *Env) hireSpan(seat string, tid int64) (from, to int64, err error) {
	var id int64
	err = e.DB.QueryRow("SELECT id, ts FROM events WHERE kind = ? AND "+eventTask+" = ? AND json_extract(payload, '$.seat') = ? ORDER BY id DESC LIMIT 1",
		temps.HiredEvent, tid, seat).Scan(&id, &from)
	if errors.Is(err, sql.ErrNoRows) {
		nf := rpc.NotFoundError(fmt.Sprintf("%s was never hired for T%d", addr.Ref(seat), tid))
		nf.Data = map[string]any{"what": "task", "name": fmt.Sprint(tid)}
		return 0, 0, nf
	}
	if err != nil {
		return 0, 0, err
	}
	var left sql.NullInt64
	if err := e.DB.QueryRow("SELECT MIN(ts) FROM events WHERE kind = ? AND "+eventTask+" = ? AND json_extract(payload, '$.seat') = ? AND id > ?",
		temps.LeftEvent, tid, seat, id).Scan(&left); err != nil {
		return 0, 0, err
	}
	if left.Valid {
		return from, left.Int64 + 1, nil
	}
	return from, math.MaxInt64, nil
}

// working is the spec's Working: whether the agent's turn is running, and the line that says why it is held up.
func (e *Env) working(agent string) (map[string]any, error) {
	stored, err := e.storedViews()
	if err != nil {
		return nil, err
	}
	raw, err := e.viewOf(agent, stored, nil)
	if err != nil {
		return nil, err
	}
	return workingFrom(decodeObject(string(raw))), nil
}

// workingFrom is an agent's view as the spec's Working.
func workingFrom(view map[string]any) map[string]any {
	var line any
	if truthy(view["state_detail"]) {
		line = view["state_detail"]
	}
	st, _ := view["status"].(map[string]any)
	turn := strings.EqualFold(setText(view["state"]), "running") && setText(st["reason"]) != "background" // at its prompt: no turn to stop
	return map[string]any{"turn_running": turn, "line": line, "since": view["state_since"]}
}
