package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/atomicfile"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// The master moved by hand (docs/several-machines.md section 4): node.promote, or runner.promote from the master, makes
// this runner the master, and a runner whose master is gone looks for the one that is master now among the shared devices its
// heartbeats were told of.

// HandoverWait is how long a master handing over waits for this machine to hold its last change; node.promote waits twice that for
// its answer, then takes over without it.
const HandoverWait = 30 * time.Second

// DoorsFile is where a runner keeps the shared devices and their doors, as its last heartbeat's answer listed them.
func DoorsFile(home string) string { return filepath.Join(home, "master-doors.json") }

// master is the master this runner obeys now.
func (r *Runner) master() joined.Master {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cfg.Master
}

// obey makes m the master this runner obeys, kept for its next start.
func (r *Runner) obey(m joined.Master) {
	r.recordMu.Lock()
	defer r.recordMu.Unlock()
	r.mu.Lock()
	next := r.cfg.Master
	next.Addrs, next.Fingerprint, next.Signer, next.Node, next.Number, next.Version = m.Addrs, m.Fingerprint, m.Signer, m.Node, m.Number, m.Version
	same := reflect.DeepEqual(r.cfg.Master, next)
	r.cfg.Master = next
	r.mu.Unlock()
	if same {
		return
	}
	if _, err := joined.Update(r.cfg.Home, next.Token, func(kept *joined.Master) {
		kept.Addrs, kept.Fingerprint, kept.Signer, kept.Node, kept.Number, kept.Version = next.Addrs, next.Fingerprint, next.Signer, next.Node, next.Number, next.Version
	}); err != nil {
		r.cfg.Log("runner: the main computer %s was not kept for the next start: %v", next.First(), err)
	}
}

// heard is what a master's hello says of it, set on the master this runner obeys: an older master than the one it obeys is refused.
func (r *Runner) heard(m joined.Master, says hlclient.MasterSays) (joined.Master, error) {
	if m.Node != "" && says.Node != m.Node && !says.Above(m.Number, m.Node) || says.Number < m.Number {
		return m, fmt.Errorf("%s is the main computer, number %d, below the %d this runner obeys", m.First(), says.Number, m.Number)
	}
	if says.Node != "" {
		m.Node = says.Node
	}
	m.Number = max(m.Number, says.Number)
	m.Version = says.Version
	return m, nil
}

// keepDoors keeps the doors a heartbeat's answer listed.
func (r *Runner) keepDoors(raw any) {
	b, err := json.Marshal(raw)
	var doors []NodeDoor
	if err != nil || json.Unmarshal(b, &doors) != nil {
		return
	}
	if reflect.DeepEqual(doors, r.doors()) {
		return
	}
	if err := atomicfile.Write(DoorsFile(r.cfg.Home), string(b)); err != nil {
		r.cfg.Log("runner: the shared devices were not kept: %v", err)
	}
}

// doors is the shared devices with a door, as last kept.
func (r *Runner) doors() []NodeDoor {
	var out []NodeDoor
	if b, err := os.ReadFile(DoorsFile(r.cfg.Home)); err == nil {
		json.Unmarshal(b, &out)
	}
	return out
}

// lookForMaster asks each of the owner's other machines at once at its door, pinned to its fingerprint, who is master there, and
// obeys the highest one not below the master obeyed now. Only a master listens, so only a master answers.
func (r *Runner) lookForMaster() bool {
	if r.masterAnswers(r.otherDoors(), nil) {
		r.sawMaster()
		return true
	}
	return false
}

// otherDoors is the doors of the owner's other machines.
func (r *Runner) otherDoors() []hlclient.Door {
	var asks []hlclient.Door
	for _, d := range r.doors() {
		if d.Node != r.self() {
			asks = append(asks, hlclient.Door{Node: d.Node, Addr: d.Addr, FP: d.FP, Signer: d.Signer})
		}
	}
	return asks
}

