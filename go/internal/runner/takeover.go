package runner

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/atomicfile"
)

// A machine takes over as the master by itself when all of these hold (docs/several-machines.md, "Taking over by itself"): the master
// has not been seen for MasterGoneAfter; the relay, reached from here, shows no master answering; and this machine keeps a copy, is on
// the relay, and holds the freshest copy among the machines on it that keep one (Successor).

// MasterGoneAfter is how long a machine must not have seen the master before it may take over.
const MasterGoneAfter = 2 * time.Minute

// RelayProbeWait is how long the relay is given to show a master answering.
const RelayProbeWait = 10 * time.Second

// CopyHolder is one of the owner's machines that keeps a copy of the board, as the master's last heartbeat answer told it: the machine,
// its id on the relay, and the last transaction its copy held.
type CopyHolder struct {
	Node  string `json:"node"`
	Relay string `json:"relay,omitempty"`
	Upto  uint64 `json:"upto"`
}

// HoldersFile is where a runner keeps the copy holders its last heartbeat's answer listed.
func HoldersFile(home string) string { return filepath.Join(home, "copy-holders.json") }

// Successor is the machine that takes over from a master that is gone: the one among holders that is online with the highest copy, the
// highest node id on a tie; "" when none is. Every machine reads the same list, so each names the same one.
func Successor(holders []CopyHolder, online func(CopyHolder) bool) string {
	best := slices.IndexFunc(holders, func(h CopyHolder) bool { return h.Upto > 0 && online(h) })
	if best < 0 {
		return ""
	}
	pick := holders[best]
	for _, h := range holders {
		if h.Upto > 0 && online(h) && fresher(h, pick) {
			pick = h
		}
	}
	return pick.Node
}

// fresher is whether a ranks before b for taking over: the higher copy, the higher node id on a tie.
func fresher(a, b CopyHolder) bool { return a.Upto > b.Upto || a.Upto == b.Upto && a.Node > b.Node }

// waitBehind is how long self must have not seen the master, given base for the first in rank. The relay shows a standby only while
// it dials or probes, so one with a fresher copy may be missed: each such holder adds a wait in which it takes over first and
// answers on the relay as the master.
func waitBehind(base time.Duration, holders []CopyHolder, self CopyHolder) time.Duration {
	wait := base
	for _, h := range holders {
		if h.Upto > 0 && fresher(h, self) {
			wait += base * 3 / 2
		}
	}
	return wait
}

// keepHolders keeps the copy holders a heartbeat's answer listed.
func (r *Runner) keepHolders(raw any) {
	b, err := json.Marshal(raw)
	var holders []CopyHolder
	if err != nil || json.Unmarshal(b, &holders) != nil {
		return
	}
	if err := atomicfile.Write(HoldersFile(r.cfg.Home), string(b)); err != nil {
		r.cfg.Log("runner: the machines that keep a copy were not kept: %v", err)
	}
}

// holders is the copy holders as last kept.
func (r *Runner) holders() []CopyHolder {
	var out []CopyHolder
	if b, err := os.ReadFile(HoldersFile(r.cfg.Home)); err == nil {
		if json.Unmarshal(b, &out) != nil {
			out = nil
		}
	}
	return out
}

// sawMaster notes that the master answered now. A link that ends is no sign of it: a silent one is found out a heartbeat's wait late.
func (r *Runner) sawMaster() {
	r.mu.Lock()
	r.seenAt = time.Now()
	r.mu.Unlock()
}

// masterUnseenFor is how long the master has not been seen.
func (r *Runner) masterUnseenFor() time.Duration {
	r.mu.Lock()
	defer r.mu.Unlock()
	return time.Since(r.seenAt)
}

// takeoverDue is whether this machine takes over now, and why not when it does not. It reads the relay afresh each time.
func (r *Runner) takeoverDue() (bool, string) {
	if r.cfg.DBFile == "" || r.door() == nil {
		return false, "this daemon cannot serve as the main computer"
	}
	if files, err := boardcopy.List(boardcopy.Dir(r.cfg.Home)); err != nil || len(files) == 0 {
		return false, "no copy of the board is kept here"
	}
	holders := r.holders()
	self := r.self()
	if !slices.ContainsFunc(holders, func(h CopyHolder) bool { return h.Node == self }) {
		return false, "the main computer does not list this daemon as keeping a copy"
	}
	base := cmp.Or(r.cfg.Waits.MasterGone, MasterGoneAfter)
	if r.masterUnseenFor() < base {
		return false, "the main computer was seen a moment ago"
	}
	view, err := r.relayProbe()
	if err != nil {
		return false, "the relay was not reached: " + err.Error()
	}
	if view.Answered {
		return false, "the main computer answers on the relay"
	}
	var mine CopyHolder
	for _, h := range holders {
		if h.Node == self {
			mine = h
		}
	}
	if mine.Relay == "" { // a probe that got here is on the relay, which lists a machine the others, never itself
		return false, "this daemon is not on the relay"
	}
	if next := Successor(holders, func(h CopyHolder) bool { return h.Node == self || h.Relay != "" && view.Owners[h.Relay] }); next != self {
		return false, "the machine to take over is " + next
	}
	if r.masterUnseenFor() < waitBehind(base, holders, mine) {
		return false, "a machine with a fresher copy takes over first if it can"
	}
	return true, ""
}

// relayProbe is what the relay shows now.
func (r *Runner) relayProbe() (hlclient.RelayView, error) {
	if r.cfg.RelayProbe != nil {
		return r.cfg.RelayProbe(RelayProbeWait)
	}
	return hlclient.ProbeRelay(r.cfg.Home, RelayProbeWait)
}

// takeOverUnseen takes over from the copy when takeoverDue says so twice in a row, the second read being just before the promotion.
func (r *Runner) takeOverUnseen() {
	if r.promoting.Load() || r.stopping() {
		return
	}
	for range 2 {
		if due, why := r.takeoverDue(); !due {
			r.saidTakeover(why)
			return
		}
	}
	if err := r.claim(); err != nil {
		r.cfg.Log("runner: the main computer is gone, and this machine did not take over: %v", err)
		return
	}
	r.cfg.Log("runner: the main computer is gone, and this machine holds the freshest copy: it takes over")
	if _, err := r.takeOver(); err != nil {
		r.cfg.Log("runner: the take over from the copy failed: %v", err)
		return
	}
	r.becameMaster()
}

// saidTakeover logs why this machine does not take over, once for each reason.
func (r *Runner) saidTakeover(why string) {
	if r.takeoverSaid == why {
		return
	}
	r.takeoverSaid = why
	r.cfg.Log("runner: the main computer is not seen; this machine does not take over: %s", why)
}
