package reads

import (
	"fmt"
	"reflect"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestRequestsDecidedIncludesReadyVerdicts(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	comment := func(task int64, by, text string) int64 {
		id, err := db.AddComment(e.DB, task, by, text)
		must(err)
		return id
	}
	pop := func(task int64, outcome string, note int64) {
		_, _, ok, err := db.PopTurn(e.DB, task, "p1", outcome, "", 0, note)
		must(err)
		if !ok {
			t.Fatalf("task %d has no turn", task)
		}
	}
	for task := int64(1); task <= 7; task++ {
		run(t, e, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(%d, 'work', 'bob', 'p1', 1)", task))
	}
	for _, task := range []int64{1, 2, 3, 5} {
		ready := comment(task, "bob", "Review this change.")
		if task != 5 {
			must(db.PushTurn(e.DB, task, db.Turn{Agent: "p1", By: "bob", Since: 1, Comment: ready}))
		}
		must(db.AddReady(e.DB, task, "bob", "lander", ready))
	}
	pop(1, db.TurnPass, 0)
	must(db.AddVerdict(e.DB, 1, "p1", db.VerdictOK, 0))
	addAgent(t, e, "lander", "")
	run(t, e, "UPDATE tasks SET owner = 'lander' WHERE id = 1")
	pop(2, db.TurnPass, 0)
	must(db.AddVerdict(e.DB, 2, "p1", db.VerdictOK, comment(2, "p1", "Looks good.")))
	note := comment(3, "p1", "Tighten the spacing.")
	must(db.AddVerdict(e.DB, 3, "p1", db.VerdictRedo, note))
	pop(3, db.TurnSendBack, note)
	must(db.PushTurn(e.DB, 4, db.Turn{Agent: "p1", By: "bob", Since: 1, Ask: "Which color?"}))
	pop(4, db.TurnSendBack, comment(4, "p1", "Blue."))
	must(db.AddVerdict(e.DB, 5, db.AutoVerdictBy, db.VerdictOK, 0))
	must(db.AddVerdict(e.DB, 5, "p1", db.VerdictRedo, comment(5, "p1", "Change the automatic approval.")))
	must(db.PushTurn(e.DB, 6, db.Turn{Agent: "p1", By: "bob", Since: 1, OnPass: db.TurnOnPassDone}))
	_, err := db.ClearTurns(e.DB, 6, "p1", db.TurnPass)
	must(err)
	_, err = db.AddEvent(e.DB, "p1", "task_turn_pop", db.KV{K: "task_id", V: 7},
		db.KV{K: "agent", V: "p1"}, db.KV{K: "comment", V: comment(7, "p1", "Yes.")})
	must(err)

	view := requestsViewOf(t, e, nil)
	decisions := view["decided"].([]map[string]any)
	if len(decisions) != 5 {
		t.Fatalf("decisions = %v", decisions)
	}
	asks := []string{"Review this change.", "Review this change.", "Review this change.", "Which color?"}
	answers := []string{"", "Looks good.", "Tighten the spacing.", "Blue."}
	verdicts := []string{"approved", "approved", "sent_back", ""}
	tasks, err := e.Tasks([]int64{1, 2, 3, 4, 5, 6, 7})
	must(err)
	for _, row := range decisions {
		task := row["task"].(map[string]any)
		id := num(task["id"])
		decision := task["decided"].(map[string]any)
		if id == 7 {
			want := map[string]any{"at": row["at"], "ask": "", "answer": "Yes."}
			if !reflect.DeepEqual(decision, want) {
				t.Errorf("decision without an ask event = %v, want %v", decision, want)
			}
			continue
		}
		if id == 1 && task["to"] != "lander" {
			t.Errorf("approved task assignee = %v, want lander", task["to"])
		}
		index := int(id - 1)
		if index < 0 || index >= len(asks) {
			t.Fatalf("unexpected decision: %v", row)
		}
		want := map[string]any{"at": row["at"], "ask": asks[index], "asked_by": "bob", "answer": answers[index]}
		if verdicts[index] != "" {
			want["verdict"] = verdicts[index]
		}
		if !reflect.DeepEqual(decision, want) || !reflect.DeepEqual(tasks[id]["decided"], want) {
			t.Errorf("task %d: requests %v, task %v, want %v", id, decision, tasks[id]["decided"], want)
		}
	}
	for _, id := range []int64{5, 6} {
		if tasks[id]["decided"] != nil {
			t.Errorf("task %d: unexpected decision %v", id, tasks[id]["decided"])
		}
	}
}

// A task says whether it is a founder request of its own and the founder's newest decision on it (a turn of his given back with a comment);
// tasks.list keeps only the founder's requests, or only the tasks he decided on since a time, closed ones too.
func TestATaskCarriesMyRequestAndTheFoundersNewestDecision(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request, done_evidence, done_at) VALUES(1, 'mine', 'bob', 'p1', 1, 1, 'ok', 300)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, request) VALUES(2, 'under mine', 'bob', 'bob', 1, 1), (3, 'own', 'bob', 'bob', 1, NULL)")
	run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(9, 1, 'p1', 'old answer', 40), (10, 1, 'bob', 'A or B?', 90), "+
		"(11, 1, 'p1', 'A', 200), (12, 2, 'bob', 'done', 60)")
	ev := func(ts int, kind, agent, payload string) {
		run(t, e, fmt.Sprintf("INSERT INTO events(ts, agent, kind, payload) VALUES(%d, '%s', '%s', '%s')", ts, agent, kind, payload))
	}
	ev(30, "task_turn_push", "bob", `{"task_id": 1, "to": "p1", "ask": "old ask"}`)
	ev(50, "task_turn_pop", "p1", `{"task_id": 1, "agent": "p1", "to": "bob", "comment": 9}`)
	ev(100, "task_turn_push", "bob", `{"task_id": 1, "to": "p1", "ask": "", "comment": 10}`)
	ev(200, "task_turn_pop", "p1", `{"task_id": 1, "agent": "p1", "to": "bob", "comment": 11}`)
	ev(210, "task_turn_pop", "bob", `{"task_id": 2, "agent": "bob", "to": "p1", "comment": 12}`) // an agent's pass is no decision
	ev(220, "task_turn_pop", "p1", `{"task_id": 3, "agent": "p1", "to": "bob"}`)                 // nor one with no comment
	ev(230, "task_turn_pop", "p1", `{"task_id": 3, "agent": "bob", "to": "amy", "comment": 12}`) // nor the founder giving back bob's turn
	got, err := e.Tasks([]int64{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"at": ts(int64(200)), "ask": "A or B?", "asked_by": "bob", "answer": "A"}
	if d, _ := got[1]["decided"].(map[string]any); fmt.Sprint(d) != fmt.Sprint(want) || got[1]["my_request"] != true {
		t.Errorf("T1: decided %v my_request %v", got[1]["decided"], got[1]["my_request"])
	}
	for _, id := range []int64{2, 3} {
		if got[id]["decided"] != nil || got[id]["my_request"] != false {
			t.Errorf("T%d: decided %v my_request %v", id, got[id]["decided"], got[id]["my_request"])
		}
	}
	founder := &rpc.Conn{Caller: rpc.Caller{Role: "owner"}}
	for _, c := range []struct {
		params map[string]any
		want   string
	}{
		{map[string]any{"my_requests": true, "all": true}, "[1]"},
		{map[string]any{"my_requests": true}, "[]"}, // T1 is done
		{map[string]any{"decided_since": "1970-01-01T00:03:00Z"}, "[1]"},
		{map[string]any{"decided_since": "1970-01-01T00:03:30Z"}, "[]"},
	} {
		list, err := e.tasksList(founder, c.params)
		if err != nil {
			t.Fatal(err)
		}
		var ids []any
		for _, it := range list.(map[string]any)["items"].([]any) {
			ids = append(ids, it.(map[string]any)["id"])
		}
		if s := fmt.Sprint(ids); s != c.want && !(c.want == "[]" && ids == nil) {
			t.Errorf("%v: %s, want %s", c.params, s, c.want)
		}
	}
}
