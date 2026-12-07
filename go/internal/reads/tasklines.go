package reads

import (
	"github.com/handline/handline/go/data/db"
)

// linesOf adds a task's done lines to task.get when it has any: lines, each with the sub-tasks that cover it, the numbers none covers,
// and on each sub-task row its covers and whether it covers none. A task with no lines is left as it was.
func (e *Env) linesOf(tid int64, task map[string]any, subs []any) error {
	lines, err := db.TaskLines(e.DB, tid)
	if err != nil || len(lines) == 0 {
		return err
	}
	covers, err := db.CoversUnder(e.DB, tid)
	if err != nil {
		return err
	}
	byLine, byTask := map[int64][]int64{}, map[int64][]int64{}
	for _, c := range covers {
		byLine[c.N] = append(byLine[c.N], c.Task)
		byTask[c.Task] = append(byTask[c.Task], c.N)
	}
	out, uncovered := make([]any, len(lines)), []int64{}
	for i, l := range lines {
		by := byLine[l.N]
		if by == nil {
			by = []int64{}
			uncovered = append(uncovered, l.N)
		}
		out[i] = map[string]any{"n": l.N, "text": l.Text, "covered_by": by}
	}
	task["lines"], task["uncovered"] = out, uncovered
	for _, s := range subs {
		item := s.(map[string]any)
		id, _ := item["id"].(int64)
		ns := byTask[id]
		if ns == nil {
			ns = []int64{}
		}
		st, _ := item["state"].(string)
		item["covers"] = ns
		item["covers_none"] = len(ns) == 0 && st != "discarded"
	}
	return nil
}
