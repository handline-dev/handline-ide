package tick

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// raised records what a stuck wait does: who was told or raised with, and the cards closed. Its agents are a and a7.
type raised struct {
	who, text []string
	cards     []int64 // the tasks of the cards raised to the owner
	closed    []int64
}

func (r *raised) Agents() ([]string, error) { return []string{"a", "a7"}, nil }

func (r *raised) Tell(_ db.Q, agent, text string) error {
	r.who, r.text = append(r.who, agent), append(r.text, text)
	return nil
}

func (r *raised) Raise(q db.Q, who, text, _ string) (int64, error) {
	rid := must(db.AddRequest(q, db.NewRequest{Requester: who, Target: actor.OwnerKey, Body: text, Kind: "task"}))
	tid := must(db.NewTask(q, "card", actor.OwnerKey, who, 0, db.DefaultPriority, "decision", 0, ""))
	check(db.LinkRequest(q, tid, rid))
	r.who, r.text, r.cards = append(r.who, "owner"), append(r.text, text), append(r.cards, tid)
	return rid, nil
}

func (r *raised) Close(_ db.Q, tid int64, _ string) error {
	r.closed = append(r.closed, tid)
	return nil
}

func sweepWaits(tk *Tick, r *raised) {
	check((&WaitFor{Ports: r, Log: func(string) {}}).Sweep(tk.Q, 1000))
}

// A wait-for cycle is told to the agent acting on its task, once.
func TestAWaitForCycleIsToldToTheAgentOnTop(t *testing.T) {
	tk, _ := newWorld(t)
	first, second := newTask(t, tk, "o", actor.OwnerKey, 0), newTask(t, tk, "o", actor.OwnerKey, 0)
	for _, tid := range []int64{first, second} {
		check(db.PushTurn(tk.Q, tid, db.Turn{Agent: "a", By: "o", Since: 1}))
	}
	check(db.AddBlock(tk.Q, first, second))
	check(db.AddBlock(tk.Q, second, first))
	r := &raised{}
	check((&WaitFor{Ports: r, Log: func(string) {}}).Sweep(tk.Q, 1000))
	sweepWaits(tk, r)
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
	sweepWaits(tk, r)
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
	check((&WaitFor{Ports: r, Log: func(string) {}}).Sweep(&openingBetween{Q: tk.Q, waiter: waiter}, 1000))
	if len(r.text) != 0 {
		t.Fatalf("raised %v", r.text)
	}
}

// discardedWait is a task held by holder that waits on a discarded one.
func discardedWait(t *testing.T, tk *Tick, holder string) int64 {
	t.Helper()
	waiter, blocker := newTask(t, tk, "o", actor.OwnerKey, 0), newTask(t, tk, "o", actor.OwnerKey, 0)
	check(db.PushTurn(tk.Q, waiter, db.Turn{Agent: holder, By: "o", Since: 1}))
	check(db.AddBlock(tk.Q, waiter, blocker))
	must(tk.Q.Exec("UPDATE tasks SET discarded_by = 'a' WHERE id = ?", blocker))
	return waiter
}

// A wait goes to the owner only when a person holds the waiting task or no agent can take it; an ended temp's goes to the agent behind it.
func TestAStuckWaitGoesToTheOwnerOnlyWhenNoAgentCanTakeIt(t *testing.T) {
	for name, c := range map[string]struct{ holder, want string }{
		"a person":      {actor.OwnerKey, "owner"},
		"removed":       {"a99", "owner"},
		"an ended temp": {"a8", "a7"},
	} {
		t.Run(name, func(t *testing.T) {
			tk, _ := newWorld(t)
			must(tk.Q.Exec("INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '', 0)"))
			must(tk.Q.Exec("INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES(7, 1, 'seven', 'p1', 0, NULL), (8, 1, 'temp', 'p1', 0, 'a7')"))
			discardedWait(t, tk, c.holder)
			r := &raised{}
			sweepWaits(tk, r)
			if len(r.who) != 1 || r.who[0] != c.want {
				t.Fatalf("told %v, want %s", r.who, c.want)
			}
		})
	}
}

// The owner's card closes when the wait is dropped or the waiting task ends, and not while the wait is still stuck.
func TestAnOwnersWaitCardClosesWhenThereIsNothingToDecide(t *testing.T) {
	for name, end := range map[string]func(tk *Tick, waiter int64){
		"wait dropped": func(tk *Tick, waiter int64) { must(tk.Q.Exec("DELETE FROM task_blocks WHERE task_id = ?", waiter)) },
		"waiter ended": func(tk *Tick, waiter int64) {
			must(tk.Q.Exec("UPDATE tasks SET done_evidence = 'x' WHERE id = ?", waiter))
		},
	} {
		t.Run(name, func(t *testing.T) {
			tk, _ := newWorld(t)
			waiter := discardedWait(t, tk, actor.OwnerKey)
			r := &raised{}
			sweepWaits(tk, r)
			sweepWaits(tk, r)
			if len(r.cards) != 1 || len(r.closed) != 0 {
				t.Fatalf("cards %v closed %v", r.cards, r.closed)
			}
			end(tk, waiter)
			sweepWaits(tk, r)
			if len(r.closed) != 1 || r.closed[0] != r.cards[0] {
				t.Fatalf("cards %v closed %v", r.cards, r.closed)
			}
		})
	}
}
