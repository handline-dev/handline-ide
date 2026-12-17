package reads

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
)

func requestsViewOf(t *testing.T, e *Env, params map[string]any) map[string]any {
	t.Helper()
	got, err := e.requestsView(asFounderConn, params)
	if err != nil {
		t.Fatal(err)
	}
	return got.(map[string]any)
}

// rowsOf is a section's rows as `T<n>:<state>:<my_turn>` or `P<id>:<kind>` for a proposal row.
func rowsOf(rows []map[string]any) string {
	var out []string
	for _, r := range rows {
		if x, ok := r["proposal"].(map[string]any); ok {
			out = append(out, fmt.Sprintf("P%v:%v", x["id"], x["kind"]))
			continue
		}
		out = append(out, fmt.Sprintf("T%v:%v:%v", r["task"], r["state"], r["my_turn"]))
	}
	return fmt.Sprint(out)
}

func decidedOf(v map[string]any) string {
	var out []string
	for _, d := range v["decided"].([]map[string]any) {
		if d["kind"] == "task" {
			out = append(out, fmt.Sprintf("T%v", d["task"].(map[string]any)["id"]))
		} else {
			x := d["proposal"].(map[string]any)
			out = append(out, fmt.Sprintf("P%v:%v", x["id"], x["state"]))
		}
	}
	return fmt.Sprint(out)
}

