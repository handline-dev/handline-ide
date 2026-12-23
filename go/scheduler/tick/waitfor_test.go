package tick

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

type raised struct{ who, text []string }

func (r *raised) RaiseDecision(_ db.Q, who, text, _ string) error {
	r.who, r.text = append(r.who, who), append(r.text, text)
	return nil
}

// A wait-for cycle is raised to the agent acting on its task, not to the owner under that agent's turn.
func TestAWaitForCycleIsRaisedToTheAgentOnTop(t *testing.T) {
	tk, _ := newWorld(t)
	first, second := newTask(t, tk, "o", actor.OwnerKey, 0), newTask(t, tk, "o", actor.OwnerKey, 0)
	for _, tid := range []int64{first, second} {
		check(db.PushTurn(tk.Q, tid, db.Turn{Agent: "a", By: "o", Since: 1}))
	}
	check(db.AddBlock(tk.Q, first, second))
	check(db.AddBlock(tk.Q, second, first))
	r := &raised{}
	check((&WaitFor{Decide: r, Log: func(string) {}}).Sweep(tk.Q, 1000))
	if len(r.who) != 1 || r.who[0] != "a" || !strings.Contains(r.text[0], "T1 (a) -> T2 (a) -> T1 (a)") {
		t.Fatalf("%v %v", r.who, r.text)
	}
}

// The text names each agent by a ref, which the decision's title writes out as a name.
func TestAWaitOnADiscardedTaskNamesAgentsByRef(t *testing.T) {
	tk, _ := newWorld(t)
	waiter, blocker := newTask(t, tk, "o", actor.OwnerKey, 0), newTask(t, tk, "o", actor.OwnerKey, 0)
	check(db.PushTurn(tk.Q, waiter, db.Turn{Agent: "a7", By: "o", Since: 1}))
	check(db.AddBlock(tk.Q, waiter, blocker))
	must(tk.Q.Exec("UPDATE tasks SET discarded_by = 'a12' WHERE id = ?", blocker))
	r := &raised{}
	check((&WaitFor{Decide: r, Log: func(string) {}}).Sweep(tk.Q, 1000))
	if len(r.text) != 1 || !strings.HasPrefix(r.text[0], "[wait-for] T1 (<@a7>) waited on T2, which was discarded by <@a12>.") {
		t.Fatalf("%q", r.text)
	}
}

// openingBetween opens a task and its waiter's wait on it just before the waits are read, as an agent's task new can between two reads.
type openingBetween struct {
	db.Q
	waiter int64
	opened bool
}

func (o *openingBetween) Query(query string, args ...any) (*sql.Rows, error) {
	if strings.Contains(query, "FROM task_blocks") && !o.opened {
		o.opened = true
		tid := must(db.NewTask(o.Q, "new", actor.OwnerKey, "a", 0, db.DefaultPriority, "report", 0, ""))
		check(db.AddBlock(o.Q, o.waiter, tid))
	}
	// Forwards the text of a caller whose own call the lint already checked.
	return o.Q.Query(query, args...) //nolint:gocritic
}

// A task opened with its wait while the wait-for check reads is no wait on a task that does not exist.
func TestAWaitOnATaskOpenedDuringTheCheckIsNotStuck(t *testing.T) {
	tk, _ := newWorld(t)
	waiter := newTask(t, tk, "o", actor.OwnerKey, 0)
	r := &raised{}
	check((&WaitFor{Decide: r, Log: func(string) {}}).Sweep(&openingBetween{Q: tk.Q, waiter: waiter}, 1000))
	if len(r.text) != 0 {
		t.Fatalf("raised %v", r.text)
	}
}
