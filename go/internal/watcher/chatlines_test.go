package watcher

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// lineRig is an open chat of bob's and one of ann's: what each read when it opened, and the events told since put on it.
type lineRig struct {
	*bashRig
	srv      *rpc.Server
	lines    *ChatLines
	bob, ann string
	open     map[string]*openChat
	cursor   int64
	told     int    // the chat.line and chat.line_removed events so far
	last     string // the newest one's data
}

type openChat struct {
	lines map[string]json.RawMessage // by kind and id
	tasks map[string]json.RawMessage
	fresh map[string]bool // the tasks whose rows the last look told
}

func newLineRig(t *testing.T) *lineRig {
	t.Helper()
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	storetest.Usage(t, d) // the owner's store, which holds the transcript
	l := &stream.Log{DB: d}
	chat := &chatRig{t, d, l, func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }}
	dir := filepath.Join(teamtest.AccountDir(t, home, "alpha"), ".claude", "projects", "p")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	env := reads.Env{DB: d, Home: home}
	r := &lineRig{bashRig: &bashRig{chat, dir}, srv: rpc.NewServer(nil, "", 0, "local", func(string, ...any) {}),
		lines: &ChatLines{Reads: &env}, open: map[string]*openChat{}}
	reads.Register(r.srv, env)
	teamtest.Seed(t, home, "bob")
	teamtest.Seed(t, home, "ann")
	r.bob, r.ann = teamtest.Key(t, home, "bob"), teamtest.Key(t, home, "ann")
	return r
}

// page is agent's whole chat as chat.page answers it.
func (r *lineRig) page(agent string) *openChat {
	r.t.Helper()
	owner := rpc.Caller{Role: "owner", Kind: "person", Key: "p1", Info: map[string]any{"kind": "person", "key": "p1"}}
	got, err := r.srv.Dispatch(owner, "test", "", "chat.page", map[string]any{"agent": agent, "limit": json.Number("200")})
	if err != nil {
		r.t.Fatal(err)
	}
	var page struct {
		Messages, Items, Tasks []json.RawMessage
		More                   bool
	}
	if err := json.Unmarshal([]byte(encoded(got)), &page); err != nil || page.More {
		r.t.Fatal("not the whole chat", err)
	}
	c := &openChat{map[string]json.RawMessage{}, map[string]json.RawMessage{}, map[string]bool{}}
	for _, m := range page.Messages {
		c.lines["message "+idOf(m)] = m
	}
	for _, i := range page.Items {
		c.lines["item "+idOf(i)] = i
	}
	c.name(page.Tasks)
	return c
}

func idOf(line json.RawMessage) string {
	var l struct{ ID json.Number }
	if err := json.Unmarshal(line, &l); err != nil {
		return err.Error()
	}
	return l.ID.String()
}

func (c *openChat) name(tasks []json.RawMessage) {
	for _, t := range tasks {
		c.tasks[idOf(t)], c.fresh[idOf(t)] = t, true
	}
}

// look runs the detector and puts what it told on the open chats, as an app does: each line by its id.
func (r *lineRig) look() {
	r.t.Helper()
	r.lines.at = time.Time{} // past its spacing
	if err := r.lines.Scan(r.d, r.emit); err != nil {
		r.t.Fatal(err)
	}
	for _, c := range r.open {
		clear(c.fresh)
	}
	told, err := r.l.Since(r.cursor, []string{"chat"}, "", 10_000)
	if err != nil {
		r.t.Fatal(err)
	}
	for _, e := range told {
		r.cursor = e.Cursor
		r.told++
		r.last = string(e.Data)
		var d struct {
			Message, Item json.RawMessage
			Tasks         []json.RawMessage
		}
		if err := json.Unmarshal(e.Data, &d); err != nil {
			r.t.Fatal(err)
		}
		kind, line := "message ", d.Message
		if d.Item != nil {
			kind, line = "item ", d.Item
		}
		c := r.open[*e.Agent]
		if c == nil {
			r.t.Fatalf("told to %s, which has no chat open here: %s", *e.Agent, e.Data)
		}
		if e.Type == "chat.line_removed" {
			delete(c.lines, kind+string(line))
			continue
		}
		c.lines[kind+idOf(line)] = line
		c.name(d.Tasks)
	}
}

