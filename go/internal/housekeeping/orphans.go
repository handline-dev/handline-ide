package housekeeping

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/procload"
)

const (
	// OrphanAway is how long an agent must have had no session on this device before what it started is left over: one closed a
	// moment ago may be coming back (a restart, a move).
	OrphanAway = 30 * time.Minute
	// orphanStartSlack is how long before its conversation was recorded a session's own processes may have begun.
	orphanStartSlack = 120
)

// Here is an agent's session on this device.
type Here struct {
	Began int64 // when its conversation was started fresh; 0 when that is not kept
}

// Thing is one tree of processes an agent started.
type Thing struct {
	Agent string          // "" for a simulator several agents may have booted
	Procs []procload.Proc // the top first
	// StopAt is when it is left over enough to be ended, 0 while it is in use or kept.
	StopAt int64
	// Asked is why the person asked for it ("" when nothing marked it so), Ports what it listens on, Tab whether one of them is open
	// in a web tab.
	Asked     string
	Ports     []int
	Listeners *[]Listener
	Tab       bool
	away      bool // its agent had no session when it was looked at
}

// Memory is the bytes its processes hold.
func (t Thing) Memory() (bytes int64) {
	for _, p := range t.Procs {
		bytes += p.RSS
	}
	return bytes
}

// Orphans ends what agents started and left running, by who started it: a process tree is its agent's while every member that names
// an agent names that one, and it is left over once the agent has had no session on this device for OrphanAway, or a newer
// conversation replaced the one that started it. What cannot be told stays. It keeps in memory when each agent was first seen without a
// session, so after a restart of the daemon the wait begins again.
type Orphans struct {
	Log func(string)
	// Self is the daemon's process and App the app bundle it runs from, "" for none: neither they nor Handline's own are ever touched.
	Self int
	App  string
	// Processes is every process of the newest sample; ok false before the first.
	Processes func() ([]procload.Proc, bool)
	// Sessions is the agents with a session on this device now; an error ends nothing.
	Sessions func() (map[string]Here, error)
	// SimulatorAgents is every agent that may have booted the simulator that began at start; nil leaves one to its process's owner.
	SimulatorAgents func(start int64) ([]string, error)
	// Listening is the machine's listening sockets and Shown the ports open in a web tab; either not known keeps every server.
	Listening func() ([]procload.Listener, bool)
	Shown     func() ([]int, bool)
	// Watched is whether a person is looking at the agent's simulator or emulator, or a job holds it.
	Watched func(agent string) bool
	// Holds is whether the agent holds a device through hl sim, which stays its own across its conversations.
	Holds func(agent string) bool
	// Pinned is the folders kept for someone's own work.
	Pinned func() ([]string, error)
	// Cwd is a process's working directory and End ends a tree; nil asks lsof, and signals.
	Cwd func(pid int) string
	End func(Thing) error
	// Ended is told only after the sweep ends a tree successfully.
	Ended func(Thing)
	// Kill ends a tree a person stops; nil signals. End is what the sweep does by itself.
	Kill func(Thing) error
	// Done closes when the daemon stops; a read or an end must not keep it waiting.
	Done <-chan struct{}

	mu      sync.Mutex // one look at a time: Check and Stop come from different goroutines
	away    map[string]int64
	folders map[string]string // a thing's ID -> its folder, asked of the system once

	rowsMu sync.Mutex // never held while the system is asked or anything is ended: a runner's heartbeat reads Rows
	rows   []Row

	freshMu sync.Mutex
	fresh   *networkRead
	// ReadNetwork is a fresh socket and process read. Nil uses the system readers.
	ReadNetwork func(context.Context) ([]procload.Listener, []procload.Raw, error)
}

// Check ends each thing that is left over at now, and keeps what runs for Rows.
func (o *Orphans) Check(now int64) error {
	things, err := o.look(now)
	if err != nil {
		return err
	}
	end := o.End
	if end == nil {
		end = o.sweepKill
	}
	for _, t := range things {
		if t.StopAt == 0 || t.StopAt > now {
			continue
		}
		select {
		case <-o.Done:
			return nil
		default:
		}
		back, err := o.cameBack(t)
		if err != nil {
			return err
		}
		if back {
			continue
		}
		if err := end(t); err != nil {
			o.Log("orphans: process " + strconv.Itoa(t.Procs[0].PID) + " could not be stopped: " + err.Error())
		} else if o.Ended != nil {
			o.Ended(t)
		}
	}
	return nil
}

// look is Things, kept as the rows.
func (o *Orphans) look(now int64) ([]Thing, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	things, err := o.Things(now)
	if err != nil {
		return nil, err
	}
	o.keepRows(things, now)
	return things, nil
}

// cameBack is whether the agent of a tree that is due for having no session has one again: ending others takes long enough.
func (o *Orphans) cameBack(t Thing) (bool, error) {
	if !t.away {
		return false, nil
	}
	sessions, err := o.Sessions()
	if err != nil {
		return false, err
	}
	_, running := sessions[t.Agent]
	return running, nil
}

