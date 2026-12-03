// Package costask asks the holder of a task that runs far above its usual cost for one line on why, once per task. It only asks: nothing
// is held or blocked by it, and with cost_ask_times 0, the default, it asks nothing.
package costask

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/textsafe"
)

// Prefix names a task's cursor: when its holder was asked.
const Prefix = "cost_ask:"

// UsualEveryS is how long one read of the usual costs serves: they move only as tasks finish.
const UsualEveryS = 600

// Ports are what the sweep reads and how it asks.
type Ports struct {
	// Times is agent's cost_ask_times, 0 for off.
	Times func(agent string) int64
	Usual func(q db.Q, now int64) (map[string]float64, error)
	Spend func(q db.Q, ids []int64) (map[int64]*usage.Spend, error)
	// Ask is a notice that asks agent, typed at its next prompt.
	Ask func(q db.Q, agent, text string) error
	Log func(format string, args ...any)
}

// Asker is the sweep with its last read of the usual costs.
type Asker struct {
	Ports
	usual   map[string]float64
	usualAt int64
	checked map[int64]int64 // when each task's spend was last priced: a long task's calls are many, so once per CheckEveryS
}

// CheckEveryS is how often one task's spend is priced again while it stays under its line.
const CheckEveryS = 60

// Sweep asks the holder of each doing task whose spend has passed its assignee's cost_ask_times times that agent's usual, once per task.
func (a *Asker) Sweep(q db.Q, now int64) error {
	if err := db.ClearCursorsOfEndedTasks(q, Prefix); err != nil {
		return err
	}
	tasks, err := db.TasksToClock(q)
	if err != nil {
		return err
	}
	var due []*db.Task
	times := map[string]int64{}
	for _, t := range tasks {
		if actor.IsPerson(t.Acting) || actor.IsPerson(t.Owner) {
			continue
		}
		n, read := times[t.Owner]
		if !read {
			n = a.Times(t.Owner)
			times[t.Owner] = n
		}
		if n == 0 {
			continue
		}
		if state, err := db.TaskState(q, t); err != nil {
			return err
		} else if state != "doing" {
			continue
		}
		if asked, err := db.Cursor(q, fmt.Sprintf("%s%d", Prefix, t.ID)); err != nil {
			return err
		} else if asked == 0 {
			due = append(due, t)
		}
	}
	if len(due) == 0 {
		return nil
	}
	if a.usual == nil || now-a.usualAt >= UsualEveryS {
		if a.usual, err = a.Usual(q, now); err != nil {
			return err
		}
		a.usualAt = now
	}
	checked := map[int64]int64{} // only the tasks still due: an ended one drops out
	var ids []int64
	for _, t := range due {
		checked[t.ID] = a.checked[t.ID]
		if a.usual[t.Owner] > 0 && now-checked[t.ID] >= CheckEveryS {
			ids = append(ids, t.ID)
			checked[t.ID] = now
		}
	}
	a.checked = checked
	if len(ids) == 0 {
		return nil
	}
	spent, err := a.Spend(q, ids)
	if err != nil {
		return err
	}
	for _, t := range due {
		usual, n, s := a.usual[t.Owner], times[t.Owner], spent[t.ID]
		if usual <= 0 || s == nil || s.USD <= float64(n)*usual {
			continue
		}
		// the cursor first: a write that fails after the ask would ask again every tick, and a missed ask costs less
		if err := db.SetCursor(q, fmt.Sprintf("%s%d", Prefix, t.ID), now); err != nil {
			return err
		}
		text := fmt.Sprintf("T%d (%s) has cost $%.2f, over %d times its assignee's usual $%.2f a task. Say why in one line: "+
			"`hl task reason T%d \"<why>\"`. Nothing is held; this is asked once.", t.ID, short(t.Title), s.USD, n, usual, t.ID)
		if err := a.Ask(q, t.Acting, text); err != nil {
			return err
		}
		if _, err := db.AddEvent(q, t.Acting, "task_cost_asked", db.KV{K: "task_id", V: t.ID}, db.KV{K: "usd", V: s.USD},
			db.KV{K: "usual_usd", V: usual}, db.KV{K: "times", V: n}); err != nil {
			return err
		}
		if a.Log != nil {
			a.Log("  T%d: $%.2f, over %dx usual $%.2f - %s asked why", t.ID, s.USD, n, usual, t.Acting)
		}
	}
	return nil
}

func short(title string) string {
	t := textsafe.Oneline(title)
	if r := []rune(t); len(r) > 60 {
		return strings.TrimSpace(string(r[:59])) + "…"
	}
	return t
}
