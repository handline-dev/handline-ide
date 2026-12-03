package reads

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"

	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskresult"
)

func TestATaskAnswersToTheFounderWhenARequestOfItsCameFromThem(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	for id, requester := range map[int64]string{1: "p1", 2: "amy", 3: "amy", 4: "p1"} {
		run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(?, ?, ?, '"+bob+"', 'b', 'queued', 'task', 1)", id, id, requester)
	}
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', '"+bob+"', 'amy', 1), (2, 'b', '"+bob+"', 'amy', 1), (3, 'c', '"+bob+"', 'cy', 1), (4, 'd', '"+bob+"', 'cy', 1)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, reporter, created_at) VALUES(5, 'e', '"+bob+"', 'amy', 'dee', 1)")
	// task 1 has a founder's request among others; 2 only the opener's; 3 a request of amy's but is opened by cy; 4 has no request at all;
	// 5 has a founder's request too, but its reporter comes first
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(9, 9, 'amy', '"+bob+"', 'b', 'queued', 'task', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 9), (1, 1), (2, 2), (3, 3), (5, 4)")
	want := map[int64]string{1: "p1", 2: "amy", 3: "cy", 4: "cy", 5: "dee"}
	for id, who := range want {
		got, err := e.taskGet(nil, map[string]any{"task": json.Number(strconv.FormatInt(id, 10))})
		if err != nil {
			t.Fatal(err)
		}
		if a := got.(map[string]any)["asker"]; a != who {
			t.Errorf("task.get T%d: asker %v, want %s", id, a, who)
		}
	}
	list, err := e.tasksList(&rpc.Conn{Caller: rpc.Caller{Role: "owner"}}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	seen := 0
	for _, it := range list.(map[string]any)["items"].([]any) {
		m := it.(map[string]any)
		if id, _ := m["id"].(int64); m["asker"] != want[id] {
			t.Errorf("tasks.list T%d: asker %v, want %s", id, m["asker"], want[id])
		}
		seen++
	}
	if seen != 5 {
		t.Errorf("listed %d tasks", seen)
	}
}

func TestATaskGetCarriesWhatItsEndKeptAndWhetherItIsAUITask(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 1, 'p1', 'bob', 'b', 'queued', 'task', 1)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'p1', 1), (2, 'plain', 'bob', 'p1', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1)")
	if err := taskresult.MarkUI(e.DB, 1); err != nil {
		t.Fatal(err)
	}
	if err := taskresult.Save(e.DB, 1, taskresult.Result{Commit: "abc", Branch: "develop", Landed: true, Shots: []taskresult.Shot{{N: 1, Bytes: 9}}}); err != nil {
		t.Fatal(err)
	}
	get := func(id string) map[string]any {
		got, err := e.taskGet(nil, map[string]any{"task": json.Number(id)})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	one := get("1")
	res, _ := one["result"].(map[string]any)
	shots, _ := res["shots"].([]any)
	if one["ui"] != true || res["commit"] != "abc" || res["branch"] != "develop" || res["landed"] != true || len(shots) != 1 || shots[0].(map[string]any)["bytes"] != int64(9) {
		t.Fatalf("%v", one)
	}
	if plain := get("2"); plain["result"] != nil || plain["ui"] != nil {
		t.Fatalf("a task with neither carries nothing extra: %v", plain)
	}
}

func TestATaskGetListsEachAssigneeAndOwnerChange(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'p1', 1)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES
		(10, 'carol', 'edit_task', '{"task_id": 1, "owner": {"old": "al", "new": "bob"}, "reporter": {"old": "p1", "new": "carol"}}'),
		(11, 'p1', 'edit_task', '{"task_id": 1, "title": {"old": "x", "new": "a"}}'),
		(12, 'p1', 'edit_task', '{"task_id": 2, "owner": {"old": "bob", "new": "al"}}')`)
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	as, _ := got.(map[string]any)["assignments"].([]any)
	if len(as) != 2 {
		t.Fatalf("one entry per changed field of this task's edits, none for a title or another task: %v", as)
	}
	a, o := as[0].(map[string]any), as[1].(map[string]any)
	if a["what"] != "assignee" || a["from"] != "al" || a["to"] != "bob" || a["by"] != "carol" ||
		o["what"] != "owner" || o["from"] != "p1" || o["to"] != "carol" {
		t.Fatalf("%v", as)
	}
}

// my_turn is the founder's open tasks that wait on them, one row a task: an answered one, a draft, another's and an ended one are not in it,
// and a task with many messages on it is still one row.
func TestMyTurnListsTheOpenTasksAssignedToTheFounder(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, done_evidence) VALUES"+
		"(1, 'waits', 'p1', 'amy', 1, 'amy', NULL), (3, 'draft', 'p1', 'amy', 1, NULL, NULL), (4, 'amys', 'amy', 'p1', 1, 'p1', NULL), "+
		"(5, 'ended', 'p1', 'amy', 1, 'amy', 'done')")
	run(t, e, "INSERT INTO requests(id, ts, requester, target, body, state, kind, edge_ok) VALUES"+
		"(1, 1, 'amy', 'p1', 'waits', 'landed', 'task', 1), (2, 2, 'amy', 'p1', 'more', 'landed', 'say', 1), (3, 3, 'amy', 'p1', 'and more', 'landed', 'say', 1)")
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1), (1, 2), (1, 3)")
	founder := &rpc.Conn{Caller: rpc.Caller{Role: "owner"}}
	list, err := e.tasksList(founder, map[string]any{"my_turn": true})
	if err != nil {
		t.Fatal(err)
	}
	var ids []any
	for _, it := range list.(map[string]any)["items"].([]any) {
		ids = append(ids, it.(map[string]any)["id"])
	}
	if fmt.Sprint(ids) != "[1]" {
		t.Fatalf("my turn: %v", ids)
	}
	if _, err := e.tasksList(founder, map[string]any{"my_turn": true, "acting": "amy"}); err == nil {
		t.Fatal("my_turn takes no acting")
	}
}

// task.get's events are every event of the task, of whatever kind: the first and last kinds in name order too, which the walk over the
// kinds starts and ends at. They come oldest first, not in the kind order the index hands them out in.
func TestATaskGetHasEveryEventOfTheTaskWhateverItsKind(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'p1', 1)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES
		(10, 'bob', 'zzz_last', '{"task_id": 1}'),
		(11, 'bob', 'aaa_first', '{"task_id": 1}'),
		(12, 'bob', 'task_new', '{"task_id": 2}'),
		(13, 'bob', 'mid_kind', 'not json'),
		(14, 'bob', 'task_new', '{"task_id": 1}')`)
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	evs, _ := got.(map[string]any)["events"].([]any)
	var kinds []string
	for _, ev := range evs {
		kinds = append(kinds, ev.(map[string]any)["type"].(string))
	}
	if strings.Join(kinds, " ") != "zzz_last aaa_first task_new" {
		t.Fatalf("%v", kinds)
	}
}

