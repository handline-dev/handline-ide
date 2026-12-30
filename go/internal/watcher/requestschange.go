package watcher

import (
	"fmt"

	"github.com/handline/handline/go/internal/reads"
)

// requestsChange is RequestsChange: what turns the answer of requests.view in before (reads.Env.RequestsNow; nil: none) into the one in
// now. Each section is its rows' keys in order and the rows new to it or changed, with the counts, and the decided page and the ended requests when they changed.
func requestsChange(before, now map[string]any) map[string]any {
	v := map[string]any{"counts": now["counts"]}
	v["order"], v["rows"] = sectionsChange(before, now, "turn", "alerts", "running", "later")
	if before == nil || encoded(before["decided"]) != encoded(now["decided"]) || before["decided_more"] != now["decided_more"] {
		v["decided"], v["decided_more"] = now["decided"], now["decided_more"]
	}
	if before == nil || encoded(before["ended"]) != encoded(now["ended"]) {
		v["ended"] = now["ended"]
	}
	if before == nil || encoded(before["in_progress"]) != encoded(now["in_progress"]) {
		v["in_progress"] = now["in_progress"]
	}
	return map[string]any{"view": v}
}

// sectionsChange is, for each named section of now, its rows' keys in order and, by key, the rows that are not as they were in before.
func sectionsChange(before, now map[string]any, names ...string) (order, rows map[string]any) {
	order, rows = map[string]any{}, map[string]any{}
	for _, s := range names {
		was := map[string]string{}
		if before != nil {
			for _, r := range before[s].([]map[string]any) {
				was[rowKey(r)] = encoded(r)
			}
		}
		keys, changed := []string{}, map[string]any{}
		for _, r := range now[s].([]map[string]any) {
			k := rowKey(r)
			keys = append(keys, k)
			if b, ok := was[k]; !ok || b != encoded(r) {
				changed[k] = r
			}
		}
		order[s], rows[s] = keys, changed
	}
	return order, rows
}

// rowKey is a Requests row's key: t and its task, or its source and id for a row with no task or a macOS ask, which is a row of
// its own beside its task's.
func rowKey(r map[string]any) string {
	if t, ok := r["task"].(int64); ok && r["source"] != reads.KindMacAsk {
		return fmt.Sprint("t", t)
	}
	return fmt.Sprint(r["source"], ":", r["id"])
}