// same fails unless each open chat holds what its page now answers.
func (r *lineRig) same(after string) {
	r.t.Helper()
	for agent, c := range r.open {
		want := r.page(agent)
		for id, line := range want.lines {
			if !same(line, c.lines[id]) {
				r.t.Errorf("after %s, %s of %s is\n%s\nthe page has\n%s", after, id, agent, c.lines[id], line)
			}
		}
		for id, line := range c.lines {
			if want.lines[id] == nil {
				r.t.Errorf("after %s, %s has %s, which the page has not: %s", after, agent, id, line)
			}
		}
		for id, task := range want.tasks {
			// tasks.list's own topic tells a row that changes with no line
			if c.tasks[id] == nil || c.fresh[id] && !same(task, c.tasks[id]) {
				r.t.Errorf("after %s, task %s is\n%s\nthe page has\n%s", after, id, c.tasks[id], task)
			}
		}
	}
}

func (r *lineRig) request(n db.NewRequest) int64 {
	r.t.Helper()
	id, err := db.AddRequest(r.d, n)
	if err != nil {
		r.t.Fatal(err)
	}
	return id
}

func (r *lineRig) event(agent, kind string, kv ...db.KV) {
	r.t.Helper()
	if _, err := db.AddEvent(r.d, agent, kind, kv...); err != nil {
		r.t.Fatal(err)
	}
}

// step stores rows of agent's transcript, written now.
func (r *lineRig) step(agent string, rows ...transcript.Row) {
	r.t.Helper()
	r.stepAt(agent, time.Now().Unix(), rows...)
}

func (r *lineRig) stepAt(agent string, at int64, rows ...transcript.Row) {
	r.t.Helper()
	if err := transcript.Write(r.d, agent, at, rows); err != nil {
		r.t.Fatal(err)
	}
}

func call(use string, more ...map[string]any) transcript.Row {
	body := map[string]any{"tool_use": map[string]any{"id": use, "tool": "Bash", "input": map[string]any{"command": "make " + use}}}
	for _, m := range more {
		for k, v := range m {
			body[k] = v
		}
	}
	return transcript.Row{Kind: "tool_use", Body: body}
}

func result(use string) transcript.Row {
	return transcript.Row{Kind: "tool_result", Body: map[string]any{"tool_result": map[string]any{"tool_use_id": use, "ok": true, "text": "a\nb"}}}
}

func text(kind, words string) transcript.Row {
	return transcript.Row{Kind: kind, Body: map[string]any{"text": words}}
}

func (r *lineRig) turn(agent, state string) {
	r.t.Helper()
	exec(r.t, r.d, "INSERT INTO agent_view(agent, view, updated) VALUES(?, ?, 1) ON CONFLICT(agent) DO UPDATE SET view = excluded.view", agent, `{"state":"`+state+`"}`)
}

// lineWrite is one kind of write that makes, changes or takes back a line.
type lineWrite struct {
	name  string
	write func()
}

// lineWrites are the writes made in turn to the chats of a lineRig, with the ids later ones use.
type lineWrites struct {
	*lineRig
	now                                                   int64
	old, word, second, soon, brief, asked, comment, reply int64
}

func (w *lineWrites) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *lineWrites) sql(q sqltext.SQL, args ...any) {
	w.t.Helper()
	if strings.HasPrefix(string(q), "UPDATE board_requests") { // a request is in the board's table or in a store: by its id
		if _, err := store.ExecRequests(w.d, sqltext.ReplaceAll(q, "board_requests", "@requests"), args...); err != nil {
			w.t.Fatal(err)
		}
		return
	}
	exec(w.t, w.d, q, args...)
}

