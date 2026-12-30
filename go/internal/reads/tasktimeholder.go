package reads

import "github.com/handline/handline/go/data/db"

// WakeCapS is the longest a start reads as starting: a session that shows no sign of being up by then is counted as working.
const WakeCapS = 120

// holderSpans is agent's parks (until a wake, launch or handoff ends them) and starts (from the daemon's launch, which every wake and
// relaunch writes, until the session's first hook, at most WakeCapS) within [from, to].
func (e *Env) holderSpans(agent string, from, to int64) ([]stretch, error) {
	evs, err := query(e.DB, "SELECT ts, kind FROM events WHERE agent = ? AND kind IN ('park', 'wake', 'launching', 'handoff') AND ts <= ? ORDER BY id", agent, to)
	if err != nil {
		return nil, err
	}
	var out []stretch
	parked := -1
	for _, ev := range evs {
		at := ev.i("ts")
		if ev.str("kind") == "park" {
			out = append(out, stretch{from: at, to: to, rank: segAccount, text: waitWall, who: agent})
			parked = len(out) - 1
			continue
		}
		if parked >= 0 {
			out[parked].to = at
			parked = -1
		}
		if ev.str("kind") != "launching" || at < from {
			continue
		}
		up := at + WakeCapS
		if over, ok, err := db.FirstEventOfTS(e.DB, agent, db.LaunchOver, at); err != nil {
			return nil, err
		} else if ok {
			up = min(up, over)
		}
		out = append(out, stretch{from: at, to: up, rank: segStarting, text: startText, who: agent})
	}
	for i := range out {
		out[i].from, out[i].to = max(out[i].from, from), min(out[i].to, to)
	}
	return out, nil
}
