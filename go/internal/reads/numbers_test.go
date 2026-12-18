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

// A visit is the person's writes until a quiet longer than 30 minutes: a gap of exactly 30 keeps it.
func TestAVisitEndsAfterThirtyQuietMinutes(t *testing.T) {
	t.Parallel()
	if got := fmt.Sprint(visitsOf([]int64{0, 1800, 3601, 3602})); got != "[{0 1800} {3601 3602}]" {
		t.Fatal(got)
	}
}

// A wait is a turn pushed to the person until the next pop of their turn on that task, the first push first, or their handoff of it,
// and still open with neither; another's turn is none. A day has the waits ended in it, split by whether the visit they were pushed in
// answered them, the visits begun in it that answered one, with what was waiting as each began that had one and the share of that
// answered in it, and the share of its finished tasks never turned to the person.
func TestWaitsArePairedTurnsAndVisitsAnswerThem(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	day := time.Date(2026, 12, 10, 0, 0, 0, 0, time.Local)
	at := func(h, m int) int64 { return day.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute).Unix() }
	ev := func(ts int64, agent, kind, payload string) {
		run(t, e, fmt.Sprintf("INSERT INTO events(ts, agent, kind, payload) VALUES(%d, '%s', '%s', '%s')", ts, agent, kind, payload))
	}
	push := func(ts, task int64, to string) {
		ev(ts, "a1", "task_turn_push", fmt.Sprintf(`{"task_id": %d, "to": "%s"}`, task, to))
	}
	pop := func(ts, task int64, whose string) {
		ev(ts, "p1", "task_turn_pop", fmt.Sprintf(`{"task_id": %d, "agent": "%s"}`, task, whose))
	}
	push(at(-4, 0), 6, "p1")
	push(at(21, 0), 3, "p1")
	push(at(11, 30), 10, "p1")
	push(at(18, 1), 11, "p1")
	push(at(20, 1), 12, "p1")
	push(at(8, 0), 1, "p1")
	push(at(8, 30), 5, "a2")
	push(at(9, 10), 2, "p1")
	push(at(10, 0), 4, "p1")
	push(at(11, 0), 7, "p1")
	push(at(12, 0), 7, "p1")
	for _, w := range []int64{at(9, 0), at(9, 20), at(9, 50), at(14, 0), at(14, 10), at(18, 0), at(18, 5), at(20, 0), at(20, 2)} {
		ev(w, "p1", "rpc_write", `{"method": "task.seen"}`)
	}
	ev(at(12, 0), "a1", "rpc_write", `{"method": "task.comment"}`)
	pop(at(9, 20), 1, "p1")
	pop(at(9, 30), 1, "a2")
	pop(at(9, 50), 2, "p1")
	pop(at(14, 0), 6, "p1")
	pop(at(14, 10), 4, "p1")
	pop(at(14, 10), 7, "p1")
	ev(at(14, 5), "p1", "task_handoff", `{"task_id": 10, "from": "p1", "to": "a3"}`)
	pop(at(15, 0), 7, "p1")
	pop(at(18, 5), 11, "p1")
	pop(at(20, 2), 12, "p1")
	run(t, e, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at, done_evidence, discarded_at) VALUES"+
		"(1, 'a', 'bob', 'p1', 1, %[1]d, 'x', NULL), (5, 'b', 'bob', 'p1', 1, %[1]d, 'x', NULL), (8, 'c', 'bob', 'p1', 1, %[1]d, 'x', NULL), "+
		"(9, 'd', 'bob', 'p1', 1, %[1]d, 'x', %[1]d)", at(15, 0)))
	d := numbersDays(t, e, day.Add(22*time.Hour), 1)[0]
	min := func(m int64) int64 { return m * 60 }
	want := fmt.Sprint(map[string]any{"count": 3, "median_s": min(4)}, map[string]any{"count": 6, "median_s": min(180)},
		map[string]any{"count": 4, "median_s": min(5), "waiting_median": int64(2), "answered_share": 0.5}, min(155), 2.0/3)
	if got := fmt.Sprint(d["waits_in_visit"], d["waits_later"], d["visits"], d["wait_median_s"], d["unasked_share"]); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