// requests.view answers the Requests tab whole: the turn in display order with each row's task state, the founder's turn and its proposal; the
// rows put off; the decisions newest first; the counts. A row put off moves to later and comes back at its time, and a task the founder
// answers leaves the turn for decided.
func TestRequestsViewAnswersTheSectionsInOrder(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at) VALUES"+
		"(1, 'decide', 'bob', 'bob', 10, 'bob', 10), (2, 'waits', 'amy', 'amy', 20, 'amy', 20), (3, 'newer', 'bob', 'bob', 10, 'bob', 10), "+
		"(4, 'newest', 'bob', 'bob', 10, 'bob', 10), (5, 'answered', 'bob', 'bob', 10, 'bob', 10)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'pick one', 'bob', 30), "+
		"(3, 1, 'p1', 'look', 'bob', 90), (4, 1, 'p1', 'and this', 'bob', 95)")
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, created_at) VALUES(2, 1, 25)")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(10, 5, 'bob', 'A or B?', 40), (11, 5, 'p1', 'A', 50)")
	ev := func(ts int64, kind, agent, payload string) {
		run(t, e, fmt.Sprintf("INSERT INTO events(ts, agent, kind, payload) VALUES(%d, '%s', '%s', '%s')", ts, agent, kind, payload))
	}
	ev(40, "task_turn_push", "bob", `{"task_id": 5, "to": "p1", "ask": "", "comment": 10}`)
	ev(50, "task_turn_pop", "p1", `{"task_id": 5, "agent": "p1", "to": "bob", "comment": 11}`)
	putProposal(t, e, "0000000a", proposalFile("0000000a", "proposed", 60, 0, ""))
	putProposal(t, e, "0000000b", proposalFile("0000000b", "applied", 20, now-10, ""))

	v := requestsViewOf(t, e, nil)
	turn := v["turn"].([]map[string]any)
	if got := rowsOf(turn); got != "[T4:queued:true T3:queued:true P10:retire T1:queued:true]" {
		t.Fatalf("newest first, what holds work too: %s", got)
	}
	if fmt.Sprint(turn[3]["holds"]) != "[2]" || turn[2]["task"] != nil {
		t.Fatalf("a row keeps what its turn says of it: %v", turn[0])
	}
	if got := decidedOf(v); got != "[P11:approved T5]" || v["decided_more"] != false || len(v["later"].([]map[string]any)) != 0 {
		t.Fatalf("decided newest first: %s, more %v, later %v", got, v["decided_more"], v["later"])
	}
	if c := v["counts"].(map[string]any); c["turn"] != 4 || c["new"] == nil {
		t.Fatalf("counts %v", c)
	}

	deferNav(t, e, `{"task:4":{"until":"`+stamp(now+3600)+`"}}`)
	v = requestsViewOf(t, e, nil)
	later := v["later"].([]map[string]any)
	if got := rowsOf(v["turn"].([]map[string]any)); got != "[T3:queued:true P10:retire T1:queued:true]" || rowsOf(later) != "[T4:queued:true]" ||
		fmt.Sprint(later[0]["later"]) != "map[until:"+stamp(now+3600)+"]" || v["counts"].(map[string]any)["turn"] != 3 {
		t.Fatalf("a row put off is in later with when it comes back: %s / %s %v", got, rowsOf(later), later)
	}
	news := v["counts"].(map[string]any)["new"]
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(13, 4, 'bob', '<@p1> fyi', 100)")
	if v = requestsViewOf(t, e, nil); rowsOf(v["later"].([]map[string]any)) != "[T4:queued:true]" {
		t.Fatalf("a note on a task put off leaves it in later: %v", v["later"])
	}
	if row := v["later"].([]map[string]any)[0]; row["new"] != true || v["counts"].(map[string]any)["new"] != news {
		t.Fatalf("a new row put off is in no count: new %v, counts %v, before %v", row["new"], v["counts"], news)
	}
	run(t, e, "DELETE FROM task_comments WHERE id = 13")
	deferNav(t, e, `{"task:4":{"until":"`+stamp(now-1)+`"}}`)
	if v = requestsViewOf(t, e, nil); rowsOf(v["later"].([]map[string]any)) != "[]" || v["counts"].(map[string]any)["turn"] != 4 {
		t.Fatalf("its time come, it is back in the turn: %v", v["later"])
	}

	deferNav(t, e, `{"task:4":{"after_task":2},"task:3":{"until":"`+stamp(now+3600)+`"},"task:1":{"until":"`+stamp(now+60)+`"}}`)
	if v = requestsViewOf(t, e, nil); rowsOf(v["later"].([]map[string]any)) != "[T1:queued:true T3:queued:true T4:queued:true]" {
		t.Fatalf("the soonest back first, one that waits for a task last: %s", rowsOf(v["later"].([]map[string]any)))
	}
	deferNav(t, e, `{"task:1":{"until":"`+stamp(now-1)+`"}}`)
	if v = requestsViewOf(t, e, nil); rowsOf(v["turn"].([]map[string]any)) != "[T1:queued:true T4:queued:true T3:queued:true P10:retire]" {
		t.Fatalf("a row that came back is at the top: %s", rowsOf(v["turn"].([]map[string]any)))
	}
	deferNav(t, e, `{}`)

	run(t, e, "DELETE FROM task_turns WHERE task_id = 3")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(12, 3, 'p1', 'looks fine', 120)")
	ev(now, "task_turn_pop", "p1", `{"task_id": 3, "agent": "p1", "to": "bob", "comment": 12}`)
	v = requestsViewOf(t, e, nil)
	if got := rowsOf(v["turn"].([]map[string]any)); got != "[T4:queued:true P10:retire T1:queued:true]" || decidedOf(v) != "[T3 P11:approved T5]" {
		t.Fatalf("an answered task leaves the turn for decided: %s / %s", got, decidedOf(v))
	}
	if v = requestsViewOf(t, e, map[string]any{"decided_limit": json.Number("1")}); decidedOf(v) != "[T3]" || v["decided_more"] != true {
		t.Fatalf("a page of one: %s %v", decidedOf(v), v["decided_more"])
	}
	for _, bad := range []any{json.Number("0"), json.Number("201"), "ten"} {
		if _, err := e.requestsView(asFounderConn, map[string]any{"decided_limit": bad}); err == nil {
			t.Errorf("decided_limit %v is refused", bad)
		}
	}
}

