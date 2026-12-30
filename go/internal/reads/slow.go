package reads

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/slowspells"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/protocol/rpc"
)

// slowKind is the machine need of a spell of slow requests.
const slowKind = "slow"

// slowSpell is the spell of slow requests that is on, while the setting slow_watch is on.
func (e *Env) slowSpell() (slowspells.Spell, bool) {
	// the spell first: every status read asks, and with none on there is no config to read
	s, ok, err := slowspells.Current(e.DB)
	return s, ok && err == nil && settingsreg.On(e.Home, "slow_watch")
}

// slowNeed is s as a needs-you item.
func (e *Env) slowNeed(s slowspells.Spell) map[string]any {
	device := e.deviceName()
	return map[string]any{"kind": slowKind, "since": ts(s.Started), "text": device + ": Handline is slow",
		"slow": map[string]any{"device": device, "seconds": s.Seconds, "causes": s.Causes, "programs": s.Programs}}
}

// slowNotice is the notice of the spell that is on; nil for one that opened too soon after a told one.
func (e *Env) slowNotice(id, kind string) map[string]any {
	s, ok := e.slowSpell()
	if !ok || s.Quiet {
		return nil
	}
	device := e.deviceName()
	return e.notice(id, kind, "Handline is slow", device, slowWords(device, s))
}

// slowWords is how long a request takes and why, in the notice's words.
func slowWords(device string, s slowspells.Spell) string {
	busy := device + " is busy"
	if n := len(s.Programs); n == 1 {
		busy += " with " + s.Programs[0]
	} else if n > 1 {
		busy += " with " + strings.Join(s.Programs[:n-1], ", ") + " and " + s.Programs[n-1]
	}
	var why string
	locked, loaded := slices.Contains(s.Causes, slowspells.CauseLocked), slices.Contains(s.Causes, slowspells.CauseBusy)
	switch {
	case locked && loaded:
		why = "Its database was locked, and " + busy
	case locked:
		why = "Its database was locked"
	case loaded:
		why = busy
	default:
		why = "The cause is Handline itself, not " + device
	}
	return fmt.Sprintf("Some screens take about %d s to load. %s", int(math.Round(s.Seconds)), why)
}

// slowSpells is daemon.slow: every spell kept, newest first, its times as the contract writes them.
func (e *Env) slowSpells(*rpc.Conn, map[string]any) (any, error) {
	all, err := slowspells.List(e.DB)
	if err != nil {
		return nil, err
	}
	spells := make([]any, 0, len(all))
	for _, s := range all {
		data, err := json.Marshal(s)
		if err != nil {
			return nil, err
		}
		var out map[string]any
		if err := json.Unmarshal(data, &out); err != nil {
			return nil, err
		}
		out["started_at"], out["last_slow_at"], out["ended_at"] = ts(s.Started), ts(s.LastSlow), nil
		if s.Ended != 0 {
			out["ended_at"] = ts(s.Ended)
		}
		for key, at := range map[string]int64{"start": s.Start.At, "worst": s.Worst.At, "latest": s.Latest.At} {
			if m, ok := out[key].(map[string]any); ok {
				m["at"] = ts(at)
			}
		}
		spells = append(spells, out)
	}
	return map[string]any{"spells": spells}, nil
}
