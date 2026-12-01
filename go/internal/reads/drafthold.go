package reads

import (
	"fmt"
	"sort"
	"strings"
)

// waitEdge is one open task waiting on another: through a live block, or a parent on its open child; at is when that wait began.
type waitEdge struct{ waiter, at int64 }

// waitGraph is who waits on whom among the open tasks, read once per board.
type waitGraph struct {
	open    map[int64]row
	waiters map[int64][]waitEdge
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
	g := &waitGraph{open: map[int64]row{}, waiters: map[int64][]waitEdge{}, held: map[int64]heldResult{}}
	open, err := e.openTasks()
	if err != nil {
		return nil, err
	}
	for _, t := range open {
		g.open[t.i("id")] = t
	}
	for _, t := range open {
		if p := t.i("parent_task"); p != 0 && g.open[p] != nil {
			g.waiters[t.i("id")] = append(g.waiters[t.i("id")], waitEdge{p, t.i("created_at")})
		}
	}
	blocks, err := query(e.DB, "SELECT task_id, blocks_on, created_at FROM task_blocks WHERE dormant = 0")
	if err != nil {
		return nil, err
	}
	for _, k := range blocks {
		on, w := k.i("blocks_on"), k.i("task_id")
		if g.open[on] != nil && g.open[w] != nil {
			g.waiters[on] = append(g.waiters[on], waitEdge{w, k.i("created_at")})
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