// masterAnswers asks doors at once and is whether a master not below the one obeyed answers at one; it is obeyed there from then on,
// unless over closed meanwhile.
func (r *Runner) masterAnswers(doors []hlclient.Door, over <-chan struct{}) bool {
	best, says, ok := hlclient.Highest(doors, r.master().Token, Client+"-ask")
	m := r.master() // as it is after the wait for the answers
	if !ok {
		return false
	}
	select {
	case <-over:
		return false
	case <-r.stop:
		return false
	default:
	}
	if _, err := r.heard(m, says); err != nil {
		return false
	}
	if slices.Contains(m.Addrs, best.Addr) && best.FP == m.Fingerprint && best.Signer == m.Signer {
		return true
	}
	r.cfg.Log("runner: %s is the main computer now, number %d, at %s", best.Node, says.Number, best.Addr)
	m.Addrs, m.Fingerprint, m.Signer, m.Node, m.Number = []string{best.Addr}, best.FP, best.Signer, best.Node, says.Number
	r.obey(m)
	return true
}

// masterDoors is each door of m, as a machine to ask.
func masterDoors(m joined.Master) []hlclient.Door {
	doors := make([]hlclient.Door, len(m.Addrs))
	for i, addr := range m.Addrs {
		doors[i] = hlclient.Door{Node: m.Node, Addr: addr, FP: m.Fingerprint, Signer: m.Signer}
	}
	return doors
}

// self is this machine's node id.
func (r *Runner) self() string { return joined.NodeIDOf(r.cfg.Home) }

// Promoted is closed once node.promote or runner.promote made this machine the master: main stops the runner and starts it again, as master.
func (r *Runner) Promoted() <-chan struct{} { return r.promoted }

// promote is node.promote: the master hands over (node.handover), or, when it does not answer, this machine takes over from its copy;
// the copy becomes this home's board and, once the answer is sent, the daemon starts again as master.
func (r *Runner) promote(c *rpc.Conn, _ map[string]any) (any, error) {
	if err := r.claim(); err != nil {
		return nil, err
	}
	got, err := r.takeOver()
	if err != nil {
		return nil, err
	}
	c.AfterReply(r.becameMaster)
	c.IfUnsent(r.becameMaster) // the board is this machine's already, whether or not the caller still waits
	return got, nil
}

// promoteAsked is runner.promote, the master's device.make_master: it answers once this machine can take over, then takes over as
// node.promote does, the master handing over on this same link.
func (r *Runner) promoteAsked() (any, error) {
	if err := r.claim(); err != nil {
		return nil, err
	}
	r.wg.Add(1) // under the link's call, so Close has not stopped waiting yet
	go func() {
		defer r.wg.Done()
		if _, err := r.takeOver(); err != nil {
			r.cfg.Log("runner: the main computer asked this machine to take over, and it did not: %v", err)
			return
		}
		r.becameMaster()
	}()
	return map[string]any{"accepted": true}, nil
}

// stopping is whether Close has run.
func (r *Runner) stopping() bool {
	select {
	case <-r.stop:
		return true
	default:
		return false
	}
}

// becameMaster has main start the daemon again, as master.
func (r *Runner) becameMaster() { r.promoteOnce.Do(func() { close(r.promoted) }) }

// claim marks this machine as being made the master, refused when it already is or cannot be: no board file, no door or no copy.
func (r *Runner) claim() error {
	if r.cfg.DBFile == "" {
		return rpc.Refused("this runner has no board file to take over to", "board", "")
	}
	if r.door() == nil {
		return rpc.Refused("this machine has no network door to serve as the main computer (handlined -listen)", "door", "")
	}
	if r.unshared.Load() {
		return rpc.Refused("this device is not shared: turn on Share on it first", "share", "")
	}
	if files, err := boardcopy.List(boardcopy.Dir(r.cfg.Home)); err != nil {
		return err
	} else if len(files) == 0 {
		return rpc.Refused("this machine keeps no copy of the board: only shared devices do, once they have pulled one", "copy", "")
	}
	if !r.promoting.CompareAndSwap(false, true) {
		return rpc.Refused("this machine is already being made the main computer", "state", "")
	}
	return nil
}