// Things is every tree an agent started, with when each is to end.
func (o *Orphans) Things(now int64) ([]Thing, error) {
	procs, ok := o.Processes()
	if !ok {
		return nil, nil
	}
	sessions, err := o.Sessions()
	if err != nil {
		return nil, err
	}
	pinned, err := o.Pinned()
	if err != nil {
		return nil, err
	}
	served := o.served()
	var out []Thing
	var seen []string
	for _, members := range o.trees(procs) {
		agents, simulator, err := o.owners(members)
		if err != nil {
			return nil, err
		}
		if len(agents) == 0 {
			continue
		}
		seen = append(seen, agents...)
		t := o.judge(members, agents, simulator, sessions, now)
		var server bool
		server, t.Ports, t.Listeners, t.Tab = served(members)
		if t.StopAt != 0 && (server || t.Asked != "" || o.pinned(members, pinned, t.StopAt <= now)) {
			t.StopAt = 0
		}
		out = append(out, t)
	}
	for a := range o.away {
		if !slices.Contains(seen, a) {
			delete(o.away, a)
		}
	}
	return out, nil
}

// judge is a tree as the sessions of its agents leave it: when it is to end, before what keeps it for itself.
func (o *Orphans) judge(members []procload.Proc, agents []string, simulator bool, sessions map[string]Here, now int64) Thing {
	t := Thing{Procs: members}
	if len(agents) == 1 {
		t.Agent = agents[0]
	}
	for _, p := range members {
		t.Asked = cmp.Or(t.Asked, p.Asked)
	}
	job := slices.ContainsFunc(members, func(p procload.Proc) bool { return p.Job })
	over, watched := true, false
	for _, a := range agents {
		watched = watched || device(members[0]) && o.Watched != nil && o.Watched(a)
		here, running := sessions[a]
		if !running {
			t.away = true
			t.StopAt = max(t.StopAt, o.awaySince(a, now)+int64(OrphanAway.Seconds()))
			continue
		}
		delete(o.away, a)
		// What the session runs has a living parent, and a conversation may begin in a process older than it (/clear): only a
		// tree whose parent has gone can be an earlier conversation's.
		older := members[0].PPID <= 1 && here.Began > 0 && members[0].Start < here.Began-orphanStartSlack
		kept := job || device(members[0]) && o.Holds(a)
		over = over && !simulator && !kept && older
		t.StopAt = max(t.StopAt, now)
	}
	if !over || watched {
		t.StopAt = 0
	}
	return t
}

// awaySince is when agent was first seen with no session here.
func (o *Orphans) awaySince(agent string, now int64) int64 {
	if o.away == nil {
		o.away = map[string]int64{}
	}
	if _, ok := o.away[agent]; !ok {
		o.away[agent] = now
	}
	return o.away[agent]
}

// served says of a tree the ports it listens on, whether one is open in a web tab, and whether it is a server to keep: one of those,
// or any server while that cannot be said. With the sockets not read yet every tree is kept.
func (o *Orphans) served() func([]procload.Proc) (keep bool, ports []int, listeners *[]Listener, tab bool) {
	listeners, listened := o.Listening()
	shown, known := o.Shown()
	return func(members []procload.Proc) (keep bool, ports []int, addresses *[]Listener, tab bool) {
		keep = !listened
		found := []Listener{}
		for _, l := range listeners {
			if !slices.ContainsFunc(members, func(p procload.Proc) bool { return p.PID == l.PID }) {
				continue
			}
			open := slices.Contains(shown, l.Port)
			keep, tab = keep || open || !known, tab || open
			ports = append(ports, l.Port)
			found = append(found, Listener{Address: l.Addr, Port: l.Port})
		}
		slices.Sort(ports)
		slices.SortFunc(found, func(a, b Listener) int {
			return cmp.Or(cmp.Compare(a.Port, b.Port), cmp.Compare(a.Address, b.Address))
		})
		if listened {
			found = slices.Compact(found)
			addresses = &found
		}
		return keep, slices.Compact(ports), addresses, tab
	}
}

// device is whether a tree is a booted simulator or emulator.
func device(top procload.Proc) bool {
	name := program(top)
	return name == "launchd_sim" || name == "emulator" || strings.HasPrefix(name, "qemu-system-")
}

// pinned is whether a member of a tree that is due works in a pinned folder; asking each process is left to those that are due.
func (o *Orphans) pinned(members []procload.Proc, pinned []string, due bool) bool {
	if !due || len(pinned) == 0 {
		return false
	}
	for _, p := range members {
		cwd := o.cwd(p.PID)
		if cwd == "" { // it may be working in one
			return true
		}
		cwd = paths.Resolved(cwd)
		if slices.ContainsFunc(pinned, func(root string) bool { return under(cwd, paths.Resolved(root)) }) {
			return true
		}
	}
	return false
}

func under(path, root string) bool {
	return root != "" && (path == root || strings.HasPrefix(path, root+string(filepath.Separator)))
}