func (w *lineWrites) landed(id int64) {
	w.t.Helper()
	w.sql("UPDATE board_requests SET state = 'landed', delivered_at = ?1, typed_at = ?1, landed_at = ?1, state_at = ?1 WHERE id = ?2", time.Now().Unix(), id)
}

func (w *lineWrites) withdrawn(id int64) {
	w.t.Helper()
	w.sql("UPDATE board_requests SET state = 'withdrawn', state_at = ? WHERE id = ?", time.Now().Unix(), id)
}

// later puts a request past the cursor, which takes the requests of its own second again.
func (w *lineWrites) later(id int64) {
	w.t.Helper()
	w.sql("UPDATE board_requests SET state_at = ? WHERE id = ?", w.now-100, id)
}

// messages are the writes of a person's words and the agent's steps beside them.
func (w *lineWrites) messages() []lineWrite {
	return []lineWrite{
		{"a message that waits", func() {
			w.word = w.request(db.NewRequest{Requester: "p1", Target: w.bob, Body: "a <b> & c", Kind: "say"})
		}},
		{"a second one, behind it", func() {
			w.second = w.request(db.NewRequest{Requester: "p1", Target: w.bob, Body: "two", Kind: "say"})
		}},
		{"steps beside the waiting messages", func() {
			w.step(w.bob, call("u1"), text("thinking", "hm"), text("text", "on it"))
		}},
		{"a turn that began", func() { w.turn(w.bob, "running") }},
		{"a result", func() { w.step(w.bob, result("u1")) }},
		{"the second taken back: its lines are the first's", func() { w.withdrawn(w.second) }},
		{"the first landing", func() { w.landed(w.word) }},
		{"a call that never ends", func() { w.step(w.bob, call("u2"), call("u3", map[string]any{"parent": "u2"})) }},
		{"the end of its turn", func() { w.turn(w.bob, "idle"); w.event(w.bob, "Stop") }},
		{"steps of the second a message is sent in, stored before it", func() {
			w.stepAt(w.ann, w.now+50, call("a1"), result("a1"))
			w.look()
			id := w.request(db.NewRequest{Requester: "p1", Target: w.ann, Body: "and you", Kind: "say"})
			w.sql("UPDATE board_requests SET ts = ? WHERE id = ?", w.now+50, id)
		}},
		{"a message put back with its old time", func() {
			id := w.request(db.NewRequest{Requester: "p1", Target: w.bob, Body: "from the old board", Kind: "say", State: "landed"})
			w.sql("UPDATE board_requests SET ts = ?, landed_at = ? WHERE id = ?", w.now-4500, w.now-4500, id)
		}},
		{"an answer", func() {
			w.request(db.NewRequest{Requester: w.bob, Target: "p1", Body: "done", Kind: "say", ParentID: w.word})
		}},
	}
}

