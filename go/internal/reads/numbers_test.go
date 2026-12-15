package reads

import (
	"fmt"
	"testing"
	"time"
)

func numbersDays(t *testing.T, e *Env, now time.Time, days int) []map[string]any {
	t.Helper()
	got, err := e.numbers(now, days)
	if err != nil {
		t.Fatal(err)
	}
	var out []map[string]any
	for _, d := range got["days"].([]any) {
		out = append(out, d.(map[string]any))
	}
	return out
}

// Each wait put on the person is one decision on the day it was put, by its need: a turn on a Ready is an approval, any other turn a
// decision, an ask in a comment a question unless a turn of that comment counted it, a prompt its agent's
// person's and an agent's proposal the owner's. A Ready
// the land gate approved itself, a turn to an agent, a say, the person's own todo and their own proposal are none; every need the turn
// counts by has a source.
func TestDecisionsAreTheWaitsPutOnThePersonByNeed(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	day := time.Date(2026, 12, 3, 0, 0, 0, 0, time.Local)
	at, before := day.Add(9*time.Hour).Unix(), day.Add(-time.Hour).Unix()
	ev := func(ts int64, agent, kind, payload string) {
		run(t, e, fmt.Sprintf("INSERT INTO events(ts, agent, kind, payload) VALUES(%d, '%s', '%s', '%s')", ts, agent, kind, payload))
	}
	ev(at, "a1", "task_ready", `{"task_id": 1, "comment": 10}`)
	ev(at, "a1", "task_turn_push", `{"task_id": 1, "to": "p1", "comment": 10}`)
	ev(at, "a1", "task_turn_push", `{"task_id": 2, "to": "p1", "comment": 11}`)
	ev(at, "a1", "task_turn_push", `{"task_id": 2, "to": "a2", "comment": 12}`)
	ev(before, "a1", "task_turn_push", `{"task_id": 3, "to": "p1", "comment": 13}`)
	ev(at, "a1", "task_ready", `{"task_id": 4, "comment": 14}`)
	ev(at, "auto", "task_verdict", `{"task_id": 4, "verdict": "ok"}`)
	ev(at, "a1", "rpc_write", `{"method": "proposal.propose", "actor": {"kind": "agent", "key": "a1"}}`)
	ev(at, "p1", "rpc_write", `{"method": "proposal.propose", "actor": {"kind": "owner", "key": "p1"}}`)
	ev(at, "a1", "rpc_write", `{"method": "task.comment", "actor": {"kind": "agent", "key": "a1"}}`)
	run(t, e, fmt.Sprintf("INSERT INTO requests(ts, requester, target, body, kind, comment_id) VALUES(%[1]d, 'a1', 'p1', 'which one?', NULL, 20), "+
		"(%[1]d, 'a1', 'p1', 'same as the turn', NULL, 11), (%[1]d, 'a1', 'p1', 'fyi', 'say', NULL), (%[1]d, 'p1', 'p1', 'my todo', 'task', NULL), "+
		"(%[1]d, 'a1', 'p1', 'a task for you', 'task', NULL)", at))
	run(t, e, fmt.Sprintf("INSERT INTO prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES"+
		"('a1', 'permission', 'f1', 'Bash', '[]', '{}', %[1]d, %[1]d), ('a2', 'question', 'f2', 'Pick', '[]', '{}', %[1]d, %[1]d), ('a9', 'permission', 'f9', 'Bash', '[]', '{}', %[1]d, %[1]d)", at))
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(9, 'Kim', 'member', 0)")
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(9, 'shop', '', 0)")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(9, 9, 'ui', 'p9', 0)")
	days := numbersDays(t, e, day.Add(15*time.Hour), 1)
	want := map[string]any{NeedApproval: 1, NeedDecision: 3, NeedQuestion: 1, NeedPermission: 1, NeedProposal: 1}
	if d := days[0]; fmt.Sprint(d["by"]) != fmt.Sprint(want) || d["decisions"] != 7 || d["day"] != "2026-12-03" {
		t.Fatalf("%v", d)
	}
	for _, n := range needs {
		if waitSources[n] == "" || want[n] == 0 {
			t.Fatalf("need %s has no source of decisions", n)
		}
	}
	// a prompt reaches its agent's person, a proposal only the owner
	other := numbersDays(t, e.For("p9"), day.Add(15*time.Hour), 1)
	if fmt.Sprint(other[0]["by"]) != fmt.Sprint(map[string]any{NeedApproval: 0, NeedDecision: 0, NeedQuestion: 0, NeedPermission: 1, NeedProposal: 0}) {
		t.Fatalf("%v", other[0])
	}
}