// A prompt's row carries the prompt, so a client words it from its tool, command and reason, or a question's own lines; title stays the
// one line it was, and a row of anything else carries none.
func TestAPromptRowCarriesItsPrompt(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES"+
		"('bob', 'permission', 'allow', 't', '[]', '{\"tool\":\"Bash\",\"command\":\"ls\",\"reason\":\"List the files\"}', ?, ?), "+
		"('amy', 'question', 'ask', 't', '[\"Which colour?\",\"1. Red\"]', '{}', ?, ?)", now-10, now, now-20, now)
	putProposal(t, e, "0000000a", proposalFile("0000000a", "proposed", 60, 0, ""))

	turn := requestsViewOf(t, e, nil)["turn"].([]map[string]any)
	if len(turn) != 3 {
		t.Fatalf("the rows: %v", turn)
	}
	allow, ask := turn[0]["prompt"].(map[string]any), turn[1]["prompt"].(map[string]any)
	if turn[0]["title"] != "ls" || allow["id"] != turn[0]["id"] || allow["kind"] != "permission" || allow["tool"] != "Bash" ||
		allow["command"] != "ls" || allow["reason"] != "List the files" {
		t.Errorf("the permission's row: %v", turn[0])
	}
	if ask["kind"] != "question" || fmt.Sprint(ask["lines"]) != "[Which colour? 1. Red]" {
		t.Errorf("the question's row: %v", turn[1])
	}
	if _, has := turn[2]["prompt"]; has {
		t.Errorf("a proposal's row: %v", turn[2])
	}
}

// A row is new when its task has comments the founder has not read, or, decided, when its task ended since they last opened it; counts.new
// counts every new row, decisions past the page too, and opening the task clears it.
func TestRequestsViewSaysWhichRowsAreNew(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at, done_evidence, done_at) VALUES"+
		"(1, 'asks', 'bob', 'bob', 10, 'bob', 10, NULL, NULL), (2, 'read', 'bob', 'bob', 10, 'bob', 10, NULL, NULL), "+
		"(3, 'ended', 'bob', 'bob', 10, 'bob', 10, 'x', %[1]d), (4, 'older, ended', 'bob', 'bob', 10, 'bob', 10, 'x', %[1]d), "+
		"(5, 'open', 'bob', 'bob', 10, 'bob', 10, NULL, NULL)", now-50))
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'p1', 'pick', 'bob', 30), (2, 1, 'p1', 'look', 'bob', 30)")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(10, 1, 'bob', 'A or B?', 40), "+
		"(20, 3, 'p1', 'A', 50), (21, 4, 'p1', 'B', 50), (22, 5, 'p1', 'C', 50)")
	if err := db.SetCursor(e.DB, db.SeenKey("p1", 2), 99); err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ task, comment, ts int64 }{{4, 21, 60}, {5, 22, 70}, {3, 20, 80}} {
		run(t, e, fmt.Sprintf(`INSERT INTO events(ts, agent, kind, payload) VALUES(%d, 'p1', 'task_turn_pop', '{"task_id": %d, "agent": "p1", "to": "bob", "comment": %d}')`,
			x.ts, x.task, x.comment))
	}
	newOf := func(v map[string]any) string {
		var out []string
		for _, r := range v["turn"].([]map[string]any) {
			out = append(out, fmt.Sprintf("T%v:%v", r["task"], r["new"]))
		}
		for _, d := range v["decided"].([]map[string]any) {
			out = append(out, fmt.Sprintf("D%v:%v", d["task"].(map[string]any)["id"], d["new"]))
		}
		return fmt.Sprintf("%v %v", out, v["counts"].(map[string]any)["new"])
	}
	if got := newOf(requestsViewOf(t, e, nil)); got != "[T2:false T1:true D3:true D5:false D4:true] 3" {
		t.Fatalf("an unread comment, an ended decision: %s", got)
	}
	if got := newOf(requestsViewOf(t, e, map[string]any{"decided_limit": json.Number("1")})); got != "[T2:false T1:true D3:true] 3" {
		t.Fatalf("counts.new counts decisions past the page: %s", got)
	}
	if err := db.SetCursor(e.DB, db.ResultSeenKey("p1", 4), now); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCursor(e.DB, db.SeenKey("p1", 1), 10); err != nil {
		t.Fatal(err)
	}
	if got := newOf(requestsViewOf(t, e, nil)); got != "[T2:false T1:false D3:true D5:false D4:false] 1" {
		t.Fatalf("opened since: %s", got)
	}
}