// tasks are the writes that tell or change a task.
func (w *lineWrites) tasks() []lineWrite {
	return []lineWrite{
		{"a task given", func() {
			w.brief = w.request(db.NewRequest{Requester: w.bob, Target: w.ann, Body: "two", Kind: "task"})
			w.must(db.LinkRequest(w.d, 2, w.brief))
			w.event(w.bob, "task_new", db.KV{K: "task_id", V: 2}, db.KV{K: "request_id", V: w.brief}, db.KV{K: "owner", V: w.ann})
		}},
		{"its brief taken back", func() { w.withdrawn(w.brief) }},
		{"its brief sent again, which ends the first", func() {
			id := w.request(db.NewRequest{Requester: w.bob, Target: w.ann, Body: "two again", Kind: "task"})
			w.must(db.LinkRequest(w.d, 2, id))
			w.landed(id)
		}},
		{"a task opened from a message", func() {
			w.sql("UPDATE tasks SET from_request = ? WHERE id = 1", w.word)
			w.event("p1", "queue_task", db.KV{K: "task_id", V: 1})
			w.event(w.bob, "edit_task", db.KV{K: "task_id", V: 1}, db.KV{K: "request", V: map[string]any{"old": nil, "new": 1}})
		}},
		{"a task put to the person", func() {
			w.asked = w.request(db.NewRequest{Requester: w.bob, Target: "p1", Body: "three?", Kind: "say"})
			w.must(db.LinkRequest(w.d, 3, w.asked))
		}},
		{"that task done, so it offers no action", func() {
			w.sql("UPDATE tasks SET done_evidence = 'ok', done_at = ? WHERE id = 3", w.now)
			w.event(w.ann, "mark_task_done", db.KV{K: "task_id", V: 3}, db.KV{K: "done", V: "ok"})
		}},
		{"a comment", func() {
			var err error
			w.comment, err = db.AddComment(w.d, 2, w.ann, "looking")
			w.must(err)
		}},
		{"a turn put with that comment", func() {
			w.must(db.PushTurn(w.d, 2, db.Turn{Agent: "p1", By: w.ann, Since: w.now, Comment: w.comment}))
		}},
		{"the comment edited", func() { w.must(db.EditComment(w.d, w.comment, w.ann, "looking again")) }},
		{"the comment edited to name the person", func() { w.must(db.EditComment(w.d, w.comment, w.ann, "<@p1> looking")) }},
		{"the comment gone", func() { w.must(db.DeleteComment(w.d, w.comment, w.ann)) }},
		{"the person's answer", func() {
			id, err := db.AddComment(w.d, 2, "p1", "go on")
			w.must(err)
			_, _, _, err = db.PopTurn(w.d, 2, "p1", "answered", "go on", 0, id)
			w.must(err)
		}},
		{"a rename, which every line that names the task shows", func() {
			w.sql("UPDATE tasks SET title = 'two, renamed' WHERE id = 2")
			w.event("p1", "edit_task", db.KV{K: "task_id", V: 2}, db.KV{K: "title", V: map[string]any{"old": "two", "new": "two, renamed"}})
		}},
		{"a task freed for bob", func() {
			id := w.request(db.NewRequest{Requester: "sys", Target: w.bob, Body: "go on", Kind: "say"})
			w.event(w.ann, "task_unblocked", db.KV{K: "task_id", V: 1}, db.KV{K: "request_id", V: id}, db.KV{K: "closed_task", V: 3})
		}},
		{"a batch discard", func() {
			w.event(w.ann, "discard_task", db.KV{K: "task_id", V: 2}, db.KV{K: "batch", V: "b1"})
			w.event(w.ann, "discard_batch", db.KV{K: "batch", V: "b1"}, db.KV{K: "tasks", V: []any{map[string]any{"task_id": 2, "title": "two", "reason": "moot"}}})
		}},
	}
}

