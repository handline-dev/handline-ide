package watcher

import "fmt"

// requestsChange is RequestsChange: what turns the answers of requests.view and requests.pending in before (reads.Env.RequestsNow;
// nil: none) into those in now. Each section is its rows' keys in order and the rows new to it or changed; the view adds its counts, and
// its decided page when that changed.
func requestsChange(before, now map[string]any) map[string]any {
	var bv, bp map[string]any
	if before != nil {
		bv, bp = before["view"].(map[string]any), before["pending"].(map[string]any)
	}
	view, pending := now["view"].(map[string]any), now["pending"].(map[string]any)
	v := map[string]any{"counts": view["counts"]}
	v["order"], v["rows"] = sectionsChange(bv, view, "turn", "alerts", "later")
	if bv == nil || encoded(bv["decided"]) != encoded(view["decided"]) || bv["decided_more"] != view["decided_more"] {
		v["decided"], v["decided_more"] = view["decided"], view["decided_more"]
	}
	p := map[string]any{}
	p["order"], p["rows"] = sectionsChange(bp, pending, "answer", "comments")
	return map[string]any{"view": v, "pending": p}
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

// rowKey is a Requests row's key: t and its task, or for a row with no task its source and id.
func rowKey(r map[string]any) string {
	if t, ok := r["task"].(int64); ok {
		return fmt.Sprint("t", t)
	}
	return fmt.Sprint(r["source"], ":", r["id"])
}
