package usage

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/handline/handline/go/kit/atomicfile"
	"github.com/handline/handline/go/kit/paths"
)

// recordSkewS is how far a window's reset may be in the past before the window counts as ended: the reset is the server's and the
// comparison is against a local clock, so the slack is for ordinary skew.
const recordSkewS = 60

// Record leaves a reading where every reader already looks: the account's status file, merged into what is there,
// so a session's id, transcript pointer and context figures survive. A first-hand reading is the authority for its window, so it
// replaces the held figure even when lower with the same reset (the vendor can reset a limit early and keep the reset time); only a
// figure observed after this reading is kept. Of figures a vendor's CLI keeps in its own files on each machine (Reading.Said) the ones
// given last stand, and a machine holding older ones only says they still do. It reports whether the file was written.
func Record(home string, r Reading) bool {
	return RecordFile(paths.StatusFile(home, r.Account), r)
}

// RecordNewer is Record of a reading from another machine, taken only when it is newer than the one held: the newest of every
// machine's stands.
func RecordNewer(home string, r Reading) bool {
	return recordFile(paths.StatusFile(home, r.Account), r, true)
}

// RecordFile is Record to a given file. The account's directory must exist: a reading for an account that is not there is not made one.
func RecordFile(path string, r Reading) bool { return recordFile(path, r, false) }

// recordMu makes each record's read, merge and write one step: a runner's reading and this machine's can arrive at once.
var recordMu sync.Mutex

func recordFile(path string, r Reading, onlyNewer bool) bool {
	if st, err := os.Stat(filepath.Dir(path)); err != nil || !st.IsDir() {
		return false
	}
	recordMu.Lock()
	defer recordMu.Unlock()
	prev := map[string]any{}
	if b, err := os.ReadFile(path); err == nil {
		var v any
		if decodeNumbers(b, &v) == nil {
			if m, ok := v.(map[string]any); ok {
				prev = m
			}
		}
	}
	at, collected := isInt(prev["collected_at"])
	if r.Said != 0 {
		if said, ok := isInt(prev["said_at"]); ok && int64(said) >= r.Said {
			if int64(at) >= r.At {
				return false
			}
			r.Said, r.Windows = int64(said), heldWindows(prev)
		}
		r.At = max(r.At, int64(at))
		r.Windows = RolledOver(r.Windows, r.At)
	} else if collected && onlyNewer && int64(at) >= r.At {
		return false
	}
	snap := make(map[string]any, len(prev)+3)
	for k, v := range prev {
		snap[k] = v
	}
	old := map[int]map[string]any{}
	for _, e := range entries(prev) {
		if m, ok := isInt(e["minutes"]); ok {
			old[m] = e
		}
	}
	ws := append([]ReadingWindow(nil), r.Windows...)
	sort.SliceStable(ws, func(i, j int) bool { return ws[i].Minutes < ws[j].Minutes })
	out := make([]any, 0, len(ws))
	for _, w := range ws {
		var pct any
		if w.Pct != nil {
			value := *w.Pct
			before := old[w.Minutes]
			oldPct, hasPct := isInt(before["used_percent"])
			oldReset, hasReset := isInt(before["resets_at"])
			oldAt, hasAt := isInt(before["observed_at"])
			same := hasReset && int64(oldReset) == w.Reset && int64(oldReset) > r.At-recordSkewS
			start, _ := isInt(before["started_at"])
			// A reading that arrives after a newer one of the same window must not undo it, nor bring back what an early reset since cleared.
			if hasPct && same && hasAt && int64(oldAt) > r.At && (oldPct > value || int64(start) > r.At) {
				value = oldPct
			}
			pct = value
		}
		var reset any
		if w.Reset != 0 {
			reset = w.Reset
		}
		// Observed first-hand, now: not carried, and not lost.
		entry := map[string]any{"minutes": w.Minutes, "used_percent": pct, "resets_at": reset, "observed_at": r.At,
			"carried": false, "lost": false}
		if w.Minutes*60 == WeekS {
			if start := earlyStart(old[w.Minutes], w, r.At); start != 0 {
				entry["started_at"] = start
			}
		}
		out = append(out, entry)
	}
	snap["windows"] = out
	snap["extra"] = r.Extra.Map()
	if r.Models != nil { // a reading that names none leaves the last one standing
		models := make([]any, 0, len(r.Models))
		for _, m := range r.Models {
			var pct, reset any
			if m.Pct != nil {
				pct = *m.Pct
			}
			if m.Reset != 0 {
				reset = m.Reset
			}
			models = append(models, map[string]any{"name": m.Name, "minutes": m.Minutes, "used_percent": pct, "resets_at": reset,
				"observed_at": r.At})
		}
		snap["model_windows"] = models
	}
	// Without collected_at the account fails closed as stale before its figures are read.
	snap["collected_at"] = r.At
	delete(snap, "said_at")
	if r.Said != 0 {
		snap["said_at"] = r.Said
	}
	snap["rl_source"] = "api"

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if enc.Encode(snap) != nil {
		return false
	}
	return atomicfile.Write(path, buf.String()) == nil
}

// earlyStart is when the week w, read at at, began when a vendor reset it early and kept its reset time: as held, the entry before
// this reading, has it, or at when this reading is the one that shows it. 0 is a week that began its reset less 7 days.
func earlyStart(held map[string]any, w ReadingWindow, at int64) int64 {
	reset, ok := isInt(held["resets_at"])
	if !ok || w.Reset == 0 || max(w.Reset-int64(reset), int64(reset)-w.Reset) > 60 { // the same one comes back a second apart
		return 0
	}
	used, hasUsed := isInt(held["used_percent"])
	seen, hasSeen := isInt(held["observed_at"])
	if hasUsed && hasSeen && w.Pct != nil && at >= int64(seen) && resetEarly(
		windowPoint{TS: int64(seen), Used: float64(used), Reset: w.Reset},
		windowPoint{TS: at, Used: float64(*w.Pct), Reset: w.Reset}) {
		return at
	}
	start, _ := isInt(held["started_at"])
	return int64(start)
}

// heldWindows is the windows a status file holds, as a reading names them.
func heldWindows(raw map[string]any) []ReadingWindow {
	var out []ReadingWindow
	for _, e := range entries(raw) {
		w := acctWindowOf(e)
		out = append(out, ReadingWindow{Minutes: w.Minutes, Pct: w.Pct, Reset: w.Reset})
	}
	return out
}