// items are the prompts, session starts and command runs.
func (w *lineWrites) items() []lineWrite {
	return []lineWrite{
		{"a prompt", func() {
			w.sql("INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES(?, 'dialog', 'f', 't', '[]', '{}', ?, ?)", w.bob, w.now, w.now)
		}},
		{"the prompt asked otherwise", func() { w.sql("UPDATE p_7031.prompt_blocks SET detail = '{\"command\":\"rm x\"}'") }},
		{"the prompt answered", func() {
			w.sql("UPDATE p_7031.prompt_blocks SET gone_at = ?, answer_label = 'Yes', answer_by = 'p1'", w.now)
		}},
		{"a session start not bound yet", func() {
			w.sql("INSERT INTO p_7031.session_starts(id, agent, ts, cause, resumed, text, prompt) VALUES(1, ?, ?, 'startup', 0, '', '')", w.bob, w.now+60)
		}},
		{"its session known", func() { w.sql("UPDATE p_7031.session_starts SET session_id = ?", bashTestSession) }},
		{"a run of a message's command block", func() {
			_, err := cmdruns.StartWith(w.d, cmdruns.Block{Message: w.word, N: 1}, "%9", w.bob, "make", w.now, nil)
			w.must(err)
			if err := w.d.QueryRow("SELECT item FROM transcript_events WHERE agent = ? AND kind = 'text'", w.bob).Scan(&w.reply); err != nil {
				w.t.Fatal(err)
			}
		}},
		{"a run of a reply's", func() {
			_, err := cmdruns.StartWith(w.d, cmdruns.Block{Message: w.reply, N: 1, Owner: cmdruns.ByReply}, "%8", w.bob, "make", w.now, nil)
			w.must(err)
		}},
		{"the end of both runs", func() {
			w.must(cmdruns.Settle(w.d, func() (map[string]term.PaneRun, func(string) bool) { return map[string]term.PaneRun{}, nil }, w.now+5, nil))
		}},
	}
}

// unstamped are the writes that leave no new state on their request, and the ! lines.
func (w *lineWrites) unstamped() []lineWrite {
	return []lineWrite{
		{"a message handed to the session", func() {
			w.soon = w.request(db.NewRequest{Requester: "p1", Target: w.ann, Body: "typed soon", Kind: "say"})
			w.look()
			w.later(w.soon)
			w.look()
			_, err := db.MarkDelivered(w.d, w.soon)
			w.must(err)
		}},
		{"its typing", func() { w.must(db.MarkTyped(w.d, w.soon, bashTestSession)) }},
		{"its receipt", func() {
			w.sql("INSERT INTO operations(id, kind, state, result_json, created_at, updated_at) VALUES(?, 'send', 'sent', '{\"uuid\":\"u\"}', 1, 1)", fmt.Sprintf("send:%s:request:%d", w.ann, w.soon))
		}},
		{"a notice, then the digest that lists it", func() {
			id := w.request(db.NewRequest{Requester: w.ann, Target: w.bob, Body: "fyi", Kind: "say", Notice: true})
			w.look()
			if w.open[w.bob].lines["message "+fmt.Sprint(id)] == nil && w.open[w.ann].lines["message "+fmt.Sprint(id)] == nil {
				w.t.Fatal("the notice is in no chat")
			}
			w.later(id)
			w.look()
			w.must(db.MarkNoticesDigested(w.d, []int64{id}))
		}},
		{"a brief edited, with an answer to it", func() {
			w.brief = w.request(db.NewRequest{Requester: w.bob, Target: w.ann, Body: "one", Kind: "task"})
			w.must(db.LinkRequest(w.d, 1, w.brief))
			w.landed(w.brief)
			w.request(db.NewRequest{Requester: w.ann, Target: w.bob, Body: "which?", Kind: "say", ParentID: w.brief})
			w.look()
			w.later(w.brief)
			w.look()
			w.sql("UPDATE board_requests SET body = 'one, reworded' WHERE id = ?", w.brief)
			w.event(w.bob, "edit_task", db.KV{K: "task_id", V: 1}, db.KV{K: "body", V: map[string]any{"old": "one", "new": "one, reworded"}})
		}},
		{"a merge", func() {
			w.sql("DELETE FROM task_requests WHERE task_id = 1")
			w.must(db.LinkRequest(w.d, 2, w.brief))
			w.sql("UPDATE tasks SET title = 'two (+ one)' WHERE id = 2")
			w.event(w.bob, "merge_task", db.KV{K: "task_id", V: 1}, db.KV{K: "into", V: 2})
		}},
		{"a ! line that waited long in the queue", func() {
			w.sql("INSERT INTO board_requests(id, ts, requester, target, body, state, kind, typed_at, typed_session, landed_at, state_at) VALUES(899, ?1, 'p1', ?2, '!y', 'landed', 'say', ?3, ?4, ?5, ?6)",
				w.now-3000, w.ann, w.now+20, bashTestSession, w.now+30, time.Now().Unix())
			w.writeAt(w.now+25, "y", "", "<bash-input>y</bash-input>")
		}},
		{"a ! line", func() {
			w.sql("INSERT INTO board_requests(id, ts, requester, target, body, state, kind, typed_at, typed_session, landed_at, state_at) VALUES(900, ?1, 'p1', ?2, '!x', 'landed', 'say', ?1, ?3, ?4, ?5)",
				w.now+60, w.bob, bashTestSession, w.now+120, time.Now().Unix())
			w.writeAt(w.now+70, "a", "", "<bash-input>x</bash-input>")
		}},
		{"its output", func() { w.writeAt(w.now+71, "b", "a", "<bash-stdout>ok</bash-stdout><bash-stderr></bash-stderr>") }},
	}
}

