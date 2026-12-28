package reads

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

func TestATasksTimelineIsEverythingThatHappenedOnItInOrder(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 10)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 10, 'amy', 'bob', 'the brief\nmore', 'landed', 'task', 1), "+
		"(2, 30, 'amy', 'cy', 'T1 handed to you', 'landed', 'task', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (1, 2)")
	run(t, e, "INSERT INTO task_comments(task_id, author, body, created_at) VALUES(1, 'amy', 'a comment', 20.5)")
	for _, ev := range []struct {
		ts            int
		who, kind, at string
	}{
		{20, "amy", "edit_task", `"body": {"old": "the brief", "new": "a new brief"}`},
		{30, "amy", "task_handoff", `"from": "bob", "to": "cy", "note": "yours", "request_id": 2, "at": 30.2`},
		{40, "cy", "mark_task_done", `"from": "doing"`},
	} {
		run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(?, ?, ?, ?)", ev.ts, ev.who, ev.kind, `{"task_id": 1, `+ev.at+`}`)
	}
	if _, err := lessons.AddCitedLesson(e.DB, "bob", "say what is left out", 1, "bob", ""); err != nil { // its event is the row
		t.Fatal(err)
	}
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, r := range got.(map[string]any)["timeline"].([]any) {
		m := r.(map[string]any)
		rows = append(rows, fmt.Sprintf("%v|%v|%v", m["kind"], m["who"], m["text"]))
	}
	want := []string{"request|amy → bob|landed  the brief", "edit|amy|a new brief", "comment|amy|a comment", "handoff|bob → cy|yours",
		"state|cy|doing -> done", "lesson|bob|say what is left out"}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Fatalf("got  %q\nwant %q", rows, want)
	}
}

// A comment's tell, its @human ask and a return that forwards it (one withdrawn too) are the comment's row, the board's own requests
// (a notice, a delivery) are not the task's; the other requests stay.
func TestATasksTimelineLeavesOutACommentsTellAndAskButKeepsTheOtherRequests(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 10)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, notice, edge_ok) VALUES(1, 10, 'amy', 'bob', 'the brief', 'landed', 'task', 0, 1), "+
		"(2, 20, 'amy', 'bob', 'a comment tell', 'landed', 'say', 2, 1), (3, 30, 'cy', 'bob', 'a child result', 'landed', 'say', 1, 1), "+
		"(4, 40, 'bob', 'p1', '@human ship it?', 'queued', NULL, 0, 1), (5, 50, 'p1', 'bob', 'T1 is your turn again: human passed it: a', 'landed', 'task', 0, 1)")
	run(t, e, "UPDATE board_requests SET comment_id = 9 WHERE id = 4") // the ask bob's comment to the human opened
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, notice, edge_ok) VALUES(6, 60, 'p1', 'cy', 'T1 is your turn again: b', 'withdrawn', 'task', 0, 1)")
	// the board's notices to bob (a timeout, a hold) stay in bob's chat, and its delivery repeats who holds the task
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, notice, edge_ok) VALUES(8, 61, 'sys', 'bob', 'T1 is past its timeout', 'landed', 'say', 0, 1), "+
		"(9, 62, 'sys', 'bob', 'T1 waited for a holder', 'landed', 'say', 0, 1), (10, 63, 'sys', 'bob', 'a board delivery', 'landed', 'task', 0, 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (1, 2), (1, 3), (1, 4), (1, 5), (1, 6), (1, 8), (1, 9), (1, 10)")
	// the founder's comment that passed bob's turn back, told bob by that return
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, 'p1', 'now', 50)")
	run(t, e, "INSERT INTO comment_tells(comment_id, reader, request_id) VALUES(7, 'bob', 5), (7, 'cy', 6)") // 6 was withdrawn before it reached cy
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, r := range got.(map[string]any)["timeline"].([]any) {
		rows = append(rows, fmt.Sprint(r.(map[string]any)["text"]))
	}
	want := []string{"landed  the brief", "landed  a child result", "now"}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Fatalf("got  %q\nwant %q", rows, want)
	}
}

