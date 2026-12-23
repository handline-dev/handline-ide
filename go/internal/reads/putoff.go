package reads

import (
	"maps"
	"slices"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/prefs"
	"github.com/handline/handline/go/kit/sqltext"
)

// putOffTasks is the one verdict every read takes of whether a task waits on the person the reads are for or is put off by them, from their
// For you items: each task whose items are all put off, with its Later (the task's own item's, else the first's), and each open draft of
// such a task (its story) whose own item, the one that asks for the draft's Run, is among them, with the story's. A task absent waits on
// them when it has an item that is not put off, and else not on them.
func (e *Env) putOffTasks() (map[int64]map[string]any, error) {
	later := map[int64]map[string]any{}
	if none, err := e.nonePutOff(); none || err != nil {
		return later, err
	}
	items, _, err := e.ForYou()
	if err != nil {
		return nil, err
	}
	asking, run := map[int64]bool{}, map[int64]bool{} // run: the task's own item, which asks for its drafts' Run, is put off
	for _, it := range items {
		task, _ := it["task"].(int64)
		l, off := it["later"].(map[string]any)
		switch {
		case task == 0, it["need"] == NeedRunning: // a run that runs asks nothing
		case !off:
			asking[task] = true
		case later[task] == nil || it["kind"] == "task":
			later[task] = l
			run[task] = run[task] || it["kind"] == "task"
		}
	}
	for task := range asking {
		delete(later, task)
	}
	if len(later) == 0 {
		return later, nil
	}
	stories := slices.Sorted(maps.Keys(later))
	kids, err := query(e.DB, "SELECT *, "+taskActing+" FROM tasks WHERE parent_task IN ("+sqltext.Marks(len(stories))+") AND "+db.OpenSQL, db.Args(stories)...)
	if err != nil || len(kids) == 0 {
		return later, err
	}
	b, err := e.loadBoard()
	if err != nil {
		return nil, err
	}
	for _, k := range kids {
		if b.state(k) == "draft" && run[k.i("parent_task")] && later[k.i("id")] == nil {
			later[k.i("id")] = later[k.i("parent_task")]
		}
	}
	return later, nil
}

// nonePutOff is whether nothing can be put off for the person: no Later of theirs is kept and no turn of theirs is dated ahead. It spares
// the reads For you when it cannot change a verdict.
func (e *Env) nonePutOff() (bool, error) {
	deferred, err := prefs.LaterOf(e.DB, e.person())
	if err != nil || len(deferred) > 0 {
		return false, err
	}
	dated, err := queryOne(e.DB, "SELECT 1 FROM task_turns WHERE agent = ? AND from_at > ? LIMIT 1", e.person(), time.Now().Unix())
	return dated == nil, err
}