// takeOver makes this claimed machine the master: handed over by the master on the link, or from its copy when the master does not
// answer. Failed, the claim is let go; made the master, it stays so until the start again.
func (r *Runner) takeOver() (got map[string]any, err error) {
	if _, err := joined.Step(r.cfg.Home, joined.TakeOver, joined.With{}); err != nil {
		r.promoting.Store(false)
		return nil, err
	}
	var handed *rpc.Link // the link the main computer handed over on
	defer func() {
		if err != nil {
			r.promoting.Store(false)
			r.tookOverNot(handed, err)
		}
	}()
	m := r.master()
	p := joined.Promotion{Number: max(m.Number, 1) + 1, From: m.Node}
	l := r.linked()
	if l != nil {
		r.cfg.Log("runner: asking the main computer to hand over")
		got, err := l.Call("node.handover", map[string]any{"confirms": true}, 2*HandoverWait)
		var refused *rpc.Error
		switch {
		case errors.As(err, &refused): // it answered no: nothing moves
			return nil, fmt.Errorf("the main computer did not hand over: %w", err)
		case r.stopping(): // the link ended because this runner stops: that is no word from the master
			return nil, fmt.Errorf("this runner stopped while the main computer handed over: %w", err)
		case err != nil: // no answer: it may have stepped down meanwhile, or asks the shared devices once it runs again
			r.cfg.Log("runner: the main computer did not answer the handover (%v), so this machine takes over from its copy", err)
			l.Close() // a pull holds r.pulling while it waits on this link: end its calls, not wait them out
		default:
			if n, ok := rpc.AsInt(got["number"]); ok && n > m.Number {
				p.Number = n
			}
			r.keepHandover(got)
			handed = l // it joins this machine as a runner once told it took over
		}
	}
	r.pulling.Lock()
	defer r.pulling.Unlock()
	if handed == nil && r.unshared.Load() { // its Share went off while it waited: the mirror dropped the copy
		return nil, errors.New("this machine is no longer shared, so it keeps no copy to take over from")
	}
	r.leading = true // no pull writes into the copy from here
	if err := r.lead(boardcopy.Dir(r.cfg.Home), m, p); err != nil {
		r.leading = false
		return nil, err
	}
	if handed != nil {
		if _, err := l.Call("node.took_over", map[string]any{}, HandoverWait); err != nil {
			r.cfg.Log("runner: the old main computer was not told this machine took over (%v): it finds out by asking", err)
		}
	}
	r.cfg.Log("runner: made the main computer, number %d", p.Number)
	return map[string]any{"number": p.Number, "handed_over": handed != nil}, nil
}

// tookOverNot steps back to a runner after a take over that did not finish, for why, and tells the main computer that handed over on
// handed at once; one not told here hears it with a heartbeat.
func (r *Runner) tookOverNot(handed *rpc.Link, why error) {
	st, err := joined.Step(r.cfg.Home, joined.Failed, joined.With{Why: why.Error()})
	if err != nil {
		r.cfg.Log("runner: the failed take over was not kept: %v", err)
	}
	if handed == nil {
		return
	}
	defer handed.Close() // the link ending has the old main computer check, if it did not take the word
	if st.Untold == nil {
		return
	}
	if _, err := handed.Call("node.handover_failed", map[string]any{"reason": st.Untold.Why, "at": st.Untold.At}, HandoverWait); err != nil {
		r.cfg.Log("runner: the old main computer was not told this machine did not take over: %v", err)
	} else if err := joined.Told(r.cfg.Home, st.Untold.At); err != nil {
		r.cfg.Log("runner: that the main computer was told was not kept: %v", err)
	}
}

