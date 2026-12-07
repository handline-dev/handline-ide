package reads

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/handline/handline/go/data/db"
)

// waitEdges is which task waits on which, read once per board: every place that asks reads it. A task waits on its open blockers and on
// its open children (db.TaskWaitsOn); blocked is the first of those alone.
type waitEdges struct {
	blockers map[int64][]waitEdge // by waiter: its open blockers, by number
	children map[int64][]waitEdge // by parent: its open children, priority then number
}

// waitEdge is one task waited on, and when that wait began.
type waitEdge struct{ on, at int64 }

// waitEdgesOf reads the board's wait edges.
func (e *Env) waitEdgesOf() (*waitEdges, error) {
	w := &waitEdges{blockers: map[int64][]waitEdge{}, children: map[int64][]waitEdge{}}
	rows, err := query(e.DB, "SELECT b.task_id, b.blocks_on, b.created_at FROM task_blocks b JOIN tasks t ON t.id = b.blocks_on WHERE "+
		"t.discarded_by IS NULL AND t.done_evidence IS NULL ORDER BY b.task_id, b.blocks_on")
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		w.blockers[r.i("task_id")] = append(w.blockers[r.i("task_id")], waitEdge{r.i("blocks_on"), r.i("created_at")})
	}
	if rows, err = query(e.DB, "SELECT id, parent_task, created_at FROM tasks WHERE parent_task IS NOT NULL AND "+db.OpenSQL+" ORDER BY priority, id"); err != nil {
		return nil, err
	}
	for _, r := range rows {
		w.children[r.i("parent_task")] = append(w.children[r.i("parent_task")], waitEdge{r.i("id"), r.i("created_at")})
	}
	return w, nil
}

// waitsOn is what task id waits on, open: its blockers, then its children, each once (db.TaskWaitsOn).
func (w *waitEdges) waitsOn(id int64) []int64 {
	var out []int64
	for _, x := range append(slices.Clone(w.blockers[id]), w.children[id]...) {
		if !slices.Contains(out, x.on) {
			out = append(out, x.on)
		}
	}
	return out
}

// waiter is one open task waiting on another, and when that wait began.
type waiter struct{ waiter, at int64 }

// waitGraph is who waits on whom among the open tasks, read once per board from its wait edges.
type waitGraph struct {
	open    map[int64]row
	waiters map[int64][]waiter
	held    map[int64]heldResult
}

type heldResult struct {
	ids   []int64
	since int64
}

// graphOf is the board's wait graph, read on first use.
func (e *Env) graphOf(b *board) (*waitGraph, error) {
	if b.graph != nil {
		return b.graph, nil
	}
	g := &waitGraph{open: map[int64]row{}, waiters: map[int64][]waiter{}, held: map[int64]heldResult{}}
	open, err := e.openTasks()
	if err != nil {
		return nil, err
	}
	for _, t := range open {
		g.open[t.i("id")] = t
	}
	for _, t := range open {
		id := t.i("id")
		for _, k := range b.waits.blockers[id] {
			if g.open[k.on] != nil {
				g.waiters[k.on] = append(g.waiters[k.on], waiter{id, k.at})
			}
		}
		for _, k := range b.waits.children[id] {
			g.waiters[k.on] = append(g.waiters[k.on], waiter{id, k.at})
		}
	}
	b.graph = g
	return g, nil
}

// heldOn is what waits on task x: the open tasks, not drafts, that wait on it through the wait graph's chains, sorted, and when the first of
// them began to. A task's wait begins at the latest along its path of each edge's time and each waiter's send or queue time.
func (e *Env) heldOn(x int64, b *board) ([]int64, int64, error) {
	g, err := e.graphOf(b)
	if err != nil {
		return nil, 0, err
	}
	if h, ok := g.held[x]; ok {
		return h.ids, h.since, nil
	}
	best := map[int64]int64{}
	type step struct{ id, since int64 }
	todo := []step{{x, 0}}
	for len(todo) > 0 {
		cur := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		for _, w := range g.waiters[cur.id] {
			t := g.open[w.waiter]
			queued := t.i("created_at")
			if t.set("queued_at") {
				queued = t.i("queued_at")
			} else if t.set("sent_at") {
				queued = t.i("sent_at")
			}
			began := max(cur.since, w.at, queued)
			if prev, seen := best[w.waiter]; w.waiter == x || seen && prev <= began {
				continue
			}
			best[w.waiter] = began
			todo = append(todo, step{w.waiter, began})
		}
	}
	var h heldResult
	for id, at := range best {
		if s := b.state(g.open[id]); s != "queued" && s != "doing" {
			continue
		}
		h.ids = append(h.ids, id)
		if h.since == 0 || at < h.since {
			h.since = at
		}
	}
	sort.Slice(h.ids, func(i, j int) bool { return h.ids[i] < h.ids[j] })
	g.held[x] = h
	return h.ids, h.since, nil
}

// holdsOf is PendingRequest.holds of a row on task tid: what waits on it.
func (e *Env) holdsOf(tid int64, b *board) ([]int64, int64, error) {
	held, since, err := e.heldOn(tid, b)
	if err != nil {
		return nil, 0, err
	}
	out := []int64{}
	have := map[int64]bool{tid: true}
	for _, h := range held {
		if !have[h] {
			have[h] = true
			out = append(out, h)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out, since, nil
}

func taskList(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = fmt.Sprintf("T%d", id)
	}
	return strings.Join(parts, ", ")
}