// A page read before, with the events told since, is the page read again: after every kind of write that makes, changes or takes back a line,
// after a restart, and after a look that failed part way.
func TestAPageAndTheLinesToldSinceAreThePageReadAgain(t *testing.T) {
	w := &lineWrites{lineRig: newLineRig(t), now: time.Now().Unix()}
	w.sql("INSERT INTO tasks(id, title, owner, opened_by, reporter, created_at) VALUES(1, 'one', ?1, 'p1', 'p1', 1), (2, 'two', ?2, ?1, ?1, 1), (3, 'three', 'p1', ?1, 'p1', 1)", w.bob, w.ann)
	w.turn(w.bob, "idle")
	w.turn(w.ann, "idle")
	w.old = w.request(db.NewRequest{Requester: "p1", Target: w.bob, Body: "before anyone looked", Kind: "say"})
	w.sql("UPDATE board_requests SET ts = ?1, state = 'landed', landed_at = ?1, state_at = ?1 WHERE id = ?2", w.now-5000, w.old)
	w.stepAt(w.bob, w.now-4000, call("old"), result("old"))
	w.open[w.bob], w.open[w.ann] = w.page(w.bob), w.page(w.ann)
	w.look()
	if w.told != 0 {
		t.Fatalf("the first look ever told %d lines", w.told)
	}
	w.same("the first look")

	for _, step := range slices.Concat(w.messages(), w.tasks(), w.items(), w.unstamped()) {
		step.write()
		w.look()
		w.same(step.name)
		if t.Failed() {
			return
		}
		was := w.told
		w.look()
		if w.told != was {
			t.Fatalf("after %s, a look with nothing new told %d lines, the last %s", step.name, w.told-was, w.last)
		}
	}
	w.restart()
	w.failedLook()
	if _, ok := w.open[w.bob].lines["message "+fmt.Sprint(w.word)]; !ok || len(w.open[w.ann].lines) < 5 {
		t.Fatal("the chats compared hold next to nothing")
	}
}

