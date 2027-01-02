package reads

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/internal/prefs"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

type requestProgress struct {
	root             row
	running, stopped []map[string]any
	state            string
	since            int64
	next             map[string]any
	nextBlocked      bool
	work             int
	times            map[int64]int64
}

type requestStop struct {
	reason string
	since  int64
}

func requestAgent(task row) string {
	if agent := actingOf(task); actor.KindOf(agent) == actor.Agent {
		return agent
	}
	if agent := task.str("owner"); actor.KindOf(agent) == actor.Agent {
		return agent
	}
	return ""
}

func (e *Env) requestStop(agent string, state *db.AgentState, stored json.RawMessage) (string, int64) {
	if e.AgentAwaySince != nil {
		if machine, since := e.AgentAwaySince(agent); machine != "" {
			return "device_offline", since
		}
	}
	if state != nil && state.State == states.Stalled {
		return "stopped", state.StopSince.Int64
	}
	var view struct {
		LimitWait *struct {
			Since string `json:"since"`
		} `json:"limit_wait"`
	}
	if json.Unmarshal(stored, &view) == nil && view.LimitWait != nil {
		since, err := time.Parse(time.RFC3339, view.LimitWait.Since)
		if err == nil {
			return "usage_limit", since.Unix()
		}
		return "usage_limit", 0
	}
	return "", 0
}

func progressRank(state string) int {
	switch state {
	case "running":
		return 0
	case "your_turn":
		return 1
	case "stopped":
		return 2
	default:
		return 3
	}
}

func (p *requestProgress) set(state string, since int64) {
	rank, previous := progressRank(state), progressRank(p.state)
	if rank < previous || rank == previous && (since == 0 || p.since != 0 && since < p.since) {
		p.state, p.since = state, since
	}
}

func (e *Env) requestProgressFacts(tasks []row) (*taskFacts, error) {
	ids := make([]int64, len(tasks))
	for i, task := range tasks {
		ids[i] = task.i("id")
	}
	facts := &taskFacts{}
	var err error
	if facts.waits, err = e.waitsIn(ids); err != nil {
		return nil, err
	}
	if facts.holds, err = e.holdsIn(ids); err != nil {
		return nil, err
	}
	if facts.asked, err = e.askedIn(ids, e.person()); err != nil {
		return nil, err
	}
	if len(facts.asked) > 0 {
		if facts.later, err = e.putOffTasks(); err != nil {
			return nil, err
		}
	}
	return facts, nil
}

