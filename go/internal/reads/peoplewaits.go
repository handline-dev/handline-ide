package reads

import (
	"github.com/handline/handline/go/data/db"
)

// peopleWaits is, between the person the reads are for (the viewer) and each person of others, the tasks that wait: on_you, those the
// other asked for that wait on the viewer, and on_them, those the viewer asked for that wait on the other. A task waits on someone while
// it is an item of their For you that is not put off, the one verdict (putOffTasks); someone asked for a task when they opened it or it
// answers to them (askerSQL).
func (e *Env) peopleWaits(others []string) (map[string]map[string]any, error) {
	viewer := e.person()
	mine, err := e.waitingTasks(viewer)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]any{}
	for _, p := range others {
		if p == viewer {
			continue
		}
		theirs, err := e.waitingTasks(p)
		if err != nil {
			return nil, err
		}
		onYou, err := e.askedBy(mine, p)
		if err != nil {
			return nil, err
		}
		onThem, err := e.askedBy(theirs, viewer)
		if err != nil {
			return nil, err
		}
		out[p] = map[string]any{"on_you": onYou, "on_them": onThem}
	}
	return out, nil
}

// waitingTasks is the tasks that wait on person, by their For you items (WaitsOn).
func (e *Env) waitingTasks(person string) ([]int64, error) {
	items, _, err := e.For(person).ForYou()
	if err != nil {
		return nil, err
	}
	var out []int64
	seen := map[int64]bool{}
	for _, it := range items {
		task, waits := WaitsOn(it)
		if !waits || seen[task] {
			continue
		}
		seen[task] = true
		out = append(out, task)
	}
	return out, nil
}

// WaitsOn is the task For you item it is on, and whether that task waits on the item's person by it: an ask not put off, a run that runs
// left out, as it asks nothing.
func WaitsOn(it map[string]any) (int64, bool) {
	task, _ := it["task"].(int64)
	return task, task != 0 && it["later"] == nil && it["need"] != NeedRunning
}

// askedBy is how many of tasks person asked for: opened, or answers to them.
func (e *Env) askedBy(tasks []int64, person string) (int64, error) {
	if len(tasks) == 0 {
		return 0, nil
	}
	r, err := queryOne(e.DB, "SELECT COUNT(*) AS n FROM tasks WHERE id IN ("+placeholders(len(tasks))+") AND (opened_by = ? OR "+askerSQL+" = ?)",
		append(db.Args(tasks), person, person)...)
	if err != nil {
		return 0, err
	}
	return r.i("n"), nil
}