// A day's cost is the median list-price cost, children included, of the tasks finished in it that any call was charged to; one with
// no call, a discarded one and another day's are left out, and a day with none has no cost.
func TestCostIsTheMedianOfTheTasksFinishedThatDay(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	day := time.Date(2026, 11, 13, 0, 0, 0, 0, time.Local)
	at := day.Add(10 * time.Hour).Unix()
	run(t, e, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at, done_evidence, discarded_at, parent_task) VALUES"+
		"(1, 'a', 'bob', 'p1', 1, %[1]d, 'x', NULL, NULL), (2, 'b', 'bob', 'p1', 1, %[1]d, 'x', NULL, NULL), (3, 'child of b', 'bob', 'p1', 1, NULL, NULL, NULL, 2), "+
		"(4, 'no calls', 'bob', 'p1', 1, %[1]d, 'x', NULL, NULL), (5, 'dropped', 'bob', 'p1', 1, %[1]d, 'x', %[1]d, NULL), (6, 'c', 'bob', 'p1', 1, %[1]d, 'x', NULL, NULL)", at))
	run(t, e, fmt.Sprintf("INSERT INTO token_calls(account, session, req, ts, model, cwd, inp, cc, cr, out, thinking, agent, task_id) VALUES"+
		"('g', 's', 'r1', %[1]d, 'claude-haiku-5-5', '/w', 1000000, 0, 0, 0, 0, 'bob', 1), ('g', 's', 'r2', %[1]d, 'claude-haiku-5-5', '/w', 2000000, 0, 0, 0, 0, 'bob', 2), "+
		"('g', 's', 'r3', %[1]d, 'claude-haiku-5-5', '/w', 2000000, 0, 0, 0, 0, 'bob', 3), ('g', 's', 'r4', %[1]d, 'claude-haiku-5-5', '/w', 9000000, 0, 0, 0, 0, 'bob', 5), "+
		"('g', 's', 'r5', %[1]d, 'claude-haiku-5-5', '/w', 7000000, 0, 0, 0, 0, 'bob', 6)", at))
	days := numbersDays(t, e, day.Add(15*time.Hour), 2)
	if days[1]["finished"] != 3 || days[1]["median_usd"] != 4.0 || days[0]["finished"] != 0 || days[0]["median_usd"] != nil {
		t.Fatalf("%v", days)
	}
}

// A day's machines are the distinct machines its calls name; a day whose calls name none has no count, and the working machines are the
// nodes set to work now.
func TestMachinesAreTheNodesThatMadeCallsThatDay(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	day := time.Date(2026, 10, 23, 0, 0, 0, 0, time.Local)
	at, before := day.Add(10*time.Hour).Unix(), day.Add(-time.Hour).Unix()
	run(t, e, fmt.Sprintf("INSERT INTO token_calls(account, session, req, ts, model, cwd, inp, cc, cr, out, thinking, agent, node) VALUES"+
		"('g', 's', 'r1', %[1]d, 'm', '/w', 1, 0, 0, 0, 0, 'bob', 'n1'), ('g', 's', 'r2', %[1]d, 'm', '/w', 1, 0, 0, 0, 0, 'bob', 'n2'), "+
		"('g', 's', 'r3', %[1]d, 'm', '/w', 1, 0, 0, 0, 0, 'bob', 'n1'), ('g', 's', 'r4', %[1]d, 'm', '/w', 1, 0, 0, 0, 0, 'bob', ''), "+
		"('g', 's', 'r5', %[2]d, 'm', '/w', 1, 0, 0, 0, 0, 'bob', '')", at, before))
	run(t, e, "INSERT INTO nodes(id, joined_at, working) VALUES('n1', 1, 1), ('n2', 1, 1), ('n3', 1, 0)")
	got, err := e.numbers(day.Add(15*time.Hour), 2)
	if err != nil {
		t.Fatal(err)
	}
	days := got["days"].([]any)
	if days[0].(map[string]any)["machines"] != nil || days[1].(map[string]any)["machines"] != int64(2) || got["working_machines"] != int64(2) {
		t.Fatalf("%v", got)
	}
	// a past day is kept numbersKeepS, then read again
	run(t, e, fmt.Sprintf("INSERT INTO token_calls(account, session, req, ts, model, cwd, inp, cc, cr, out, thinking, agent, node) VALUES"+
		"('g', 's', 'r6', %d, 'm', '/w', 1, 0, 0, 0, 0, 'bob', 'n3')", before))
	if d := numbersDays(t, e, day.Add(15*time.Hour+numbersKeepS*time.Second-time.Second), 2); d[0]["machines"] != nil {
		t.Fatalf("kept: %v", d[0])
	}
	if d := numbersDays(t, e, day.Add(15*time.Hour+numbersKeepS*time.Second), 2); d[0]["machines"] != int64(1) {
		t.Fatalf("read again: %v", d[0])
	}
}