func TestATasksTimelineKeepsReopenedResultsAndDiscardReasons(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, done_evidence, done_at) VALUES(1, 'work', 'bob', 'amy', 1, 'current result', 80)")
	for index, event := range []struct{ kind, fields string }{
		{"mark_task_done", `"from":"doing","done":"first result"`},
		{"edit_task", `"evidence":{"old":"first result","new":"revised result"}`},
		{"reopen_task", `"reason":"try again"`},
		{"discard_task", `"reason":"no longer needed"`},
		{"reopen_task", `"was":"discarded"`},
		{"task_handoff", `"from":"amy","to":"bob","note":"what remains"`},
		{"mark_task_done", `"from":"doing","done":"current result"`},
	} {
		run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'bob', ?, ?)", 10+index*10, event.kind, `{"task_id":1,`+event.fields+`}`)
	}
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, entry := range got.(map[string]any)["timeline"].([]any) {
		row := entry.(map[string]any)
		rows = append(rows, fmt.Sprintf("%s|%s|%s", row["kind"], row["text"], text(row["note"])))
	}
	want := []string{"state|doing -> done|revised result", "state| -> discarded|no longer needed", "handoff|what remains|", "state|doing -> done|"}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Fatalf("got %q, want %q", rows, want)
	}
}

// A draft's brief is born unsent: it is the task's body, not a request taken back. One on its way reads as any task's, and a first
// message from another than the opener is no brief, so both stay.
func TestATasksTimelineLeavesOutItsBriefWhileItWasNeverDelivered(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'amy', 10), (2, 'b', 'bob', 'amy', 10), (3, 'c', 'bob', 'amy', 10)")
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 10, 'amy', 'bob', 'draft brief', 'withdrawn', 'task', 1), "+
		"(2, 20, 'amy', 'bob', 'sent later', 'queued', 'task', 1), (3, 10, 'cy', 'bob', 'not the brief', 'withdrawn', 'task', 1), "+
		"(4, 30, 'amy', 'bob', 'a later ask', 'withdrawn', 'task', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (1, 4), (2, 2), (3, 3)")
	texts := func(id string) string {
		got, err := e.taskGet(nil, map[string]any{"task": json.Number(id)})
		if err != nil {
			t.Fatal(err)
		}
		var rows []string
		for _, r := range got.(map[string]any)["timeline"].([]any) {
			rows = append(rows, fmt.Sprint(r.(map[string]any)["text"]))
		}
		return fmt.Sprint(rows)
	}
	if got := texts("1"); got != "[withdrawn  a later ask]" {
		t.Fatalf("draft: %s", got)
	}
	if got := texts("2"); got != "[queued  sent later]" {
		t.Fatalf("a brief on its way: %s", got)
	}
	if got := texts("3"); got != "[withdrawn  not the brief]" {
		t.Fatalf("not the opener's: %s", got)
	}
}

func TestATasksPageNamesItsSubtasksParentMergeAndWhomToAsk(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	for _, a := range []string{"amy", "eng", "eng/bob", "eng/cy", "dee"} {
		addAgent(t, e, a, "")
	}
	nameOf := map[string]string{} // by key, so the wants read by name
	key := func(name string) string { k := teamtest.Key(t, e.Home, name); nameOf[k] = name; return k }
	amy, bob, cy, dee := key("amy"), key("eng/bob"), key("eng/cy"), key("dee")
	key("eng")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'the story', ?, ?, 10), "+
		"(2, 'a', ?, ?, 10), (3, 'b', ?, ?, 10), (4, 'c', ?, ?, 10)", amy, amy, bob, amy, cy, bob, cy, bob)
	run(t, e, "UPDATE tasks SET parent_task = 1 WHERE id = 2")
	run(t, e, "UPDATE tasks SET parent_task = 2 WHERE id IN (3, 4)")
	run(t, e, "UPDATE tasks SET done_evidence = 'sha', done_at = 20 WHERE id = 3")
	run(t, e, "UPDATE tasks SET discarded_by = ?, discarded_at = 20, merged_into = 3 WHERE id = 4", bob)
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, edge_ok) VALUES(1, 1, 'p1', ?, 'x', 'landed', 1), "+
		"(2, 2, ?, 'p1', 'y', 'landed', 1), (3, 3, 'p1', ?, 'z', 'landed', 1)", cy, dee, cy)
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("2")})
	if err != nil {
		t.Fatal(err)
	}
	d := got.(map[string]any)
	subs, _ := json.Marshal(d["subtasks"])
	if want := `[{"block_reason":null,"evidence":"sha","hold_reason":null,"id":3,"owner":"` + cy + `","review":null,"state":"done","title":"b","waiting":null},` +
		`{"block_reason":null,"evidence":null,"hold_reason":null,"id":4,"owner":"` + cy + `","review":null,"state":"discarded","title":"c","waiting":null}]`; string(subs) != want {
		t.Fatalf("subtasks %s, want %s", subs, want)
	}
	if d["parent_title"] != "the story" || d["merged_into"] != nil {
		t.Fatalf("parent_title %v, merged_into %v", d["parent_title"], d["merged_into"])
	}
	if got, _ = e.taskGet(nil, map[string]any{"task": json.Number("4")}); got.(map[string]any)["merged_into"] != int64(3) {
		t.Fatalf("merged_into %v", got.(map[string]any)["merged_into"])
	}
}