// The count is the turn's rows, the machine's alerts left out to their own list, and each row says what it asks of the founder in one word:
// a task Ready for their OK is an approval, another turn a decision, an ask in a comment a question, a proposal a proposal.
func TestTheCountIsTheTurnLessAlertsByWhatEachAsks(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, queued_at) VALUES"+
		"(1, 'decide', 'bob', 'bob', 10, 'bob', 10), (2, 'ready', 'bob', 'bob', 10, 'bob', 10), (3, 'asks', 'bob', 'bob', 10, 'bob', 10)")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(5, 2, 'bob', 'Ready: look', 20), (6, 3, 'bob', 'q @human?', 20)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since, comment) VALUES(1, 1, 'p1', 'pick one', 'bob', 30, NULL), "+
		"(2, 1, 'p1', '', 'bob', 30, 5)")
	run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(20, 'bob', ?, ?)", db.ReadyKind, `{"task_id": 2, "land_by": "lander", "comment": 5}`)
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind, comment_id, edge_ok) VALUES(20, 10, 'bob', 'p1', 'q @human?', 'queued', 'ask', 6, 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(3, 20)")
	putProposal(t, e, "0000000a", proposalFile("0000000a", "proposed", 60, 0, ""))
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind, ref, edge_ok) VALUES(21, 1, 'p1', 'bob', 'ship it', 'queued', 'say', 'abc', 1)")
	noteLost(t, e, db.LostMessagePrefix, 21, "bob", "may not have been read")

	v := requestsViewOf(t, e, nil)
	needOf := func(rows []map[string]any) map[string]any {
		out := map[string]any{}
		for _, r := range rows {
			out[fmt.Sprint(r["task"], r["source"])] = r["need"]
		}
		return out
	}
	if got := fmt.Sprint(needOf(v["turn"].([]map[string]any))); got != "map[1task:decision 2task:approval 3comment:question <nil>proposal:proposal]" {
		t.Fatalf("turn: %s", got)
	}
	if got := fmt.Sprint(needOf(v["alerts"].([]map[string]any))); got != "map[<nil>machine:alert]" {
		t.Fatalf("alerts: %s", got)
	}
	c := v["counts"].(map[string]any)
	if c["turn"] != 4 || fmt.Sprint(c["by"]) != "map[approval:1 decision:1 permission:0 proposal:1 question:1]" {
		t.Fatalf("counts %v", c)
	}
}

// A notice on a task the founder holds the turn of leaves that turn in the count: the row asks them to decide, whatever else it carries.
func TestATurnWithANoticeOnItsTaskStaysTheFoundersTurn(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(7, 'the task', 'bob', 'amy', 1, 'amy')")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(7, 1, 'p1', 'pick one', 'bob', 30)")
	if err := db.NoteFounderNotice(e.DB, db.FounderNotice{Agent: "amy", Task: 7, Reason: "unmoved", Text: "T7: amy was told", At: 200}); err != nil {
		t.Fatal(err)
	}
	v := requestsViewOf(t, e, nil)
	c := v["counts"].(map[string]any)
	if c["turn"] != 1 || c["by"].(map[string]any)["decision"] != 1 || len(v["alerts"].([]map[string]any)) != 0 {
		t.Fatalf("turn %v, alerts %v", c, v["alerts"])
	}
}
