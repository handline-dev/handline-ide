package tick

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
)

// The wait-for graph over task_blocks: what can never finish, told once. A task waits on the tasks in task_blocks (a blocked-by, or the
// block a child task gives its parent). Two shapes are stuck for good, both read from the db every tick, not caught at the moment they
// arise: a cycle (add_block refuses one, but a merge or a reopen can still close a loop), and a wait on a blocker that was discarded, which
// stops blocking, so the waiter quietly proceeds without what it waited for. Each is told once to the agent holding the waiting task, or,
// when a person holds it or no agent can take it, raised to the founder as a decision card. It is remembered by a cursor (the card's
// request, 0 for an agent's notice) until the shape is gone, and then the card closes. No wait is dropped here.
const (
	waitforPrefix = "waitfor:"
	waitforMark   = "[wait-for] "
)

// WaitPorts is what a stuck wait is told with.
type WaitPorts interface {
	Agents() ([]string, error)
	Tell(q db.Q, agent, text string) error
	// Raise puts a decision card in front of the founder and answers its request.
	Raise(q db.Q, who, text, source string) (int64, error)
	// Close marks a card's task done, why being what it says.
	Close(q db.Q, tid int64, why string) error
}

// StuckWait is the task to name the decision after and the text, under the fingerprint that tells one shape from another.
type StuckWait struct {
	FP   string
	Task int64
	Text string
}

// stuckSet keeps the order the waits were found in.
type stuckSet struct {
	list []StuckWait
	at   map[string]int
}

func (s *stuckSet) put(w StuckWait) {
	if i, ok := s.at[w.FP]; ok {
		s.list[i] = w
		return
	}
	s.at[w.FP] = len(s.list)
	s.list = append(s.list, w)
}

func open(t *db.Task) bool { return !t.Ended() }

// cycles are the strongly connected groups of more than one task (or one waiting on itself), each as a sorted slice of task ids. Tarjan's,
// iterative so a long chain cannot overflow the stack.
func cycles(edges map[int64][]int64) [][]int64 {
	index, low := map[int64]int{}, map[int64]int{}
	on := map[int64]bool{}
	var stack []int64
	var out [][]int64
	counter := 0
	roots := make([]int64, 0, len(edges))
	for r := range edges {
		roots = append(roots, r)
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i] < roots[j] })
	type frame struct {
		node int64
		next int
	}
	for _, root := range roots {
		if _, seen := index[root]; seen {
			continue
		}
		work := []frame{{root, 0}}
		index[root], low[root] = counter, counter
		counter++
		stack = append(stack, root)
		on[root] = true
		for len(work) > 0 {
			f := &work[len(work)-1]
			node := f.node
			descended := false
			for f.next < len(edges[node]) {
				nxt := edges[node][f.next]
				f.next++
				if _, seen := index[nxt]; !seen {
					index[nxt], low[nxt] = counter, counter
					counter++
					stack = append(stack, nxt)
					on[nxt] = true
					work = append(work, frame{nxt, 0})
					descended = true
					break
				}
				if on[nxt] && index[nxt] < low[node] {
					low[node] = index[nxt]
				}
			}
			if descended {
				continue
			}
			work = work[:len(work)-1]
			if len(work) > 0 {
				parent := work[len(work)-1].node
				if low[node] < low[parent] {
					low[parent] = low[node]
				}
			}
			if low[node] == index[node] {
				var group []int64
				for {
					member := stack[len(stack)-1]
					stack = stack[:len(stack)-1]
					delete(on, member)
					group = append(group, member)
					if member == node {
						break
					}
				}
				self := false
				for _, n := range edges[node] {
					if n == node {
						self = true
					}
				}
				if len(group) > 1 || self {
					sort.Slice(group, func(i, j int) bool { return group[i] < group[j] })
					out = append(out, group)
				}
			}
		}
	}
	return out
}

// ring is one loop through the group's smallest task, in the order the waits go: the shortest way from it back to it along waits inside the
// group.
func ring(edges map[int64][]int64, group []int64) []int64 {
	start := group[0]
	inside := map[int64]bool{}
	for _, g := range group {
		inside[g] = true
	}
	queue := []int64{start}
	came := map[int64]*int64{start: nil}
	for len(queue) > 0 {
		node := queue[0]
		queue = queue[1:]
		for _, nxt := range edges[node] {
			if nxt == start {
				loop := []int64{node}
				for p := came[loop[len(loop)-1]]; p != nil; p = came[loop[len(loop)-1]] {
					loop = append(loop, *p)
				}
				for i, j := 0, len(loop)-1; i < j; i, j = i+1, j-1 {
					loop[i], loop[j] = loop[j], loop[i]
				}
				return loop
			}
			if _, seen := came[nxt]; inside[nxt] && !seen {
				n := node
				came[nxt] = &n
				queue = append(queue, nxt)
			}
		}
	}
	return group
}

