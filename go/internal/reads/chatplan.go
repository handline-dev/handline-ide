package reads

import (
	"context"
	"math"
	"slices"
	"sort"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/transcript"
)

// turnEdgesSQL are the seconds the agent's turns began or ended at: a prompt it got or a stop.
const turnEdgesSQL = "SELECT ts FROM events WHERE agent = ? AND kind IN ('UserPromptSubmit', 'Stop')"

// planItems are the plan items of tools' plan calls, by the item id of each call: one item for the plan calls of one turn, with the id of
// the turn's first call and the steps of its last. A turn's calls outside tools are read, so a call the live feed hands over alone still
// changes the whole turn's item.
func (e *Env) planItems(agent string, tools []transcript.Tool) (map[int64]map[string]any, error) {
	var first, last int64
	for _, t := range tools {
		if t.Steps != nil {
			first, last = cmpMin(first, t.At), max(last, t.At)
		}
	}
	if last == 0 {
		return nil, nil
	}
	var from, to int64
	if err := e.DB.QueryRowContext(context.Background(), "SELECT COALESCE(MAX(ts), 0) FROM ("+turnEdgesSQL+") WHERE ts <= ?", agent, first).Scan(&from); err != nil {
		return nil, err
	}
	if err := e.DB.QueryRowContext(context.Background(), "SELECT COALESCE(MIN(ts), ?) FROM ("+turnEdgesSQL+") WHERE ts > ?", int64(math.MaxInt64), agent, last).Scan(&to); err != nil {
		return nil, err
	}
	edges, err := db.IDs(e.DB, "SELECT ts FROM ("+turnEdgesSQL+") WHERE ts > ? AND ts <= ? ORDER BY ts", agent, from, last)
	if err != nil {
		return nil, err
	}
	calls, err := e.chatToolRows(agent, transcript.ToolWindow{From: from, To: to, Plan: true})
	if err != nil {
		return nil, err
	}
	turnOf := func(t transcript.Tool) int {
		return sort.Search(len(edges), func(i int) bool { return edges[i] > t.At })
	}
	out := map[int64]map[string]any{}
	for start := 0; start < len(calls); {
		end := start + 1
		for end < len(calls) && turnOf(calls[end]) == turnOf(calls[start]) {
			end++
		}
		item := planItemOf(calls[start:end])
		for _, c := range calls[start:end] {
			out[c.ID] = item
		}
		start = end
	}
	return out, nil
}

// cmpMin is the lesser of a and b, where 0 is no value yet.
func cmpMin(a, b int64) int64 {
	if a == 0 {
		return b
	}
	return min(a, b)
}

// planItemOf is the plan item of one turn's plan calls, oldest first: its steps are the last call's, and started_at is when the call that
// set the step now in progress to in_progress was made (a step kept in progress by the calls after it keeps its time).
func planItemOf(calls []transcript.Tool) map[string]any {
	began := map[string]int64{} // the steps in progress after the calls so far, by text, and when they began
	for _, c := range calls {
		now := map[string]int64{}
		for _, s := range c.Steps {
			if s.Status == "in_progress" {
				now[s.Text] = cmpMin(began[s.Text], c.At)
			}
		}
		began = now
	}
	last := calls[len(calls)-1]
	steps := make([]map[string]any, 0, len(last.Steps))
	for _, s := range last.Steps {
		steps = append(steps, map[string]any{"text": s.Text, "status": s.Status})
	}
	item := map[string]any{"id": calls[0].ID, "at": ts(calls[0].At), "kind": "plan", "steps": steps}
	if i := slices.IndexFunc(last.Steps, func(s transcript.PlanStep) bool { return s.Status == "in_progress" }); i >= 0 {
		item["started_at"] = ts(began[last.Steps[i].Text])
	}
	return item
}

// onePlanItem drops from items every plan item after its first: the calls of one turn are one item.
func onePlanItem(items []map[string]any) []map[string]any {
	seen := map[any]bool{}
	return slices.DeleteFunc(items, func(it map[string]any) bool {
		if it["kind"] != "plan" {
			return false
		}
		again := seen[it["id"]]
		seen[it["id"]] = true
		return again
	})
}