func TestWhilePausedATaskItsAgentWasNotToldReadsQueuedOnItsPage(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at) VALUES(1, 'a', 'bob', 'amy', 1, 'amy', 2)")
	run(t, e, "INSERT INTO agent_state(agent, state, current_task, updated) VALUES('bob', 'IDLE', 1, 1)")
	run(t, e, `INSERT INTO meta(name, value, updated) VALUES('daemon_pause', '{"since": 1}', 1)`)
	state := func() any {
		got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)["state"]
	}
	if s := state(); s != "queued" {
		t.Fatalf("paused, not yet told: %v", s)
	}
	run(t, e, "UPDATE tasks SET delivered_at = 3 WHERE id = 1")
	if s := state(); s != "doing" {
		t.Fatalf("told: %v", s)
	}
}

func TestThePauseHoldsNeitherASelfStartedTaskNorTheFoundersNorAGatesOnTheirPages(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, sent_at) VALUES(1, 'a', 'bob', 'amy', 1, 'amy', 2), "+
		"(2, 'b', 'p1', 'amy', 1, 'amy', 2), (3, 'c', 'gate', 'amy', 1, 'amy', 2)")
	run(t, e, "INSERT INTO agent_state(agent, state, current_task, updated) VALUES('bob', 'IDLE', 1, 1)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'bob', 'task_begin', '{"task_id": 1}')`)
	state := func(id int) any {
		got, err := e.taskGet(nil, map[string]any{"task": json.Number(fmt.Sprint(id))})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)["state"]
	}
	unpaused := []any{state(1), state(2), state(3)}
	if unpaused[0] != "doing" {
		t.Fatalf("setup: %v", unpaused)
	}
	run(t, e, `INSERT INTO meta(name, value, updated) VALUES('daemon_pause', '{"since": 1}', 1)`)
	for i, want := range unpaused {
		if got := state(i + 1); got != want {
			t.Errorf("task %d: %v paused, %v unpaused", i+1, got, want)
		}
	}
}

