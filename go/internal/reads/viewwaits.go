package reads

import (
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/status"
	"github.com/handline/handline/go/kit/actor"
)

// waitsOn is AgentView.waits_on: every task an agent's held tasks all wait on, each once, in the order found.
type waitsOn struct{ tasks []waitedTask }

// waitedTask is one of them: its state word (lookWord), who acts on it ("" when no one does), the agent's own task it holds up, and its
// Later while the person has it put off.
type waitedTask struct {
	id     int64
	state  string
	acting string
	holds  int64
	later  map[string]any
}

func (w *waitsOn) wire() any {
	if w == nil {
		return nil
	}
	tasks, founder := make([]any, len(w.tasks)), false
	for i, t := range w.tasks {
		var acting any
		if t.acting != "" {
			acting = t.acting
		}
		task := map[string]any{"task": t.id, "state": t.state, "acting": acting, "for": t.holds}
		if t.later != nil {
			task["later"] = t.later
		}
		tasks[i] = task
		founder = founder || t.state == "waiting" || actor.IsPerson(t.acting)
	}
	first := tasks[0].(map[string]any)
	return map[string]any{"task": first["task"], "holder": first["acting"], "more": len(tasks) - 1, "tasks": tasks, "founder": founder}
}

// agentWaits is waits_on for every agent with a held task, all waiting: its open tasks that are not drafts, its current task, and the
// tasks it acts on as a turn. A task on another's turn waits on that turn; one it acts on waits on its open blockers, then its open
// children. A blocker the agent holds itself names no one: it is held too, so what it waits on is counted.
func (e *Env) agentWaits(open []row, b *board) (map[string]*waitsOn, error) {
	byID := make(map[int64]row, len(open))
	for _, t := range open {
		byID[t.i("id")] = t
	}
	on := map[int64][]int64{}
	for _, t := range open {
		for _, x := range b.waits.waitsOn(t.i("id")) {
			if byID[x] != nil {
				on[t.i("id")] = append(on[t.i("id")], x)
			}
		}
	}
	held := map[string][]row{}
	for _, t := range open {
		owner, acting := t.str("owner"), actingOf(t)
		if t.i("id") == b.current[owner] || b.state(t) != "draft" {
			held[owner] = append(held[owner], t)
		}
		if acting != owner {
			held[acting] = append(held[acting], t)
		}
	}
	out := map[string]*waitsOn{}
	for agent, tasks := range held {
		if actor.IsPerson(agent) || agent == db.Gate {
			continue
		}
		if w := e.heldWaits(agent, tasks, on, byID, b); w != nil {
			out[agent] = w
		}
	}
	return out, e.For("").lookWaited(out, byID, b) // the stream logs a view once, as the owner reads it
}

// lookWaited sets the state of each waited task.
func (e *Env) lookWaited(waits map[string]*waitsOn, byID map[int64]row, b *board) error {
	var ids []int64
	for _, w := range waits {
		for _, t := range w.tasks {
			ids = append(ids, t.id)
		}
	}
	slices.Sort(ids)
	ids = slices.Compact(ids)
	f, err := &taskFacts{}, error(nil)
	if f.waits, err = e.waitsIn(ids); err != nil {
		return err
	}
	if f.holds, err = e.holdsIn(ids); err != nil {
		return err
	}
	if f.turns, err = db.TurnsOf(e.DB, ids); err != nil {
		return err
	}
	if f.asked, err = e.askedIn(ids, e.person()); err != nil {
		return err
	}
	asks := false
	for _, w := range waits {
		for i := range w.tasks {
			t := byID[w.tasks[i].id]
			w.tasks[i].state = lookWord(t, b.state(t), f)
			asks = asks || w.tasks[i].state == "waiting" || actor.IsPerson(w.tasks[i].acting)
		}
	}
	if !asks {
		return nil
	}
	return e.laterWaited(waits)
}

// laterWaited gives each waited task the person has put off its Later, as For you gives its items: one decision for both. A task is put off
// while every item on it is; the task's own item says until when, else the first.
func (e *Env) laterWaited(waits map[string]*waitsOn) error {
	items, _, err := e.ForYou()
	if err != nil {
		return err
	}
	later, asking := map[int64]map[string]any{}, map[int64]bool{}
	for _, it := range items {
		task, _ := it["task"].(int64)
		l, off := it["later"].(map[string]any)
		switch {
		case task == 0:
		case !off:
			asking[task] = true
		case later[task] == nil || it["kind"] == "task":
			later[task] = l
		}
	}
	for task := range asking {
		delete(later, task)
	}
	for _, w := range waits {
		for i := range w.tasks {
			w.tasks[i].later = later[w.tasks[i].id]
		}
	}
	return nil
}

// lookWord is the state the web's look() draws open task t in when it is given no viewer: a draft whatever turn it carries, waiting on any
// person's turn or an ask in f, blocked when it was begun and something else holds it, else its state on the board.
func lookWord(t row, state string, f *taskFacts) string {
	id := t.i("id")
	waiting, _ := waitingOf(t, state, f.waits[id], f.holds[id], f)
	switch {
	case state == "draft":
		return state
	case waiting["on"] == "founder" || len(f.turns[id]) > 0 && actor.IsPerson(actingOf(t)):
		return "waiting"
	case state != "queued" && waiting != nil:
		return "blocked"
	}
	return state
}

// heldWaits is agent's waits_on over its held tasks, nil when one of them does not wait or nothing past the agent itself is waited on.
func (e *Env) heldWaits(agent string, tasks []row, on map[int64][]int64, byID map[int64]row, b *board) *waitsOn {
	w := &waitsOn{}
	add := func(id int64, acting string, holds int64) {
		if !slices.ContainsFunc(w.tasks, func(t waitedTask) bool { return t.id == id }) {
			w.tasks = append(w.tasks, waitedTask{id: id, acting: holderOf(acting), holds: holds})
		}
	}
	for _, t := range tasks {
		if acting := actingOf(t); acting != agent {
			add(t.i("id"), acting, t.i("id"))
			continue
		}
		if len(on[t.i("id")]) == 0 {
			return nil
		}
		for _, x := range on[t.i("id")] {
			if h := e.blockerHolder(byID[x], b); h != agent {
				add(x, h, t.i("id"))
			}
		}
	}
	if len(w.tasks) == 0 {
		return nil
	}
	return w
}

// blockerHolder is who a blocker waits on: a draft with no turn on it waits for the founder to run it, any other task on who acts on it.
func (e *Env) blockerHolder(t row, b *board) string {
	if b.state(t) == "draft" && actingOf(t) == t.str("owner") {
		return e.For("").person() // the stream logs this row once, as the owner reads it
	}
	return actingOf(t)
}

// holderOf is a task's acting key as waits_on names it: the gate is no one.
func holderOf(acting string) string {
	if acting == db.Gate {
		return ""
	}
	return acting
}

// working is whether a view says its agent works now: status.state, else the state word of a view stored without it.
func working(view map[string]any) bool {
	if st, ok := view["status"].(map[string]any); ok {
		return st["state"] == status.Running
	}
	return view["state"] == "running"
}
