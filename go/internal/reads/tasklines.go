package reads

import (
	"github.com/handline/handline/go/data/db"
)

// linesOf adds a task's done lines to task.get when it has any: lines, each with the sub-tasks that cover it and how it stands (its state,
// and the answer that shows it), the numbers none covers, and on each sub-task row its covers and whether it covers none. A task its
// newest finish answered lines on carries those answers. A task with neither is left as it was.
func (e *Env) linesOf(tid int64, task map[string]any, subs []any) error {
	own, err := db.TaskAnswers(e.DB, tid)
	if err != nil {
		return err
	}
	if len(own) > 0 {
		task["answers"] = answerMaps(own)
	}
	lines, err := db.TaskLines(e.DB, tid)
	if err != nil || len(lines) == 0 {
		return err
	}
	covers, err := db.CoversUnder(e.DB, tid)
	if err != nil {
		return err
	}
	states, err := db.LineStates(e.DB, lines, covers)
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
		s := states[l.N]
		line := map[string]any{"n": l.N, "text": l.Text, "covered_by": by, "state": s.State}
		if s.Answer != nil {
			line["answer"] = s.Answer.Map()
		}
		out[i] = line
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

func answerMaps(as []db.LineAnswer) []any {
	out := make([]any, len(as))
	for i, a := range as {
		out[i] = a.Map()
	}
	return out
}
