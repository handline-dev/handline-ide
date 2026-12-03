package taskwrites

import (
	"fmt"
	"strings"
	"testing"
)

// The agent that holds a task keeps one line on why it costs what it does; another agent is refused, two lines are bad_request, and an
// empty reason clears it.
func TestTheHolderSaysWhyATaskCostsWhatItDoes(t *testing.T) {
	t.Parallel()
	db, mk := discardEnv(t)
	exec(t, db, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'costly', 'manager', 'gp', 1)")
	n := 0
	reason := func(as, text string) string {
		n++
		r := call(t, mk(as), requestLine("task.reason", n, fmt.Sprintf(`"task":1,"reason":%q,`, text), fmt.Sprintf("r%d", n)))[0]
		if why := refusalOf(r); why != "" {
			return why
		}
		return fmt.Sprint(r["result"].(map[string]any)["said"])
	}
	kept := func() string {
		var s any
		if err := db.QueryRow("SELECT cost_reason FROM tasks WHERE id = 1").Scan(&s); err != nil {
			t.Fatal(err)
		}
		return fmt.Sprint(s)
	}
	if got := reason("manager", "  every screen rebuilt  "); !strings.Contains(got, "kept") || kept() != "every screen rebuilt" {
		t.Fatalf("%q, kept %q", got, kept())
	}
	if got := reason("worker", "not mine"); !strings.HasPrefix(got, "refused") || kept() != "every screen rebuilt" {
		t.Fatalf("another agent: %q", got)
	}
	if got := reason("manager", "two\nlines"); !strings.HasPrefix(got, "bad_request") {
		t.Fatalf("two lines: %q", got)
	}
	if got := reason("manager", ""); !strings.Contains(got, "cleared") || kept() != "<nil>" {
		t.Fatalf("cleared: %q, kept %q", got, kept())
	}
}
