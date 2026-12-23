package transcript

import (
	"encoding/json"
	"testing"

	"github.com/handline/handline/go/data/db"
)

func TestAClaudeAndACodexPlanCallAreReadAsSteps(t *testing.T) {
	board := newRows(t)
	claude := `{"type":"assistant","timestamp":"2026-01-01T00:00:10Z","message":{"content":[{"type":"tool_use","id":"t1","name":"TodoWrite",` +
		`"input":{"todos":[{"content":"read","status":"completed","activeForm":"Reading"},{"content":"write","status":"in_progress","activeForm":"Writing"},` +
		`{"content":"test","status":"later"},{"content":"  ","status":"pending"}]}}]}}`
	codex := `{"type":"event_msg","timestamp":"2026-01-01T00:00:20Z","payload":{"type":"plan_update","explanation":"why","plan":[` +
		`{"step":"one","status":"completed"},{"step":"two","status":"pending"}]}}`
	for agent, line := range map[string]string{"claude": claude, "codex": codex} {
		if err := RecordUnder(board.DB, agent, "", []byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := board.tools("claude", ToolWindow{Limit: 10})
	want := []PlanStep{{"read", "completed"}, {"write", "in_progress"}, {"test", "pending"}}
	if err != nil || len(got) != 1 || got[0].Name != "TodoWrite" || len(got[0].Steps) != 3 || got[0].Steps[0] != want[0] || got[0].Steps[1] != want[1] || got[0].Steps[2] != want[2] {
		t.Fatalf("claude: %+v, %v", got, err)
	}
	got, err = board.tools("codex", ToolWindow{Limit: 10})
	if err != nil || len(got) != 1 || got[0].Name != "update_plan" || len(got[0].Steps) != 2 || got[0].Steps[1] != (PlanStep{"two", "pending"}) {
		t.Fatalf("codex: %+v, %v", got, err)
	}
	plans, err := db.PlanTodos(board.DB, []string{"claude", "codex"})
	if err != nil || plans["claude"].Total != 3 || plans["claude"].Done != 1 || plans["claude"].Current != "write" || plans["claude"].Index != 2 ||
		plans["claude"].At != 1767225610 || plans["codex"].Total != 2 || plans["codex"].Done != 1 || plans["codex"].Index != 0 {
		t.Fatalf("counts: %+v, %v", plans, err)
	}
}

func TestASubagentsPlanIsNoPlanAndAnEmptyOneClearsTheCount(t *testing.T) {
	board := newRows(t)
	write := func(parent string, todos any) {
		t.Helper()
		line, _ := json.Marshal(map[string]any{"type": "assistant", "isSidechain": parent != "", "timestamp": "2026-01-01T00:00:10Z", "message": map[string]any{
			"content": []any{map[string]any{"type": "tool_use", "id": "t" + parent, "name": "TodoWrite", "input": map[string]any{"todos": todos}}}}})
		if err := RecordUnder(board.DB, "bob", parent, line); err != nil {
			t.Fatal(err)
		}
	}
	one := []any{map[string]any{"content": "a", "status": "pending"}}
	write("sub", one)
	if plans, _ := db.PlanTodos(board.DB, []string{"bob"}); len(plans) != 0 {
		t.Fatalf("a subagent's plan counts: %+v", plans)
	}
	got, _ := board.tools("bob", ToolWindow{Limit: 10, Plan: true})
	if len(got) != 0 {
		t.Fatalf("a subagent's call is no plan call: %+v", got)
	}
	write("", one)
	if plans, _ := db.PlanTodos(board.DB, []string{"bob"}); plans["bob"].Total != 1 {
		t.Fatalf("plans: %+v", plans)
	}
	write("", []any{})
	if plans, _ := db.PlanTodos(board.DB, []string{"bob"}); len(plans) != 0 {
		t.Fatalf("an empty plan leaves a count: %+v", plans)
	}
}