func (e *Env) requestProgressRoots(open []row, board *board) (map[int64]*requestProgress, []row, error) {
	ids := []int64{}
	seen := map[int64]bool{}
	for _, task := range open {
		id := task.i("request")
		if id != 0 && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, nil, nil
	}
	roots, err := query(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE request = id AND id IN ("+sqltext.Marks(len(ids))+")", anySlice(ids)...)
	if err != nil {
		return nil, nil, err
	}
	origins, err := e.originsIn(ids)
	if err != nil {
		return nil, nil, err
	}
	senders, err := e.personsIn(ids)
	if err != nil {
		return nil, nil, err
	}
	people, err := queryOne(e.DB, "SELECT COUNT(*) AS n FROM people WHERE join_state = 'joined'")
	if err != nil {
		return nil, nil, err
	}
	byRoot := map[int64]*requestProgress{}
	for _, root := range roots {
		if people.i("n") > 1 && requestedBy(root, origins[root.i("id")], senders[root.i("id")]) != e.person() {
			continue
		}
		byRoot[root.i("id")] = &requestProgress{root: root, state: "up_next", running: []map[string]any{}, stopped: []map[string]any{}, times: map[int64]int64{}}
	}
	selected := make([]row, 0, len(open))
	for _, task := range open {
		if byRoot[task.i("request")] != nil && requestAgent(task) != "" && board.state(task) != "draft" {
			selected = append(selected, task)
		}
	}
	return byRoot, selected, nil
}

// subtaskCounts is how many sub-tasks each of parents has, drafts too and discarded ones not, and how many of them are done: what
// task.get's subtasks of that task add up to.
func (e *Env) subtaskCounts(parents []int64) (map[int64]map[string]any, error) {
	rows, err := query(e.DB, "SELECT parent_task, COUNT(*) AS total, SUM(done_evidence IS NOT NULL) AS done FROM tasks WHERE discarded_by IS NULL AND parent_task IN ("+
		sqltext.Marks(len(parents))+") GROUP BY parent_task", anySlice(parents)...)
	if err != nil {
		return nil, err
	}
	out := map[int64]map[string]any{}
	for _, id := range parents {
		out[id] = map[string]any{"total": int64(0), "done": int64(0)}
	}
	for _, r := range rows {
		out[r.i("parent_task")] = map[string]any{"total": r.i("total"), "done": r.i("done")}
	}
	return out, nil
}

// requestProgressRows reads each request through the work linked to it, not its parent tree.
func (e *Env) requestProgressRows(board *board) ([]map[string]any, error) {
	open, err := e.openTasks()
	if err != nil {
		return nil, err
	}
	byRoot, selected, err := e.requestProgressRoots(open, board)
	if err != nil {
		return nil, err
	}
	if len(selected) == 0 {
		return []map[string]any{}, nil
	}
	facts, err := e.requestProgressFacts(selected)
	if err != nil {
		return nil, err
	}
	statesByAgent := map[string]*db.AgentState{}
	allStates, err := db.AllAgentStates(e.DB)
	if err != nil {
		return nil, err
	}
	for _, state := range allStates {
		statesByAgent[state.Agent] = state
	}
	stored, err := e.storedViews()
	if err != nil {
		return nil, err
	}
	pause, err := db.GetPause(e.DB, time.Now())
	if err != nil {
		return nil, err
	}
	deferred, err := prefs.LaterOf(e.DB, e.person())
	if err != nil {
		return nil, err
	}
	allOpen := map[int64]row{}
	for _, task := range open {
		allOpen[task.i("id")] = task
	}
	stops := map[string]requestStop{}
	pausedTasks := map[string]map[int64]bool{}
	inputs := requestProgressInputs{env: e, board: board, facts: facts, states: statesByAgent, stored: stored, pause: pause, open: allOpen, stops: stops, paused: pausedTasks}
	for _, task := range selected {
		if err := inputs.add(byRoot[task.i("request")], task); err != nil {
			return nil, err
		}
	}
	roots := make([]int64, 0, len(byRoot))
	for id := range byRoot {
		roots = append(roots, id)
	}
	subtasks, err := e.subtaskCounts(roots)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	spaces := map[string]space{}
	for id, progress := range byRoot {
		if progress.work == 0 {
			continue
		}
		var workspace any
		for _, agent := range []string{progress.root.str("owner"), progress.root.str("opened_by")} {
			where, found := spaces[agent]
			if !found {
				where = e.agentSpace(agent)
				spaces[agent] = where
			}
			if where.key != "" {
				workspace = where.key
				break
			}
		}
		var since any
		if progress.since != 0 {
			since = ts(progress.since)
		}
		if progress.state != "up_next" {
			progress.next = nil
		}
		for _, work := range [][]map[string]any{progress.running, progress.stopped} {
			sort.SliceStable(work, func(i, j int) bool {
				left, right := progress.times[work[i]["task"].(int64)], progress.times[work[j]["task"].(int64)]
				if left == 0 {
					return right != 0
				}
				return right != 0 && left < right
			})
		}
		later := facts.later[id] != nil
		if value, ok := deferred[fmt.Sprintf("task:%d", id)]; ok {
			asked := ""
			if when := facts.asked[id]; when != 0 {
				asked = ts(when).(string)
			}
			if value.At >= asked {
				at, open, err := e.laterEnd(value)
				if err != nil {
					return nil, err
				}
				later = later || open || at > time.Now().Unix()
			}
		}
		out = append(out, map[string]any{"task": id, "title": oneline(progress.root.str("title")), "workspace": workspace, "state": progress.state,
			"since": since, "later": later, "running": progress.running, "stopped": progress.stopped, "next": progress.next, "subtasks": subtasks[id]})
	}
	sort.Slice(out, func(i, j int) bool { return out[i]["task"].(int64) < out[j]["task"].(int64) })
	return out, nil
}
