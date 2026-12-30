package reads

import "github.com/handline/handline/go/accounts/usage"

// windowView is a Window; outlook is its verdict, given the percent used and its reset (0 unknown).
func windowView(w usage.Window, outlook func(usedPct float64, reset int64) string) any {
	if w.Pct == nil {
		return nil
	}
	source := "measured"
	if w.Carried {
		source = "estimated"
	}
	var reset any
	var at int64
	if w.Reset != nil {
		reset, at = ts(*w.Reset), *w.Reset
	}
	view := map[string]any{"used_pct": float64(*w.Pct), "resets_at": reset, "source": source,
		"outlook": outlook(float64(*w.Pct), at)}
	if w.Start != nil {
		view["started_at"] = ts(*w.Start)
	}
	return view
}
