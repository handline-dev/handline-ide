package reads

import (
	"fmt"
	"github.com/handline/handline/go/kit/storetest"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/transcript"
)

// plan writes a plan call of agent at second at, the steps given as "status:text".
func plan(t *testing.T, e *Env, agent string, seq, at int64, tool string, steps ...string) {
	t.Helper()
	list := ""
	for i, s := range steps {
		status, text, _ := cutColon(s)
		if i > 0 {
			list += ","
		}
		if tool == "update_plan" {
			list += fmt.Sprintf(`{"step":%q,"status":%q}`, text, status)
		} else {
			list += fmt.Sprintf(`{"content":%q,"status":%q}`, text, status)
		}
	}
	key := "todos"
	if tool == "update_plan" {
		key = "plan"
	}
	run(t, e, `INSERT INTO `+storetest.TranscriptEvents(t, e.DB)+`(agent, seq, at, kind, item, body) VALUES(?, ?, ?, 'tool_use', NULL, ?)`, agent, seq, at,
		fmt.Sprintf(`{"tool_use":{"id":"u%d","tool":%q,"input":{%q:[%s]}}}`, seq, tool, key, list))
}

func cutColon(s string) (before, after string, ok bool) {
	for i := range s {
		if s[i] == ':' {
			return s[:i], s[i+1:], true
		}
	}
	return s, "", false
}

func turnEdge(t *testing.T, e *Env, agent, kind string, at int64) {
	t.Helper()
	run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(?, ?, ?, '{}')", at, agent, kind)
}

func plansOf(t *testing.T, e *Env, agent string) []map[string]any {
	t.Helper()
	_, items := chatOf(t, e, agent)
	var out []map[string]any
	for _, it := range items {
		if it["kind"] == "plan" || it["tool"] == "TodoWrite" || it["tool"] == "update_plan" {
			out = append(out, it)
		}
	}
	return out
}

func TestAPlanCallOfATurnIsOnePlanItemThatALaterCallReplacesInPlace(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	turnEdge(t, e, bob, "UserPromptSubmit", 1000)
	plan(t, e, bob, 1, 1001, "TodoWrite", "in_progress:read", "pending:write")
	plan(t, e, bob, 2, 1005, "TodoWrite", "in_progress:read", "pending:write", "pending:test")
	plan(t, e, bob, 3, 1009, "TodoWrite", "completed:read", "in_progress:write", "pending:test")
	turnEdge(t, e, bob, "Stop", 1010)
	turnEdge(t, e, bob, "UserPromptSubmit", 1020)
	plan(t, e, bob, 4, 1021, "TodoWrite", "in_progress:ship")

	items := plansOf(t, e, bob)
	if len(items) != 2 {
		t.Fatalf("one plan item per turn: %v", items)
	}
	first, second := items[0], items[1]
	steps, _ := first["steps"].([]map[string]any)
	if first["kind"] != "plan" || len(steps) != 3 || steps[0]["status"] != "completed" || steps[1]["text"] != "write" || steps[1]["status"] != "in_progress" {
		t.Fatalf("the turn's last call gives the steps: %v", first)
	}
	if first["id"] != transcript.ItemID(1001, transcript.ItemTool, 1) || first["at"] != ts(int64(1001)) {
		t.Fatalf("the first call of the turn gives the id: %v", first)
	}
	if first["started_at"] != ts(int64(1009)) {
		t.Fatalf("started_at is when the step went in progress: %v", first)
	}
	if second["kind"] != "plan" || second["id"] != transcript.ItemID(1021, transcript.ItemTool, 4) || second["started_at"] != ts(int64(1021)) {
		t.Fatalf("the next turn is a new item: %v", second)
	}
}

func TestAStepKeptInProgressKeepsItsStartAndAPlanWithNoneInProgressHasNone(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	turnEdge(t, e, bob, "UserPromptSubmit", 1000)
	plan(t, e, bob, 1, 1002, "update_plan", "in_progress:a", "pending:b")
	plan(t, e, bob, 2, 1008, "update_plan", "in_progress:a", "pending:b", "pending:c")
	if items := plansOf(t, e, bob); len(items) != 1 || items[0]["started_at"] != ts(int64(1002)) {
		t.Fatalf("%v", items)
	}
	plan(t, e, bob, 3, 1012, "update_plan", "completed:a", "completed:b", "completed:c")
	if items := plansOf(t, e, bob); len(items) != 1 || items[0]["started_at"] != nil {
		t.Fatalf("%v", items)
	}
}

func TestALiveCallOfATurnChangesTheTurnsWholeItem(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	turnEdge(t, e, bob, "UserPromptSubmit", 1000)
	plan(t, e, bob, 1, 1001, "TodoWrite", "in_progress:read", "pending:write")
	plan(t, e, bob, 2, 1005, "TodoWrite", "completed:read", "in_progress:write")
	lines, open, err := (&LiveChat{e: e, parts: map[string]*parts{}}).Transcript(bob, []int64{2})
	if err != nil || len(lines) != 1 || len(open) != 0 {
		t.Fatalf("%v %v %v", lines, open, err)
	}
	got := lines[0]
	if got.ID != transcript.ItemID(1001, transcript.ItemTool, 1) || got.Line["kind"] != "plan" || got.Line["started_at"] != ts(int64(1005)) {
		t.Fatalf("the same id as the turn's first call: %+v", got)
	}
}

func TestATasksCountIsItsAgentsPlanOfTheCurrentTurnElseItsProgressNote(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	if err := db.SetTaskTodo(e.DB, 7, &db.TaskTodo{By: bob, Done: 1, Total: 5, Current: "noted"}); err != nil {
		t.Fatal(err)
	}
	tasks := []row{{"id": int64(7), "acting": bob}}
	count := func() (taskTodo, bool) {
		t.Helper()
		got, err := e.openTodos(tasks)
		if err != nil {
			t.Fatal(err)
		}
		todo, ok := got[7]
		return todo, ok
	}
	if todo, _ := count(); todo.Done != 1 || todo.Total != 5 || todo.Current != "noted" || todo.Index != 0 {
		t.Fatalf("no plan: the progress note's count: %+v", todo)
	}
	turnEdge(t, e, bob, "UserPromptSubmit", 1000)
	plan := db.PlanTodo{Done: 2, Total: 4, Current: "write", Index: 3, At: 1005}
	if err := db.SetPlanTodo(e.DB, bob, &plan); err != nil {
		t.Fatal(err)
	}
	if todo, _ := count(); todo.Done != 2 || todo.Total != 4 || todo.Current != "write" || todo.Index != 3 || todo.UpdatedAt != 1005 {
		t.Fatalf("a plan of this turn: %+v", todo)
	}
	if w := (taskTodo{Done: 2, Total: 4, Current: "write", Index: 3}).wire(); w["index"] != 3 {
		t.Fatalf("%v", w)
	}
	turnEdge(t, e, bob, "Stop", 1010)
	if todo, _ := count(); todo.Done != 1 || todo.Total != 5 || todo.Index != 0 {
		t.Fatalf("the turn ended: the progress note's count again: %+v", todo)
	}
	tasks[0]["acting"] = "someone-else"
	if _, ok := count(); ok {
		t.Fatal("a count of another agent is the working one's")
	}
}
