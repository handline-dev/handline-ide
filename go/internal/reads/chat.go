package reads

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/temps"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/requestref"
)

// chat.messages, chat.transcript, chat.locate and chat.search: the requests between the founder and an agent (or all of an agent's), as pages.

const (
	chatPage      = 10
	searchDefault = 20
	searchMax     = 100
	perSource     = 500
	itemPrompt    = 1
	itemTask      = 2
)

// neverReached are the states of a request that was never delivered: withdrawn, replaced, denied.
const neverReached = "('denied', 'withdrawn', 'replaced')"

const reachedSQL = "state NOT IN " + neverReached

// NeverReached is whether a request in state was never delivered (neverReached).
func NeverReached(state any) bool {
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
	"delivered_at, typed_at, landed_at, parent_id, quote, kind, " +
	"(SELECT group_concat(task_id) FROM task_requests WHERE request_id = requests.id) AS tasks, " +
	"(SELECT t.title FROM tasks t JOIN task_requests q ON q.task_id = t.id WHERE q.request_id = requests.id ORDER BY t.id LIMIT 1) AS task_title, " +
	"(SELECT MIN(task_id) FROM task_requests WHERE request_id = requests.id) AS task_id FROM requests"

// chat is what one call reads with: the database and the task board, loaded when a task delivery needs it.
type chat struct {
	e      *Env
	b      *board
	loads  int    // how many times a board was loaded
	pass   bool   // b is the whole board, loaded once and kept for a pass of the chat watcher; else each page loads its own tasks' part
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
func chatLists(agent, viewer string) (string, []any) {
	other := "requester NOT IN " + personKeys + " AND requester NOT IN ('" + actor.Sys + "', '" + actor.Schedule + "')"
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

// ChatLists is whether agent's chat lists request id for viewer (chatLists): a live event goes to the chats that list it.
func (e *Env) ChatLists(id int64, agent, viewer string) (bool, error) {
	where, args := chatLists(agent, viewer)
	var n int
	err := e.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE id = ? AND "+where, append([]any{id}, args...)...).Scan(&n)
	return n > 0, err
}

// withTaskState adds the live state of the task a task delivery carries (the only row drawn as a card), read for all rows at once.
func (c *chat) withTaskState(rs []row) ([]row, error) {
	var ids []int64
	for _, r := range rs {
		r["task_state"] = nil
		if r["task_id"] != nil && r.str("kind") == "task" {
			ids = append(ids, r.i("task_id"))
		}
	}
	if len(ids) == 0 {
		return rs, nil
	}
	ts, err := query(c.e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE id IN ("+placeholders(len(ids))+")", anySlice(ids)...)
	if err != nil {
		return nil, err
	}
	b := c.b
	if b == nil {
		c.loads++
		scope := ids
		if c.pass {
			scope = nil
		}
		if b, err = c.e.loadBoardOf(scope); err != nil {
			return nil, err
		}
		if c.pass {
			c.b = b
		}
	}
	state := map[int64]any{}
	for _, t := range ts {
		state[t.i("id")] = b.state(t)
	}
	for _, r := range rs {
		if r["task_id"] != nil && r.str("kind") == "task" {
			r["task_state"] = state[r.i("task_id")]
		}
	}
	return rs, nil
}

func (c *chat) requestRow(id int64) (row, error) {
	rs, err := query(c.e.DB, requestSelect+" WHERE id = ?", id)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	out, err := c.withTaskState(rs)
	return out[0], err
}

// page is a chat's requests, oldest first, and whether older ones remain; since reads from that id on.
func (c *chat) page(agent string, before, since *int64, limit int) ([]row, bool, error) {
	where, args := chatLists(agent, c.viewer)
	q := requestSelect + " WHERE " + where
	if since != nil {
		rs, err := query(c.e.DB, q+" AND id >= ? ORDER BY id", append(args, *since)...)
		if err != nil {
			return nil, false, err
		}
		rs, err = c.withTaskState(rs)
		return rs, false, err
	}
	if before != nil {
		q += " AND id < ?"
		args = append(args, *before)
	}
	rs, err := query(c.e.DB, q+" ORDER BY id DESC LIMIT ?", append(args, limit+1)...)
	if err != nil {
		return nil, false, err
	}
	more := len(rs) > limit
	if more {
		rs = rs[:limit]
	}
	for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
		rs[i], rs[j] = rs[j], rs[i]
	}
	rs, err = c.withTaskState(rs)
	return rs, more, err
}

// after is the limit requests just newer than id, oldest first, and whether newer ones remain.
func (c *chat) after(agent string, id int64, limit int) ([]row, bool, error) {
	where, args := chatLists(agent, c.viewer)
	rs, err := query(c.e.DB, requestSelect+" WHERE "+where+
		" AND id > ? ORDER BY id LIMIT ?", append(args, id, limit+1)...)
	if err != nil {
		return nil, false, err
	}
	more := len(rs) > limit
	if more {
		rs = rs[:limit]
	}
	rs, err = c.withTaskState(rs)
	return rs, more, err
}

func landingOf(r row) string {
	if NeverReached(r.str("state")) {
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
	if !op.set("state") || state == "withdrawn" {
		return nil, landing
	}
	var kept struct {
		UUID string `json:"uuid"`
	}
	json.Unmarshal([]byte(op.str("result_json")), &kept)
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
	if refs := f.kept.Refs[r.i("id")]; len(refs) > 0 {
		paths := make([]string, len(refs))
		for i, ref := range refs {
			paths[i] = ref.Path
		}
		m["refs"] = paths
	}
	if parts := images.PartsWith(sent, r.str("body"), c.agent); parts != nil {
		m["parts"] = parts
	}
	return m
}

// replyItemOf is a reply as a transcript item, with the runs of its command blocks when it has any.
func replyItemOf(t transcript.Reply, runs []cmdruns.Run) map[string]any {
	item := map[string]any{"id": t.ID, "at": ts(t.At), "kind": "reply", "text": t.Text}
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
		out = append(out, m)
	}
	return out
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
		return "", badParam("agent is an agent's name", "agent")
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
		return nil, badParam(msg, key)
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

type chatQuery struct {
	before, since *int64
	limit         int
}

func readChatQuery(params map[string]any, def int) (chatQuery, error) {
	var q chatQuery
	var err error
	if q.before, err = rangedInt(params, "before", 0, 0); err != nil {
		return q, err
	}
	if q.since, err = rangedInt(params, "since", 0, 0); err != nil {
		return q, err
	}
	if q.limit, err = limitOr(params, maxLimit, def); err != nil {
		return q, err
	}
	if q.before != nil && q.since != nil {
		return q, badParam("before and since are one or the other", "since")
	}
	return q, nil
}

func (e *Env) chatMessages(c *rpc.Conn, params map[string]any) (any, error) {
	q, err := readChatQuery(params, defaultLimit)
	if err != nil {
		return nil, err
	}
	agent, err := e.chatAgent(params, true)
	if err != nil {
		return nil, err
	}
	if agent, err = e.viewSeat(c, agent); err != nil {
		return nil, err
	}
	ch := &chat{e: e, agent: isAgent(c), viewer: requestref.Viewer(c)}
	var rs []row
	var more bool
	if q.since != nil {
		rs, more, err = ch.after(agent, *q.since, q.limit)
	} else {
		rs, more, err = ch.page(agent, q.before, nil, q.limit)
	}
	if err != nil {
		return nil, err
	}
	for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
		rs[i], rs[j] = rs[j], rs[i]
	}
	msgs, err := ch.messagesOf(rs)
	if err != nil {
		return nil, err
	}
	return map[string]any{"messages": msgs, "more": more}, nil
}

// What a task event moves a task to; doing is not stored, so the two events that put a task in its owner's hands stand for it. accept_task
// and reject_task are from when a done waited on an accept: they read as the done and the requeue they were.
var stateAfter = map[string]string{"draft_task": "draft", "queue_task": "queued", "task_begin": "doing", "task_start": "doing",
	"mark_task_done": "done", "close_task": "closed", "discard_task": "discarded", "reopen_task": "queued",
	"accept_task": "done", "reject_task": "queued"}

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

func placeholders(n int) string { return strings.TrimSuffix(strings.Repeat("?,", n), ",") }

func anySlice[T any](xs []T) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

// when is where a request sits in the chat: where its agent read it, else when it was made.
func when(r row) int64 {
	if n := r.i("landed_at"); n != 0 {
		return n
	}
	return r.i("ts")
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
func chatStarts(db *sql.DB, where string, args ...any) ([]row, error) {
	return query(db, "SELECT id, agent, ts, session_id, cause, resumed, changed, changed_lines, text FROM session_starts WHERE (resumed = 0 OR cause IN ('restart', 'settings_applied', 'move') OR changed != '') AND "+where+" ORDER BY id", args...)
}

// sessionFields are what a chat says of a session start. A resume's line offers no handoff: it is the same conversation, not one started
// from the note. It says instead what the agent wrote in the record its close took (handoff_note), null for nothing.
func sessionFields(s row) map[string]any {
	resumed, text := s.i("resumed") != 0, s.str("text")
	m := map[string]any{"cause": s.str("cause"), "handoff": nil, "resumed": resumed, "changed": s.str("changed")}
	if !resumed && text != "" {
		m["handoff"] = text
	}
	if resumed {
		var note any
		if n := handoff.NoteOf(text); n != "" {
			note = n
		}
		m["handoff_note"] = note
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
		listed, err := e.ChatLists(req, n, viewer)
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
	limit, err := limitOr(params, maxLimit, defaultLimit)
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
	back0 := found.request + 1
	back, older, err := ch.page(chatAgent, &back0, nil, limit/2+1)
	if err != nil {
		return nil, err
	}
	ahead, newer, err := ch.after(chatAgent, found.request, limit-len(back))
	if err != nil {
		return nil, err
	}
	all := append(append([]row{}, back...), ahead...)
	for i, j := 0, len(all)-1; i < j; i, j = i+1, j-1 {
		all[i], all[j] = all[j], all[i]
	}
	page, err := ch.messagesOf(all)
	if err != nil {
		return nil, err
	}
	var message any
	for _, m := range page {
		if m.(map[string]any)["id"] == found.request {
			message = m
			break
		}
	}
	// The transcript of the same stretch of time, so the client draws the window with no second call: from the second of the oldest message
	// to the end of that of the newest, or on to now when nothing is newer.
	from, to := all[len(all)-1].i("ts")*1_000_000, int64(0)
	if newer {
		to = (all[0].i("ts") + 1) * 1_000_000
	}
	items, cutOlder, cutNewer := []any{}, false, false
	var refused *rpc.Error
	switch err := requestref.SessionRefusal(e.DB, ch.viewer, chatAgent); {
	case errors.As(err, &refused): // another person's: the messages without the transcript
	case err != nil:
		return nil, err
	default:
		if items, cutOlder, cutNewer, err = e.transcriptSpan(chatAgent, from, to, r.i("ts")*1_000_000); err != nil {
			return nil, err
		}
	}
	return map[string]any{"agent": chatAgent, "message": message, "messages": page, "more_older": older, "more_newer": newer,
		"transcript": items, "transcript_more_older": cutOlder, "transcript_more_newer": cutNewer}, nil
}

// transcriptSpan are agent's transcript items with ids from from up to to (0: no end), oldest first: up to maxLimit, kept around at.
// cutOlder and cutNewer are whether the span has more at that end, for chat.transcript before and since to go on from.
func (e *Env) transcriptSpan(agent string, from, to, at int64) (items []any, cutOlder, cutNewer bool, err error) {
	// The tool calls are read from at both ways, a page each; where a page is full, what lies past its last call is not read, so the span
	// ends there and says it was cut.
	older, err := transcript.Tools(e.DB, agent, transcript.ToolWindow{Before: at, Limit: maxLimit + 1})
	if err != nil {
		return nil, false, false, err
	}
	newer, err := transcript.Tools(e.DB, agent, transcript.ToolWindow{Since: at, Limit: maxLimit + 1})
	if err != nil {
		return nil, false, false, err
	}
	if len(older) > maxLimit && older[0].ID > from {
		from, cutOlder = older[0].ID, true
	}
	if len(newer) > maxLimit && (to == 0 || newer[len(newer)-1].ID < to) {
		to, cutNewer = newer[len(newer)-1].ID+1, true
	}
	all, err := e.transcriptItems(agent, append(older, newer...))
	if err != nil {
		return nil, false, false, err
	}
	var span []map[string]any
	for _, it := range all {
		if id := it["id"].(int64); id >= from && (to == 0 || id < to) {
			span = append(span, it)
		}
	}
	if len(span) > maxLimit {
		mid := sort.Search(len(span), func(i int) bool { return span[i]["id"].(int64) >= at })
		lo := max(0, min(mid-maxLimit/2, len(span)-maxLimit))
		cutOlder, cutNewer = cutOlder || lo > 0, cutNewer || lo+maxLimit < len(span)
		span = span[lo : lo+maxLimit]
	}
	items = make([]any, len(span))
	for i, it := range span {
		items[i] = it
	}
	return items, cutOlder, cutNewer, nil
}

func (e *Env) chatSearch(c *rpc.Conn, params map[string]any) (any, error) {
	query_, ok := params["query"].(string)
	if !ok || strings.TrimSpace(query_) == "" {
		return nil, badParam("query is text and not empty", "query")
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
	like := likeOf(strings.TrimSpace(query_))
	where, scopeArgs := "1 = 1", []any{}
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
	if rows, err = ch.withTaskState(rows); err != nil {
		return nil, err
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

var transcriptEvents = map[string]string{"task_new": "opened", "task_begin": "changed", "task_start": "changed", "edit_task": "changed",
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

// commentCardKinds are the events a task_comment item is read from: a turn put on the founder or asked again, the founder's comment that
// gave it back, a comment to the founder.
var commentCardKinds = []string{"comment_add", "task_turn_ask", "task_turn_pop", "task_turn_push"}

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
	if ev.set("comment_body") {
		words = ev.str("comment_body")
	}
	var commentID any
	if comment != 0 {
		commentID = comment
	}
	return map[string]any{"id": itemID(ev.i("ts"), itemTask, ev.i("id")), "at": ts(ev["ts"]), "kind": "task_comment",
		"task_comment": map[string]any{"task": tid, "comment": commentID, "kind": kind, "who": ev.str("agent"), "text": textsafe.Text(words)}}, agent, true
}

// taskItemOf is one task event of the events table as a transcript item and the task it names; false when the chat does not show it. A
// batch discard is one task_batch item naming no one task, shown in its author's chat.
func taskItemOf(ev row) (item map[string]any, task int64, ok bool) {
	event, known := transcriptEvents[ev.str("kind")]
	p := decodeObject(ev.str("payload"))
	id := itemID(ev.i("ts"), itemTask, ev.i("id"))
	if ev.str("kind") == batchKind {
		var tasks []any
		list, _ := p["tasks"].([]any)
		for _, x := range list {
			t, _ := x.(map[string]any)
			tid, _ := rpc.AsInt(t["task_id"])
			tasks = append(tasks, map[string]any{"task": tid, "title": text(t["title"]), "reason": text(t["reason"])})
		}
		return map[string]any{"id": id, "at": ts(ev["ts"]), "kind": "task_batch",
			"task_batch": map[string]any{"batch": text(p["batch"]), "who": ev.str("agent"), "tasks": tasks}}, 0, true
	}
	tid, isInt := rpc.AsInt(p["task_id"])
	if !known || !isInt {
		return nil, 0, false
	}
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
	return map[string]any{"id": id, "at": ts(ev["ts"]), "kind": "task_event", "task_event": body}, tid, true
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

// transcriptItems are agent's transcript items, oldest first: its replies, the tool calls given, its prompt cards, its session starts
// and its tasks' events, each source up to perSource of its newest.
func (e *Env) transcriptItems(agent string, tools []transcript.Tool) ([]map[string]any, error) {
	var items []map[string]any
	// A structured session's text blocks are its replies: each is a transcript event, and the event holds this item's id.
	texts, err := transcript.Replies(e.DB, agent, perSource)
	if err != nil {
		return nil, err
	}
	runs, err := cmdruns.Replies(e.DB)
	if err != nil {
		return nil, err
	}
	for _, t := range texts {
		items = append(items, replyItemOf(t, runs[t.ID]))
	}
	steps, err := e.toolItems(agent, tools, nil)
	if err != nil {
		return nil, err
	}
	items = append(items, steps...)
	blocks, err := query(e.DB, "SELECT * FROM prompt_blocks WHERE agent = ? ORDER BY id DESC LIMIT ?", agent, perSource)
	if err != nil {
		return nil, err
	}
	for _, b := range blocks {
		item := promptItemOf(agent, b)
		if item["prompt"], err = e.promptFor(item["prompt"].(map[string]any)); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	starts, err := chatStarts(e.DB, "agent = ?", agent)
	if err != nil {
		return nil, err
	}
	for _, s := range starts {
		if item, ok := sessionItemOf(s); ok {
			items = append(items, item)
		}
	}
	kinds := taskCardKinds()
	// Parts joined by UNION, not one OR, so each is read from an index instead of every task event's payload: the task cards, the batch
	// cards, the comment cards this agent wrote and the founder's answers that return a turn to it.
	evs, err := query(e.DB, "SELECT id, ts, agent, kind, payload, "+commentBodySQL+" FROM events WHERE id IN (SELECT id FROM events WHERE kind IN ("+
		placeholders(len(kinds))+") AND "+eventTask+" IN (SELECT id FROM tasks WHERE "+db.ActingSQL("tasks")+" = ?) UNION ALL SELECT id FROM events WHERE kind = '"+
		batchKind+"' AND agent = ? UNION ALL SELECT id FROM events WHERE kind IN ('task_turn_push', 'task_turn_ask', 'comment_add') AND agent = ? "+
		"AND (kind != 'comment_add' OR json_extract(payload, '$.now') LIKE '%<@p%') UNION ALL SELECT id FROM events WHERE kind = 'task_turn_pop' "+
		"AND "+actor.PersonSQL("agent")+" AND json_extract(payload, '$.to') = ? UNION ALL SELECT id FROM events WHERE kind IN ("+
		placeholders(len(ownKinds))+") AND agent = ?)"+
		" ORDER BY id DESC LIMIT ?", append(append(append(anySlice(kinds), agent, agent, agent, agent), anySlice(ownKinds)...), agent, perSource)...)
	if err != nil {
		return nil, err
	}
	for _, ev := range evs {
		if item, ok := ownItemOf(ev); ok {
			items = append(items, item)
			continue
		}
		if item, of, ok := commentCardOf(ev); ok {
			if of == agent {
				items = append(items, item)
			}
			continue
		}
		if inBatchCard(ev, agent) {
			continue
		}
		if item, _, ok := taskItemOf(ev); ok {
			items = append(items, item)
		}
	}
	sort.SliceStable(items, func(i, j int) bool { return items[i]["id"].(int64) < items[j]["id"].(int64) })
	return items, nil
}

func (e *Env) chatTranscript(c *rpc.Conn, params map[string]any) (any, error) {
	before, err := rangedInt(params, "before", 0, 0)
	if err != nil {
		return nil, err
	}
	since, err := rangedInt(params, "since", 0, 0)
	if err != nil {
		return nil, err
	}
	limit, err := limitOr(params, maxLimit, defaultLimit)
	if err != nil {
		return nil, err
	}
	if before != nil && since != nil {
		return nil, badParam("before and since are one or the other", "since")
	}
	agent, err := e.chatAgent(params, true)
	if err != nil {
		return nil, err
	}
	if agent, err = e.viewSeat(c, agent); err != nil {
		return nil, err
	}
	task, err := rangedInt(params, "task", 1, 0)
	if err != nil {
		return nil, err
	}
	var lo, hi int64 // with task: the ids of the seat's hire for it, from its start to its end (hi 0 while it runs)
	if task != nil {
		if lo, hi, err = e.hireSpan(agent, *task); err != nil {
			return nil, err
		}
		if hi != 0 && (before == nil && since == nil || before != nil && *before > hi) {
			before = &hi
		}
		if since != nil && *since < lo {
			since = &lo
		}
	}
	window := transcript.ToolWindow{Limit: limit + 1} // what a before page keeps, and one more to say there is more
	if since != nil {
		window.Since, window.Limit = *since, maxLimit+1 // a since page keeps up to maxLimit of every source, whatever limit says
	} else if before != nil {
		window.Before = *before
	}
	tools, err := transcript.Tools(e.DB, agent, window)
	if err != nil {
		return nil, err
	}
	items, err := e.transcriptItems(agent, tools)
	if err != nil {
		return nil, err
	}
	more := false
	if since != nil { // from the second since is in: a source that wrote later in it has an id below it
		floor := *since / 1_000_000 * 1_000_000
		var kept []map[string]any
		for _, it := range items {
			if it["id"].(int64) >= floor {
				kept = append(kept, it)
			}
		}
		if len(kept) > maxLimit {
			kept = kept[:maxLimit]
		}
		items = kept
	} else {
		var kept []map[string]any
		for _, it := range items {
			if before == nil || it["id"].(int64) < *before {
				kept = append(kept, it)
			}
		}
		if more = len(kept) > limit; more {
			kept = kept[len(kept)-limit:]
		}
		items = kept
	}
	if items, err = e.withBashItems(agent, items, before, since, more); err != nil {
		return nil, err
	}
	if task != nil {
		var kept []map[string]any
		for _, it := range items {
			switch id := it["id"].(int64); {
			case id < lo:
				more = false // the page reached the hire's start
			case hi == 0 || id < hi:
				kept = append(kept, it)
			}
		}
		items = kept
	}
	working, err := e.working(agent)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(items))
	for i, it := range items {
		out[i] = it
	}
	return map[string]any{"items": out, "more": more, "working": working}, nil
}

// hireSpan is the item ids of seat's latest hire for task tid: from the second it was hired to the end of the second it left, hi 0
// while it is at work. A seat never hired for it is not_found (what: task).
func (e *Env) hireSpan(seat string, tid int64) (lo, hi int64, err error) {
	var id, at int64
	err = e.DB.QueryRow("SELECT id, ts FROM events WHERE kind = ? AND "+eventTask+" = ? AND json_extract(payload, '$.seat') = ? ORDER BY id DESC LIMIT 1",
		temps.HiredEvent, tid, seat).Scan(&id, &at)
	if errors.Is(err, sql.ErrNoRows) {
		nf := rpc.NotFoundError(fmt.Sprintf("%s was never hired for T%d", seat, tid))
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
	lo = at * 1_000_000
	if left.Valid {
		hi = (left.Int64 + 1) * 1_000_000
	}
	return lo, hi, nil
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
