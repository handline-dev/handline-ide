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
	run(t, e, "INSERT INTO task_blocks(task_id, blocks_on, dormant, created_at) VALUES(2, 1, 0, 25)")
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
	if got := rowsOf(turn); got != "[T1:queued:true T4:queued:true T3:queued:true P10:retire]" {
		t.Fatalf("what holds work first, then newest first: %s", got)
	}
	if fmt.Sprint(turn[0]["holds"]) != "[2]" || turn[3]["task"] != nil {
		t.Fatalf("a row keeps what requests.pending says of it: %v", turn[0])
	}
	if got := decidedOf(v); got != "[P11:approved T5]" || v["decided_more"] != false || len(v["later"].([]map[string]any)) != 0 {
		t.Fatalf("decided newest first: %s, more %v, later %v", got, v["decided_more"], v["later"])
	}
	if c := v["counts"].(map[string]any); c["turn"] != 4 || c["new"] == nil {
		t.Fatalf("counts %v", c)
	}
	if p := pending(t, e)["counts"].(map[string]any); p["answer"] != v["counts"].(map[string]any)["turn"] {
		t.Fatalf("the view and requests.pending count the turn alike: %v", p)
	}

	deferNav(t, e, `{"task:4":{"until":"`+stamp(now+3600)+`"}}`)
	v = requestsViewOf(t, e, nil)
	later := v["later"].([]map[string]any)
	if got := rowsOf(v["turn"].([]map[string]any)); got != "[T1:queued:true T3:queued:true P10:retire]" || rowsOf(later) != "[T4:queued:true]" ||
		fmt.Sprint(later[0]["later"]) != "map[until:"+stamp(now+3600)+"]" || v["counts"].(map[string]any)["turn"] != 3 {
		t.Fatalf("a row put off is in later with when it comes back: %s / %s %v", got, rowsOf(later), later)
	}
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(13, 4, 'bob', '<@p1> fyi', 100)")
	if v = requestsViewOf(t, e, nil); rowsOf(v["later"].([]map[string]any)) != "[T4:queued:true]" {
		t.Fatalf("a note on a task put off leaves it in later: %v", v["later"])
	}
	run(t, e, "DELETE FROM task_comments WHERE id = 13")
	deferNav(t, e, `{"task:4":{"until":"`+stamp(now-1)+`"}}`)
	if v = requestsViewOf(t, e, nil); rowsOf(v["later"].([]map[string]any)) != "[]" || v["counts"].(map[string]any)["turn"] != 4 {
		t.Fatalf("its time come, it is back in the turn: %v", v["later"])
	}

	run(t, e, "DELETE FROM task_turns WHERE task_id = 3")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(12, 3, 'p1', 'looks fine', 120)")
	ev(now, "task_turn_pop", "p1", `{"task_id": 3, "agent": "p1", "to": "bob", "comment": 12}`)
	v = requestsViewOf(t, e, nil)
	if got := rowsOf(v["turn"].([]map[string]any)); got != "[T1:queued:true T4:queued:true P10:retire]" || decidedOf(v) != "[T3 P11:approved T5]" {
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
	if got := newOf(requestsViewOf(t, e, nil)); got != "[T1:true T2:false D3:true D5:false D4:true] 3" {
		t.Fatalf("an unread comment, an ended decision: %s", got)
	}
	if got := newOf(requestsViewOf(t, e, map[string]any{"decided_limit": json.Number("1")})); got != "[T1:true T2:false D3:true] 3" {
		t.Fatalf("counts.new counts decisions past the page: %s", got)
	}
	if err := db.SetCursor(e.DB, db.ResultSeenKey("p1", 4), now); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCursor(e.DB, db.SeenKey("p1", 1), 10); err != nil {
		t.Fatal(err)
	}
	if got := newOf(requestsViewOf(t, e, nil)); got != "[T1:false T2:false D3:true D5:false D4:false] 1" {
		t.Fatalf("opened since: %s", got)
	}
}