// StuckWaits is {fingerprint: the stuck wait} for every stuck wait now.
func StuckWaits(q db.Q) ([]StuckWait, error) {
	all, err := db.AllTasks(q)
	if err != nil {
		return nil, err
	}
	tasks := map[int64]*db.Task{}
	for _, t := range all {
		tasks[t.ID] = t
	}
	rows, err := q.Query("SELECT task_id, blocks_on FROM task_blocks ORDER BY task_id, blocks_on")
	if err != nil {
		return nil, err
	}
	type pair struct{ waiter, blocker int64 }
	var pairs []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.waiter, &p.blocker); err != nil {
			rows.Close()
			return nil, err
		}
		pairs = append(pairs, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// The tasks were read before the waits, so a task opened with its wait in between is in a wait and not in tasks: read it by id.
	task := func(id int64) (*db.Task, error) {
		if t, ok := tasks[id]; ok {
			return t, nil
		}
		t, err := db.GetTask(q, id)
		tasks[id] = t
		return t, err
	}
	edges := map[int64][]int64{}
	found := &stuckSet{at: map[string]int{}}
	for _, p := range pairs {
		waiter, err := task(p.waiter)
		if err != nil {
			return nil, err
		}
		blocker, err := task(p.blocker)
		if err != nil {
			return nil, err
		}
		if waiter == nil || !open(waiter) {
			continue
		}
		if blocker == nil || blocker.DiscardedBy.String != "" {
			gone := "does not exist"
			if blocker != nil {
				gone = "was discarded by " + addr.Ref(blocker.DiscardedBy.String)
			}
			found.put(StuckWait{fmt.Sprintf("gone:%d>%d", waiter.ID, p.blocker), waiter.ID, fmt.Sprintf(
				"T%d (%s) waited on T%d, which %s. That wait no longer holds it back, but what it waited for never happened - "+
					"check whether T%d can go on, or say what it needs instead.", waiter.ID, addr.Ref(waiter.Acting), p.blocker, gone, waiter.ID)})
		} else if open(blocker) {
			edges[waiter.ID] = append(edges[waiter.ID], blocker.ID)
		}
	}
	for _, group := range cycles(edges) {
		loop := ring(edges, group)
		var names []string
		for _, id := range append(append([]int64{}, loop...), loop[0]) {
			names = append(names, fmt.Sprintf("T%d (%s)", id, addr.Ref(tasks[id].Acting)))
		}
		var more, ids []string
		inLoop := map[int64]bool{}
		for _, id := range loop {
			inLoop[id] = true
		}
		for _, id := range group {
			ids = append(ids, strconv.FormatInt(id, 10))
			if !inLoop[id] {
				more = append(more, strconv.FormatInt(id, 10))
			}
		}
		text := "These tasks wait on each other and none can finish: " + strings.Join(names, " -> ")
		if len(more) > 0 {
			text += ", and T" + strings.Join(more, ", T") + " in the same tangle"
		}
		text += ". Drop one wait (`hl task edit T<n> --unblock T<m>`, T<n> being the one that waits) or close one of them."
		found.put(StuckWait{"cycle:" + strings.Join(ids, "-"), group[0], text})
	}
	return found.list, nil
}

// WaitFor tells each stuck wait once and forgets the ones that are gone.
type WaitFor struct {
	Ports WaitPorts
	Log   func(string)
}

// Sweep closes the cards of the waits that are gone and tells each stuck wait not told yet.
func (w *WaitFor) Sweep(q db.Q, now int64) error {
	current, err := StuckWaits(q)
	if err != nil {
		return err
	}
	told, err := db.CursorsWithPrefix(q, waitforPrefix)
	if err != nil {
		return err
	}
	present := map[string]bool{}
	for _, s := range current {
		present[waitforPrefix+s.FP] = true
	}
	for name, card := range told {
		if present[name] {
			continue
		}
		if err := w.closeCard(q, card); err != nil {
			return err
		}
		if err := db.ClearCursor(q, name); err != nil {
			return err
		}
	}
	for _, s := range current {
		if _, ok := told[waitforPrefix+s.FP]; ok {
			continue
		}
		card, err := w.tell(q, s)
		if err != nil {
			return err
		}
		if err := db.SetCursor(q, waitforPrefix+s.FP, card); err != nil {
			return err
		}
	}
	return nil
}

// tell tells s to the agent that takes the waiting task, answering 0, or else raises it to the founder, answering the card's request.
func (w *WaitFor) tell(q db.Q, s StuckWait) (int64, error) {
	task, err := db.GetTask(q, s.Task)
	if err != nil {
		return 0, err
	}
	agents, err := w.Ports.Agents()
	if err != nil {
		return 0, err
	}
	// an ended temp's word goes to the agent behind it
	holder, err := paths.Reaches(q, task.Acting)
	if err != nil {
		return 0, err
	}
	if slices.Contains(agents, holder) {
		if err := w.Ports.Tell(q, holder, waitforMark+s.Text); err != nil {
			return 0, err
		}
		w.Log(fmt.Sprintf("  wait-for: %s told to %s", s.FP, holder))
		return 0, nil
	}
	who := ""
	if slices.Contains(agents, task.OpenedBy) {
		who = task.OpenedBy
	} else if who, err = addr.Decider(q, task.ID); err != nil {
		return 0, err
	}
	card, err := w.Ports.Raise(q, who, waitforMark+s.Text, "wait-for graph")
	if err != nil {
		return 0, err
	}
	w.Log(fmt.Sprintf("  wait-for: %s raised to the owner", s.FP))
	return card, nil
}

// closeCard closes the card of request card while it is still open.
func (w *WaitFor) closeCard(q db.Q, card int64) error {
	if card == 0 {
		return nil
	}
	request, err := db.GetRequest(q, card)
	if err != nil || request == nil || !strings.HasPrefix(request.Body, waitforMark) {
		return err
	}
	tid, err := db.TaskOfRequest(q, card)
	if err != nil || tid == 0 {
		return err
	}
	task, err := db.GetTask(q, tid)
	if err != nil || task == nil || !open(task) {
		return err
	}
	return w.Ports.Close(q, tid, "closed by the daemon: that wait is no longer stuck")
}