// restart: the next look tells what happened while nothing looked, and nothing that was told.
func (w *lineWrites) restart() {
	w.t.Helper()
	w.sql("INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES(?, 'dialog', 'g', 't', '[]', '{}', ?, ?)", w.bob, w.now-8000, w.now)
	long := cmdruns.Block{Message: w.old, N: 1}
	_, err := cmdruns.StartWith(w.d, long, "%7", w.bob, "make", w.now-8000, nil)
	w.must(err)
	w.look()
	was := w.told
	w.lines = &ChatLines{Reads: w.lines.Reads}
	w.look()
	if w.told != was {
		w.t.Fatalf("a restart told %d lines again, the last %s", w.told-was, w.last)
	}
	w.later(899) // else the restart tells its whole part again, the session start below in it
	w.sql("INSERT INTO p_7031.session_starts(id, agent, ts, cause, resumed, text, prompt) VALUES(2, ?, ?, 'startup', 0, '', '')", w.ann, w.now-300)
	notice := w.request(db.NewRequest{Requester: w.ann, Target: w.bob, Body: "fyi too", Kind: "say", Notice: true})
	w.look()
	w.sql("UPDATE board_requests SET ts = ?1, state_at = ?1, landed_at = ?1 WHERE id = ?2", w.now-4*24*3600, notice)
	w.look()
	waits := w.request(db.NewRequest{Requester: "p1", Target: w.ann, Body: "last", Kind: "say"})
	w.look()
	w.step(w.ann, call("a2"))
	w.look()
	w.withdrawn(waits)
	w.step(w.bob, call("u9"))
	w.sql("UPDATE p_7031.prompt_blocks SET gone_at = ? WHERE fingerprint = 'g'", w.now)
	w.sql("UPDATE p_7031.session_starts SET session_id = 's2' WHERE id = 2")
	w.must(db.MarkNoticesDigested(w.d, []int64{notice}))
	noPanes := func() (map[string]term.PaneRun, func(string) bool) { return map[string]term.PaneRun{}, nil }
	w.must(cmdruns.Settle(w.d, noPanes, w.now, cmdruns.Telling(func(string, int) []string { return nil })))
	w.lines = &ChatLines{Reads: w.lines.Reads}
	w.look()
	w.same("a restart")

	w.must(cmdruns.Settle(w.d, noPanes, w.now+365*24*3600, cmdruns.Telling(func(string, int) []string { return nil })))
	w.look()
	w.same("the runs that ended long ago dropped")
}

// failedLook: after one that failed part way, the lines of the part taken back are still told.
func (w *lineWrites) failedLook() {
	w.t.Helper()
	waits := w.request(db.NewRequest{Requester: "p1", Target: w.ann, Body: "not now", Kind: "say"})
	w.look()
	w.step(w.ann, call("a3"), call("a4"))
	w.look()
	w.withdrawn(waits)
	emits := 0
	if err := w.lines.Scan(w.d, func(e stream.Entry) (*stream.Event, error) {
		if emits++; emits > 1 {
			return nil, errors.New("the disk is full")
		}
		return w.emit(e)
	}); err == nil {
		w.t.Fatalf("the look did not fail: it told %d lines, the last %s", emits, w.last)
	}
	w.look()
	w.same("a failed look")
}

// jobs is a Delivery that says only whether an agent's footer reports background work.
type jobs struct {
	reads.Delivery
	on *bool
}

func (j jobs) HasBackgroundWork(db.Q, string) (bool, error) { return *j.on, nil }

// A background call reads as running only once the session's footer shows its job, after its call returned and its turn may have ended, and
// until the footer drops it, a restart later too.
func TestABackgroundCallIsToldFromItsFootersFirstSightToItsEnd(t *testing.T) {
	r := newLineRig(t)
	on := false
	env := *r.lines.Reads
	env.Delivery = jobs{on: &on}
	r.lines.Reads = &env
	r.srv = rpc.NewServer(nil, "", 0, "local", func(string, ...any) {})
	reads.Register(r.srv, env)
	r.turn(r.bob, "idle")
	r.open[r.bob] = r.page(r.bob)
	r.look()
	use := call("b1")
	use.Body["tool_use"].(map[string]any)["input"].(map[string]any)["run_in_background"] = true
	r.stepAt(r.bob, time.Now().Unix()-30, use, result("b1"))
	r.look()
	r.same("the call")
	on = true
	r.event(r.bob, db.BackgroundStartedKind, db.KV{K: "tool_use_id", V: "b1"}, db.KV{K: "command", V: "make b1"})
	r.look()
	r.same("its job in the footer")
	if !strings.Contains(r.last, `"running":true`) {
		t.Fatalf("not told as running: %s", r.last)
	}
	r.lines = &ChatLines{Reads: r.lines.Reads}
	on = false
	r.look()
	r.same("its end while nothing looked")
}