// lead makes this home the master: the copy restored as its board, p kept for its first start, and its join token its own device.
func (r *Runner) lead(dir string, m joined.Master, p joined.Promotion) error {
	ready := func(restored string) error {
		if err := store.Openable(restored); err != nil {
			return err
		}
		// Before the swap: a start cut off after it sets aside no cluster board as its own.
		return joined.ForgetBoard(r.cfg.Home)
	}
	if err := restore(dir, r.cfg.DBFile, time.Now(), ready); err != nil {
		return fmt.Errorf("the copy did not restore: %w", err)
	}
	r.restoreStores()
	if err := r.bindPromotionLogins(); err != nil {
		r.cfg.Log("runner: could not preserve all AI login paths on promotion: %v", err)
	}
	// The first start as master proves the devices and owners of the board taken over (fillProved): only a takeover drops the marker.
	if err := protected.New(r.cfg.Home).Delete(devices.GenerationNS, devices.GenerationName); err != nil {
		return err
	}
	if _, err := joined.Step(r.cfg.Home, joined.Restored, joined.With{Lead: &joined.Lead{Master: m, Promotion: p}}); err != nil {
		return err
	}
	return joined.Finish(r.cfg.Home)
}

// restoreStores makes each person's store file of this home (people/<person>/store.sqlite) from the copy kept in that person's folder, a
// store already there set aside as the board is: the first start as master attaches them, so conversations and usage carry on. A copy that
// does not restore is told and left, and that person's store begins empty.
func (r *Runner) restoreStores() {
	people, err := os.ReadDir(paths.PeopleDir(r.cfg.Home))
	if err != nil {
		return
	}
	for _, e := range people {
		dir := boardcopy.StoreDir(r.cfg.Home, e.Name())
		if files, err := boardcopy.List(dir); err != nil || len(files) == 0 {
			continue
		}
		if err := restore(dir, store.PersonStorePath(r.cfg.Home, e.Name()), time.Now(), nil); err != nil {
			r.cfg.Log("runner: the copy of the store of %s did not restore, so it begins empty here: %v", e.Name(), err)
		}
	}
}

// door is where this machine would serve as master now.
func (r *Runner) door() *Door {
	if r.cfg.Door == nil {
		return nil
	}
	return r.cfg.Door()
}

// restore makes the file at dest from the copy in dir: a database already there is set aside first, unchanged. ready, when set,
// is given the restored file before anything moves, and its error leaves dest as it was.
func restore(dir, dest string, now time.Time, ready func(path string) error) error {
	tmp := dest + ".restoring"
	os.Remove(tmp)
	if err := boardcopy.Restore(dir, tmp); err != nil {
		return err
	}
	if ready != nil {
		if err := ready(tmp); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	aside := freeAside(filepath.Dir(dest), now)
	for _, s := range []string{"", "-wal", "-shm"} {
		if err := os.Rename(dest+s, aside+s); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return os.Rename(tmp, dest)
}

// freeAside is a set-aside board's name in dir for now that no file has yet, with its -wal and -shm: a board set aside in the same
// second keeps its own.
func freeAside(dir string, now time.Time) string {
	base := filepath.Join(dir, "db.set-aside-"+strconv.FormatInt(now.Unix(), 10))
	for n := 0; ; n++ {
		name := base + ".sqlite"
		if n > 0 {
			name = base + "-" + strconv.Itoa(n) + ".sqlite"
		}
		if !anyOf(name, "", "-wal", "-shm") {
			return name
		}
	}
}

// anyOf is whether a file is at name with any of the suffixes.
func anyOf(name string, suffixes ...string) bool {
	for _, s := range suffixes {
		if _, err := os.Lstat(name + s); !errors.Is(err, fs.ErrNotExist) {
			return true
		}
	}
	return false
}
