package daemon

import (
	"reflect"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/paths"
)

// ownLooks is what the master's own heartbeat says that is looked up on the machine, as last looked at: the lookups run programs, and the
// beat is read whenever someone asks for it.
type ownLooks struct {
	looking sync.Mutex    // held by the one that looks
	stale   chan struct{} // asks looksLoop for a look now
	mu      sync.Mutex    // guards the rest
	at      time.Time     // when the last look began
	last    ownLook
}

type ownLook struct {
	accounts    []runner.BeatAccount
	logins      map[string]bool // whether each account may start here, by its login alone
	clis        []string
	versions    map[string]string // the version of each CLI, by vendor
	cliUpdates  map[string]bool
	cliInstalls map[string]bool
	battery     bool
}

// ownBeat is the master's own heartbeat now, in the form a runner sends its own (nodes.Registry.Own).
func (d *Daemon) ownBeat() runner.Beat {
	b := d.ownLoad()
	b.Version, b.Platform, b.App = d.nodes.Version, runner.Platform(), d.app.beat()
	l := d.ownLook()
	b.Accounts, b.Has.CLIs, b.Has.CLIVersions, b.Battery = l.accounts, l.clis, l.versions, l.battery
	b.Has.CLIUpdates = l.cliUpdates
	b.Has.CLIInstalls = l.cliInstalls
	return b
}

// ownLoad is ownBeat's load, the newest sample's, and sessions alone (nodes.Registry.OwnLoad): nothing in it is looked up.
func (d *Daemon) ownLoad() runner.Beat {
	b := runner.Beat{Sessions: d.ownSessions()}
	if d.load != nil {
		if m := d.load.LatestMachine(); m != nil {
			b.Load = runner.LoadOf(*m, d.load)
		}
	}
	return b
}

// ownLook is the last look at this machine. One older than a heartbeat is looked at again behind the answer; only the first is waited for.
func (d *Daemon) ownLook() ownLook {
	l := &d.looks
	last, at := l.kept()
	switch {
	case at.IsZero():
		l.looking.Lock()
		defer l.looking.Unlock()
		if last, at = l.kept(); at.IsZero() {
			last = d.look()
		}
	case time.Since(at) >= runner.BeatEvery:
		select {
		case l.stale <- struct{}{}:
		default: // asked already
		}
	}
	return last
}

func (l *ownLooks) kept() (ownLook, time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.last, l.at
}

// look looks at this machine and keeps what it saw; d.looks.looking is held.
func (d *Daemon) look() ownLook {
	began := time.Now()
	accts := team.Accounts{Home: d.cfg.Home}
	now := ownLook{logins: map[string]bool{}, clis: runner.InstalledCLIs(), battery: runner.OnBattery()}
	now.versions = d.ownCLIVersions()
	now.cliUpdates = cliupdate.Available(paths.UserHome())
	now.cliInstalls = cliupdate.Installable()
	for _, a := range paths.ListAccounts(d.cfg.Home) {
		now.logins[a] = accts.MayStart(a)
	}
	for _, a := range runner.OwnLoggedInAccounts(d.cfg.Home) {
		stall := accts.Stalled(a.Name)
		in, asked := now.logins[a.Name]
		if !asked { // a folder the board has no account for
			in = accts.MayStart(a.Name)
		}
		if stall == nil && !in {
			continue // its folder names an account, with no login in it
		}
		a.LoginFailed = stall.LoginExpired()
		now.accounts = append(now.accounts, a)
	}
	l := &d.looks
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last, l.at = now, began
	return now
}

// looksLoop looks at this machine at start, then each heartbeat's time while someone follows node.status, so a login, an install or what
// stops its agents shows there by itself, and when ownLook finds its last look old.
func (d *Daemon) looksLoop() {
	defer d.wg.Done()
	t := time.NewTicker(runner.BeatEvery)
	defer t.Stop()
	d.ownLook()
	for {
		select {
		case <-d.stop:
			return
		case <-d.looks.stale:
		case <-t.C:
			if !d.hub.Subscribed("nodes") {
				continue
			}
		}
		d.lookAgain()
	}
}

// lookAgain looks at this machine, and tells node.status's readers once when the look or its blockers differ from what they were told.
func (d *Daemon) lookAgain() {
	d.looks.looking.Lock()
	was, _ := d.looks.kept()
	now := d.look()
	d.looks.looking.Unlock()
	stops := d.blocks.moved(d.placer.Blockers(d.nodes.Self, paths.ListAgents(d.cfg.Home)))
	if stops || !reflect.DeepEqual(was, now) {
		d.nodesChanged()
		d.refreshAgentViews()
	}
}

// ownBlocks is what stops the team's agents on this machine, as node.status's readers were last told it: its load, an account's pause and
// a session's opening change it with no write the nodes topic watches.
type ownBlocks struct {
	mu   sync.Mutex
	told []placement.Blocker // nil before the first read
	// differs is that a reader was since given another answer, so the readers do not all hold the same one even when it is told again.
	differs bool
}

// gave keeps that a reader was given now.
func (b *ownBlocks) gave(now []placement.Blocker) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.told == nil {
		b.told = now
	} else if !reflect.DeepEqual(b.told, now) {
		b.differs = true
	}
}

// moved is whether some reader holds another answer than now, which is then taken as told.
func (b *ownBlocks) moved(now []placement.Blocker) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	moved := b.differs || b.told != nil && !reflect.DeepEqual(b.told, now)
	b.told, b.differs = now, false
	return moved
}

// blockersOn is node.status's blockers of node (placement.Placer.Blockers).
func (d *Daemon) blockersOn(node string, team []string) any {
	now := d.placer.Blockers(node, team)
	if node == d.nodes.Self {
		d.blocks.gave(now)
	}
	return now
}

// ownSessions is the agents' sessions on this machine.
func (d *Daemon) ownSessions() []runner.BeatSession {
	open, err := db.OpenSessionsHere(d.db)
	if err != nil {
		d.cfg.Log("nodes: this machine's sessions were not read: %v", err)
		return nil
	}
	var out []runner.BeatSession
	for _, o := range open {
		s := runner.BeatSession{Agent: o.Agent, Handle: o.Terminal}
		if d.load != nil {
			s.Servers = d.load.ServersOf(s.Agent)
		}
		out = append(out, s)
	}
	return out
}