func TestATaskGetFindsTheTasksEventsByIndexNotAScanOfEveryEvent(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	rows, err := query(e.DB, "EXPLAIN QUERY PLAN "+taskEventsSQL, 1)
	if err != nil {
		t.Fatal(err)
	}
	var plan []string
	for _, r := range rows {
		plan = append(plan, r.str("detail"))
	}
	all := strings.Join(plan, "\n")
	if !strings.Contains(all, "events_kind_task") || slices.Contains(plan, "SCAN events") {
		t.Fatalf("%s", all)
	}
}

func TestATaskGetAndTheTaskListSayWhatTheTaskSpent(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'a', 'bob', 'p1', 1), (2, 'b', 'bob', 'p1', 1)")
	// A million haiku input tokens is a dollar.
	run(t, e, "INSERT INTO token_calls(account, session, req, ts, model, cwd, inp, cc, cr, out, thinking, agent, task_id) "+
		"VALUES('g', 's', 'r1', 100, 'claude-haiku-5-5', '/w', 1000000, 0, 0, 0, 0, 'bob', 1), ('g', 's', 'r2', 160, 'claude-haiku-5-5', '/w', 2000000, 0, 0, 0, 0, 'bob', 1)")
	got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	one := got.(map[string]any)
	spend, _ := one["spend"].(map[string]any)
	if one["spent_usd"] != 3.0 || spend["minutes"] != 1.0 || spend["by_agent"].(map[string]float64)["bob"] != 3 {
		t.Fatalf("%v %v", one["spent_usd"], spend)
	}
	list, err := e.tasksList(&rpc.Conn{Caller: rpc.Caller{Role: "owner"}}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	spent := map[any]any{}
	for _, it := range list.(map[string]any)["items"].([]any) {
		spent[it.(map[string]any)["id"]] = it.(map[string]any)["spent_usd"]
	}
	if spent[int64(1)] != 3.0 || spent[int64(2)] != nil {
		t.Fatalf("%v", spent)
	}
}

// A task carries its assignee's usual cost, the median of the tasks it finished this week, and whether it runs past cost_ask_times times
// that (never while the setting is 0), with the holder's reason.
func TestATaskSaysItsUsualCostAndWhetherItRunsAbove(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	now := time.Now().Unix()
	run(t, e, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at, done_evidence, cost_reason) VALUES"+
		"(1, 'a', 'bob', 'p1', 1, NULL, NULL, 'rebuilt every screen'), (3, 'c', 'bob', 'p1', 1, %d, 'x', NULL), (4, 'd', 'bob', 'p1', 1, %d, 'x', NULL)", now-60, now-60))
	run(t, e, "INSERT INTO token_calls(account, session, req, ts, model, cwd, inp, cc, cr, out, thinking, agent, task_id) VALUES"+
		"('g', 's', 'r1', 100, 'claude-haiku-5-5', '/w', 3000000, 0, 0, 0, 0, 'bob', 1), ('g', 's', 'r3', 110, 'claude-haiku-5-5', '/w', 1000000, 0, 0, 0, 0, 'bob', 3), "+
		"('g', 's', 'r4', 120, 'claude-haiku-5-5', '/w', 1000000, 0, 0, 0, 0, 'bob', 4)")
	get := func() map[string]any {
		got, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
		if err != nil {
			t.Fatal(err)
		}
		return got.(map[string]any)
	}
	if one := get(); one["usual_usd"] != 1.0 || one["above"] != false || one["cost_reason"] != "rebuilt every screen" {
		t.Fatalf("off: %v %v %v", one["usual_usd"], one["above"], one["cost_reason"])
	}
	if err := os.WriteFile(paths.ConfigFile(e.Home), []byte("cost_ask_times: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if one := get(); one["above"] != true {
		t.Fatalf("3 over 2 times 1: %v", one["above"])
	}
	list, err := e.tasksList(&rpc.Conn{Caller: rpc.Caller{Role: "owner"}}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range list.(map[string]any)["items"].([]any) {
		if m := it.(map[string]any); m["id"] == int64(1) && (m["above"] != true || m["usual_usd"] != 1.0) {
			t.Fatalf("list: %v", m)
		}
	}
	if Above(nil, 1, 2) || Above(&usage.Spend{USD: 5}, 0, 2) || Above(&usage.Spend{USD: 5}, 1, 0) || Above(&usage.Spend{USD: 2}, 1, 2) {
		t.Fatal("above")
	}
}