// A turn's push and pop are rows of their own, a turn's return is the turn's, and a task the daemon delivered on someone's behalf says so.
func TestATasksTimelineHasItsTurnsAndSaysWhatTheDaemonDelivered(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', ?, 'amy', 10)", bob)
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, notice, edge_ok) VALUES(1, 10, 'p1', ?, 'a', 'landed', 'task', 0, 1), (2, 30, 'p1', ?, 'T1 is your turn again', 'landed', 'task', 0, 1)", bob, bob)
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (1, 2)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES
		(10, '', 'task_forward', '{"task_id": 1, "request_id": 1, "carries": "queue", "from": 0}'),
		(20, `+"?"+`, 'task_turn_push', '{"task_id": 1, "to": "p1", "ask": "now?"}'),
		(30, 'p1', 'task_turn_pop', `+"?"+`),
		(40, `+"?"+`, 'task_turn_pop', `+"?"+`)`, bob, `{"task_id": 1, "agent": "p1", "outcome": "pass", "note": "", "to": "`+bob+`", "request_id": 2}`, bob, `{"task_id": 1, "agent": "`+bob+`", "outcome": "cleared"}`)
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, r := range got.(map[string]any)["timeline"].([]any) {
		m := r.(map[string]any)
		rows = append(rows, fmt.Sprintf("%v|%v|%v|%v|%v", m["kind"], m["who"], m["text"], m["forwards"], m["turn"]))
	}
	want := []string{"request|p1 → " + bob + "|landed  a|queue|<nil>", "turn|" + bob + " → p1|now?|<nil>|push", "turn|p1 → " + bob + "||<nil>|pop"}
	if fmt.Sprint(rows) != fmt.Sprint(want) {
		t.Fatalf("got  %q\nwant %q", rows, want)
	}
}

// A person's view of a task leaves out the talk between an agent and its own temps: the hiring handoff and the one back, the turns passed
// between them and the requests that carry those, a temp's comment and the agent's comment that names only its temps, which its unread count leaves out too. The agent's comment
// to the founder stays, as do a handoff and a turn to anyone else; an agent reads all of it.
func TestAPersonsTaskViewLeavesOutTheTalkBetweenAnAgentAndItsTemps(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "ui", "")
	addAgent(t, e, "temp", "")
	addAgent(t, e, "amy", "")
	ui, temp, amy := teamtest.Key(t, e.Home, "ui"), teamtest.Key(t, e.Home, "temp"), teamtest.Key(t, e.Home, "amy")
	run(t, e, "UPDATE agents SET hired_from = ? WHERE 'a' || id = ?", ui, temp)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', ?, 'p1', 10)", ui)
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES"+
		"(1, 30, ?, ?, 'T1 is your turn, from temp: a', 'landed', 'task', 1), (2, 40, ?, ?, 'T1 is your turn again: a', 'landed', 'task', 1), "+
		"(3, 45, ?, ?, 'a word to amy', 'landed', 'say', 1)", temp, ui, ui, temp, ui, amy)
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (1, 2), (1, 3)")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(1, 1, ?, ?, 21), (2, 1, ?, 'from the temp', 22), "+
		"(3, 1, ?, '<@p1> news', 23), (4, 1, ?, ?, 24), (5, 1, ?, 'a note to self', 25)",
		ui, "<@"+temp+"> use my analysis", temp, ui, ui, "<@"+temp+"> <@p1> both", ui)
	for _, ev := range []struct {
		ts            int
		who, kind, at string
	}{
		{20, "daemon", "task_handoff", fmt.Sprintf(`"from": %q, "to": %q, "note": "You are a temp of ui"`, ui, temp)},
		{30, temp, "task_turn_push", fmt.Sprintf(`"to": %q, "ask": "Your temp asks the founder"`, ui)},
		{40, ui, "task_turn_pop", fmt.Sprintf(`"agent": %q, "to": %q, "request_id": 2`, ui, temp)},
		{50, temp, "task_handoff", fmt.Sprintf(`"from": %q, "to": %q, "note": "done, yours to report"`, temp, ui)},
		{60, ui, "task_turn_push", `"to": "p1", "ask": "ship it?"`},
		{70, ui, "task_handoff", fmt.Sprintf(`"from": %q, "to": %q, "note": "land it"`, ui, amy)},
	} {
		run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(?, ?, ?, ?)", ev.ts, ev.who, ev.kind, `{"task_id": 1, `+ev.at+`}`)
	}
	view := func(c *rpc.Conn) (rows []string, comments []any) {
		got, err := e.taskGet(c, map[string]any{"task": json.Number("1")})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range got.(map[string]any)["timeline"].([]any) {
			m := r.(map[string]any)
			rows = append(rows, fmt.Sprintf("%v %v", m["kind"], m["text"]))
		}
		for _, m := range got.(map[string]any)["comments"].([]any) {
			comments = append(comments, m.(map[string]any)["id"])
		}
		return rows, comments
	}
	rows, comments := view(nil)
	want := []string{"comment <@p1> news", "comment <@" + temp + "> <@p1> both", "comment a note to self", "request landed  a word to amy",
		"turn ship it?", "handoff land it"}
	if fmt.Sprint(rows) != fmt.Sprint(want) || fmt.Sprint(comments) != "[3 4 5]" {
		t.Fatalf("the founder sees\n%q %v\nwant\n%q [3 4 5]", rows, comments, want)
	}
	if u, err := unreadOf(e, 1); err != nil || u.n != 3 || u.first != 3 {
		t.Fatalf("the founder's unread count: %+v %v, want the 3 comments it shows from comment 3", u, err)
	}
	if rows, comments = view(&rpc.Conn{Caller: rpc.Caller{Role: "agent", Key: ui}}); len(rows) != 13 || len(comments) != 5 {
		t.Fatalf("the agent sees %d rows and %d comments: %q", len(rows), len(comments), rows)
	}
}

// A temp's comment put before the founder (its Ready, or one it passes the turn to the founder with) is in a person's view of the task,
// with its files, and counts as unread; its comments to its own agent, even one a turn to that agent carries, stay out.
func TestAPersonsTaskViewKeepsATempsCommentPutBeforeThem(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "ui", "")
	addAgent(t, e, "temp", "")
	ui, temp := teamtest.Key(t, e.Home, "ui"), teamtest.Key(t, e.Home, "temp")
	run(t, e, "UPDATE agents SET hired_from = ? WHERE 'a' || id = ?", ui, temp)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', ?, 'p1', 10)", ui)
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(1, 1, ?, 'for ui', 21), (2, 1, ?, 'Ready: pictures', 22), "+
		"(3, 1, ?, 'which one?', 23), (4, 1, ?, 'ui, look', 24), (5, 1, ?, 'now this one?', 25), (6, 1, ?, 'ui, again', 26)", temp, temp, temp, temp, temp, temp)
	if err := attachments.LinkComment(e.DB, 2, []attachments.Info{{ID: "f1", Name: "after.png", Mime: "image/png", Bytes: 3}}); err != nil {
		t.Fatal(err)
	}
	run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(22, ?, ?, ?), (23, ?, 'task_turn_push', ?), (24, ?, 'task_turn_push', ?), "+
		"(25, ?, 'task_turn_ask', ?), (26, ?, 'task_turn_ask', ?)",
		temp, db.ReadyKind, `{"task_id": 1, "land_by": "lander", "comment": 2}`,
		temp, `{"task_id": 1, "to": "p1", "ask": "", "comment": 3}`, temp, fmt.Sprintf(`{"task_id": 1, "to": %q, "ask": "", "comment": 4}`, ui),
		temp, `{"task_id": 1, "agent": "p1", "ask": "", "comment": 5}`, temp, fmt.Sprintf(`{"task_id": 1, "agent": %q, "ask": "", "comment": 6}`, ui))
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	var ids []any
	var files any
	for _, c := range got.(map[string]any)["comments"].([]any) {
		m := c.(map[string]any)
		ids = append(ids, m["id"])
		if m["id"] == int64(2) {
			files = m["files"]
		}
	}
	if fmt.Sprint(ids) != "[2 3 5]" || files == nil {
		t.Fatalf("the founder sees comments %v, the Ready's files %v; want [2 3 5] with its files", ids, files)
	}
	if u, err := unreadOf(e, 1); err != nil || u.n != 3 || u.first != 2 {
		t.Fatalf("the founder's unread count: %+v %v, want the 3 comments it shows from comment 2", u, err)
	}
}

// A task made from the founder's message has that message as its brief, once: its words, the path refs it was sent with, and the images
// it was sent with; the timeline has no row for it, and the task's other requests stay.
func TestATaskMadeFromAMessageShowsItOnceAsItsBrief(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, from_request) VALUES(1, 'fix it', ?, 'p1', 10, 1)", bob)
	run(t, e, "INSERT INTO board_requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 10, 'p1', ?, 'fix it', 'landed', 'say', 1), "+
		"(2, 20, ?, 'p1', 'which page?', 'landed', 'say', 1)", bob, bob)
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (1, 2)")
	pic, err := attachments.New(e.Home).Add("shot.png", "image/png", []byte("png"))
	if err != nil {
		t.Fatal(err)
	}
	if err := attachments.Record(e.DB, 1, []attachments.Info{pic}); err != nil {
		t.Fatal(err)
	}
	if err := attachments.RecordPathRefs(e.DB, 1, []attachments.PathRef{{Path: "/w/spec.md"}}); err != nil {
		t.Fatal(err)
	}
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	task := got.(map[string]any)
	// an edit that sent the shown brief back stores the lines: they show once
	run(t, e, "UPDATE board_requests SET body = ? WHERE id = 1", task["body"])
	if again, err := e.taskGet(nil, map[string]any{"task": json.Number("1")}); err != nil || again.(map[string]any)["body"] != task["body"] {
		t.Fatalf("after an edit kept the lines: %q %v", again.(map[string]any)["body"], err)
	}
	if want := "fix it\n![](attachment:" + pic.ID + ")\n[file 2: /w/spec.md]"; task["body"] != want {
		t.Fatalf("brief %q, want %q: the words, the image, the path ref numbered after it", task["body"], want)
	}
	if parts := fmt.Sprint(task["body_parts"]); !strings.Contains(parts, pic.ID) || !strings.Contains(parts, "[file 2: /w/spec.md]") {
		t.Fatalf("brief parts %s: want the image and the path ref", parts)
	}
	var rows []string
	for _, r := range task["timeline"].([]any) {
		rows = append(rows, fmt.Sprint(r.(map[string]any)["text"]))
	}
	if fmt.Sprint(rows) != "[landed  which page?]" {
		t.Fatalf("timeline %q: want only the other request", rows)
	}
}

func unreadOf(e *Env, tid int64) (unread, error) {
	all, err := e.unreadBy("AND m.task_id = ?4", tid)
	return all[tid], err
}
