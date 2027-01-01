// Package procload knows every process on the machine and whose it is: the agent that started it, found by the HANDLINE_AGENT in the
// process's environment (which survives a child that daemonizes and is reparented to init) or, failing that, by an ancestor that is
// the agent's terminal pane or already owned. A process no agent owns is Handline's own (the daemon, the app and their descendants) or
// the rest of the machine's. It samples each process's CPU (the change in its CPU time and its reaped children's between two samples, see cpu) and memory, keeps the last Keep of samples in memory, rolls each agent up by the minute into the database for a week, and
// serves it as one read. It also reads the listening sockets every ListenEvery seconds and gives each agent the servers it holds. It only reads: no limit is applied from here.
package procload

import (
	"cmp"
	"context"
	"database/sql"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/sessiontoken"
	"github.com/handline/handline/go/scheduler/sysres"
)

const (
	agentEnv = "HANDLINE_AGENT"
	keyEnv   = "HANDLINE_AGENT_KEY" // the key of the agent a launch is for, which a rename does not change
	homeEnv  = "HANDLINE_HOME"
	// ownerAgentEnv and ownerHomeEnv name the agent whose tool started a process of a scratch Handline (a test app, a scratch daemon)
	// and the home that agent is of: the scratch process has a home of its own and no agent of its own, so these are what ties it to the
	// agent that started it once nothing above it is that agent's.
	ownerAgentEnv = "HANDLINE_OWNER_AGENT"
	ownerHomeEnv  = "HANDLINE_OWNER_HOME"
	jobEnv        = "HANDLINE_JOB" // hl detach sets it for the job it starts, and so for all the job runs
	askedEnv      = "HANDLINE_ASKED"
	// Every is how often the processes are sampled.
	Every = 5 * time.Second
	// Keep is how long the samples, and a process's last row once it ends, stay in memory.
	Keep = 15 * time.Minute
	// Retain is how long the per-minute rows stay in the database.
	Retain = 7 * 24 * time.Hour
	// partMax is how many processes of Handline's own and of the rest the read lists, each (the heaviest by CPU, then memory).
	partMax = 20
	topN    = 3
)

// How a process was found to be an agent's.
const (
	ViaEnv  = "env"  // HANDLINE_AGENT in its environment
	ViaTree = "tree" // a descendant of the agent's terminal pane or of a process found by its environment, or a simulator it booted
)

// Proc is one process at a sample.
type Proc struct {
	PID, PPID int
	Agent     string // "" when no agent owns it
	Via       string // ViaEnv or ViaTree; "" when unowned
	Own       bool   // no agent's, and Handline's own: the daemon, the app, or a descendant of either
	Cmd       string
	exe       string
	invoked   string
	Start     int64   // epoch seconds
	CPU       float64 // percent of one core over the time since the last sample
	RSS       int64   // memory in bytes (Raw.RSS)
	At        int64   // the sample this row is from
	Gone      bool    // it ended after At: this is its last row
	// Mine is whether the process is proven this home's: under one of its panes, its HANDLINE_HOME is the home, or it descends from a
	// session the home recorded. A HANDLINE_AGENT alone is not proof: another daemon on this machine may have an agent of that name.
	Mine bool
	// Hidden is that its environment cannot be read (a system program such as /bin/sh, or another user's), so it says nothing of whose
	// it is; Job that it is, or was started by, an hl detach job (HANDLINE_JOB).
	Hidden, Job bool
	// Asked is why the person asked for it, "" for a process not marked so (hl detach --asked).
	Asked string
}

// Executable is the path of the program the process runs, its command line's first word where that could not be read.
func (p Proc) Executable() string {
	if p.exe != "" {
		return p.exe
	}
	first, _, _ := strings.Cut(p.Cmd, " ")
	return first
}

// Processes is every process of the latest sample; ok false before the first, and once the latest is too old to act on.
func (t *Tracker) Processes() ([]Proc, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	fresh := t.samples > 0 && time.Since(t.sampled) < time.Minute
	return append([]Proc(nil), t.cur...), fresh
}

// ProcEnv is what a process's environment says of whose it is.
type ProcEnv struct {
	Agent string // HANDLINE_AGENT
	Key   string // HANDLINE_AGENT_KEY
	Home  string // HANDLINE_HOME
	// OwnerAgent and OwnerHome are HANDLINE_OWNER_AGENT and HANDLINE_OWNER_HOME.
	OwnerAgent, OwnerHome string
	Job                   bool   // HANDLINE_JOB is set
	Asked                 string // HANDLINE_ASKED: why the person asked for it (hl detach --asked)
}

// owner is whose a process is and whether that is proven (Proc.Mine).
type owner struct {
	agent, via string
	mine, job  bool
	asked      string
}

// Use is a sum over processes.
type Use struct {
	CPU       float64
	RSS       int64
	Processes int
}

type key struct {
	pid   int
	start int64
}

// cpuMark is a process's CPU reading at a sample: its own time, its reaped children's when rusage read it, and when it was read.
type cpuMark struct {
	own, reaped float64
	at          float64 // Raw.At, or the sample's time
	rusage      bool
	ppid        int
	owed        float64 // time of children gone at that sample that its reaped time did not hold yet
}

type sample struct {
	At      int64
	Machine sysres.Machine
	Agents  map[string]Use // "" is every unowned process
}

type minuteAcc struct {
	minute         int64
	n              int
	cpuSum, cpuMax float64
	rssSum, rssMax int64
	procsMax       int
}

// Tracker samples the processes. Set the fields before Sample or Run.
type Tracker struct {
	// Panes is each agent's terminal pane process, the root of its tree; nil or empty leaves only the environment to go by.
	Panes func() map[string]int
	// Table is the process table; nil runs ps.
	Table func() ([]Raw, error)
	// EnvOf is a process's environment (ok false when it cannot be read); nil reads it from the system.
	EnvOf func(pid int) (ProcEnv, bool)
	// Machine reads the machine's memory and load; nil reads this one.
	Machine func() (sysres.Machine, error)
	// SimulatorOf is whose a simulator that began at start is, asked once per process, "" for none: it holds no agent in its
	// environment and no agent is its ancestor. nil leaves simulators unowned.
	SimulatorOf func(start int64) string
	// Listen reads the machine's listening TCP sockets; nil runs lsof.
	Listen func() ([]Listener, error)
	// PageProbe checks a new server's HTTP response. Nil uses the local HTTP probe.
	PageProbe func(Server) bool
	// Disk is the free and total bytes of the volume holding a path; nil is statfs.
	Disk func(path string) (free, total int64, err error)
	// Kill sends SIGTERM to a process for StopServer; nil does it for real.
	Kill func(pid int) error
	// Group is the process group a process leads, 0 when it leads none or cannot be read; nil asks the system.
	Group func(pid int) int
	// Getsid is a process's session id, which tells a Codex tool child from the session's own process; nil asks the system.
	Getsid func(pid int) (int, error)
	// Self is the daemon's process; 0 is this one.
	Self int
	// Interval is how often Run samples; zero is Every. A test shortens it.
	Interval time.Duration
	// ReadTimeout bounds one sampling read; zero uses the fixed limit. Tests may shorten it.
	ReadTimeout time.Duration
	// App is the app bundle the daemon runs from, whose processes are Handline's own; "" finds it in this executable's path.
	App  string
	Home string
	// DB receives the per-minute rows; nil keeps none.
	DB  *sql.DB
	Log func(string)
	// Measured, when set, receives the whole machine's CPU (percent of the whole machine) and cores at each sample from the second on,
	// under the Tracker's lock.
	Measured func(at int64, pct float64, cores int)

	sampleMu  sync.Mutex // serializes sample publication while listener probes run outside mu
	mu        sync.Mutex // never held across a use of DB that writes: a write transaction may be waiting for it
	marks     map[key]cpuMark
	read      float64       // when the last table began to be read (Raw.Listed, else the sample's time)
	owners    map[key]owner // the environment's answer, kept per process: "" is read and has none
	sticky    map[key]owner // an owner found once by the tree, kept: a child whose parent ended and was reparented stays its agent's
	simAsked  map[key]bool  // the simulators SimulatorOf was asked of
	terms     map[key]bool  // the terminal servers found above a pane, kept while they live
	exeApp    string        // the app bundle this executable is in, read once
	exeRead   bool
	cur       []Proc
	listeners []Listener
	listenAt  int64
	servers   map[string][]Server
	relisten  chan struct{} // closed when a read begun after it is taken in, made by Relisten
	ended     map[key]Proc
	ring      []sample
	machine   sysres.Machine
	at        int64
	sampled   time.Time // when the latest sample was taken, by this machine's clock
	acc       map[string]*minuteAcc
	cost      time.Duration // the last sample's own time
	costSum   time.Duration
	samples   int
	lastPrun  int64
}

// agentOf is the key of the agent a process's HANDLINE_AGENT names (its name, or a key), with whether it is proven this home's
// (Proc.Mine). A process whose HANDLINE_HOME is another home is no agent's by its environment; only a pane of this home above it makes
// it one.
func (t *Tracker) agentOf(pid int) (owner, bool) {
	read := envOf
	if t.EnvOf != nil {
		read = t.EnvOf
	}
	env, ok := read(pid)
	if env.Agent == "" || env.Home != "" && t.Home != "" && !sameDir(env.Home, t.Home) {
		// A scratch Handline's process names the agent that started it and that agent's home: this home's agent is then its owner.
		if env.OwnerAgent != "" && env.OwnerHome != "" && t.Home != "" && sameDir(env.OwnerHome, t.Home) {
			o := t.ownerNamed(pid, env.OwnerAgent)
			o.mine, o.job, o.asked = true, env.Job, env.Asked
			return o, ok
		}
		return owner{job: env.Job, asked: env.Asked}, ok
	}
	var o owner
	if env.Home != "" && t.Home != "" && actor.KindOf(env.Key) == actor.Agent {
		o = owner{agent: env.Key, via: ViaEnv}
	} else {
		o = t.ownerNamed(pid, env.Agent)
	}
	o.mine, o.job, o.asked = o.mine || env.Home != "" && t.Home != "", env.Job, env.Asked
	return o, ok
}

// ownerNamed is the owner of process pid, which names agent: the key of the agent, and proof when the process descends from one of its
// sessions; the caller adds the proof a home gives.
func (t *Tracker) ownerNamed(pid int, agent string) owner {
	o := owner{agent: agent, via: ViaEnv}
	k := paths.AgentKey(t.Home, agent)
	if k != "" && t.descends(k, pid) {
		o.mine = true
	} else if s := t.sessionOf(pid); s != "" {
		k, o.mine = s, true // a session started under a name a rename has taken since, or given to another: the agent it descends from
	}
	if k != "" {
		o.agent = k
	}
	return o
}

// sameDir is whether a and b name one directory. Only the path is compared: it runs under the lock, so it touches no disk.
func sameDir(a, b string) bool { return filepath.Clean(a) == filepath.Clean(b) }

// sessionOf is the agent whose recorded session process pid descends from, "" for none or with no home to read them in.
func (t *Tracker) sessionOf(pid int) string {
	if t.Home == "" {
		return ""
	}
	return sessiontoken.New(t.Home).AgentOf(pid)
}

// descends is whether pid descends from a session recorded for agent: one record read, where sessionOf reads them all.
func (t *Tracker) descends(agent string, pid int) bool {
	return t.Home != "" && sessiontoken.New(t.Home).Verify(agent, pid)
}

// Listeners is the listening sockets of the last read; ok false before one was read.
func (t *Tracker) Listeners() ([]Listener, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Listener(nil), t.listeners...), t.listeners != nil
}

// Sample measures every process once; now is epoch seconds.
func (t *Tracker) Sample(now int64) error {
	return t.sample(context.Background(), now)
}

func (t *Tracker) sample(ctx context.Context, now int64) error {
	var done rolled
	began := time.Now()
	inputs, err := t.readInputs(ctx, now)
	if err != nil {
		return err
	}
	rows, listeners, panes := inputs.rows, inputs.listeners, inputs.panes
	read, woken, m := inputs.read, inputs.woken, inputs.machine
	defer func() { t.write(done) }() // only a sample that reached publication may write after it releases the locks

	t.sampleMu.Lock()
	defer t.sampleMu.Unlock()
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.marks == nil {
		t.marks, t.owners, t.sticky, t.ended, t.acc = map[key]cpuMark{}, map[key]owner{}, map[key]owner{}, map[key]Proc{}, map[string]*minuteAcc{}
		t.simAsked = map[key]bool{}
	}
	procs := t.attribute(rows, panes, now)
	t.markOwn(procs, panes)
	sockets := t.listeners
	if read { // a failed read (nil) keeps the last one, and the next waits ListenEvery too
		if t.relisten == nil { // a Relisten since this read began wants another
			t.listenAt = now
		}
		if listeners != nil {
			sockets = listeners
		}
	}
	servers := serversOfWithSID(sockets, procs, panes, os.Getpid(), t.sessionID)
	previous := t.servers
	t.mu.Unlock()
	t.markPages(servers, previous, sockets)
	t.mu.Lock()
	seen := make(map[key]bool, len(procs))
	for _, p := range procs {
		seen[key{p.PID, p.Start}] = true
	}
	for _, old := range t.cur {
		k := key{old.PID, old.Start}
		if !seen[k] {
			if old.Agent != "" {
				old.Gone = true
				t.ended[k] = old
			}
			delete(t.marks, k)
			delete(t.owners, k)
			delete(t.sticky, k)
		}
	}
	for k, p := range t.ended {
		if now-p.At > int64(Keep/time.Second) {
			delete(t.ended, k)
		}
	}
	t.cur, t.machine, t.at, t.sampled = procs, m, now, time.Now()
	t.listeners = sockets
	t.servers = servers
	if woken != nil {
		close(woken)
	}
	by := map[string]Use{}
	for _, p := range procs {
		u := by[p.Agent]
		u.CPU, u.RSS, u.Processes = u.CPU+p.CPU, u.RSS+p.RSS, u.Processes+1
		by[p.Agent] = u
	}
	t.ring = append(t.ring, sample{At: now, Machine: m, Agents: by})
	if len(t.ring) >= 2 && m.Cores > 0 && t.Measured != nil { // the first sample has no CPU yet
		var all float64
		for _, u := range by {
			all += u.CPU
		}
		t.Measured(now, all/float64(m.Cores), m.Cores)
	}
	if over := len(t.ring) - int(Keep/Every); over > 0 {
		t.ring = append(t.ring[:0:0], t.ring[over:]...)
	}
	done = t.roll(now, by)
	t.cost = time.Since(began)
	t.costSum += t.cost
	t.samples++
	return nil
}

// attribute turns the table into processes with their owner and CPU, and forgets the marks of processes that are not in it.
func (t *Tracker) attribute(rows []Raw, panes map[string]int, now int64) []Proc {
	byPID := make(map[int]*Raw, len(rows))
	for i := range rows {
		byPID[rows[i].PID] = &rows[i]
	}
	paneAgent := map[int]string{}
	for agent, pid := range panes {
		paneAgent[pid] = agent
	}
	known := map[int]owner{}
	hidden, jobs, asked := map[int]bool{}, map[int]bool{}, map[int]string{}
	// The environment decides first; it is read once per process, since a process's environment does not change.
	for i := range rows {
		r := &rows[i]
		k := key{r.PID, r.Start}
		o, ok := t.owners[k]
		if !ok {
			var read bool
			if o, read = t.agentOf(r.PID); read {
				t.owners[k] = o
			}
			hidden[r.PID] = !read
		}
		jobs[r.PID], asked[r.PID] = o.job, o.asked
		if o.agent != "" {
			known[r.PID] = o
		} else if s := t.sticky[k]; s.agent != "" {
			known[r.PID] = s
		} else if t.SimulatorOf != nil && !t.simAsked[k] && simulator(r.Exe, r.Cmd) {
			t.simAsked[k] = true
			if a := t.SimulatorOf(r.Start); a != "" {
				known[r.PID] = owner{agent: a, via: ViaTree, mine: true}
			}
		}
	}
	var resolve func(pid int, depth int) owner
	resolve = func(pid int, depth int) owner {
		if o, ok := known[pid]; ok {
			return o
		}
		o := owner{}
		if a, ok := paneAgent[pid]; ok {
			o = owner{agent: a, via: ViaTree, mine: true}
		} else if r := byPID[pid]; r != nil && depth < 64 && r.PPID > 1 && r.PPID != pid {
			if up := resolve(r.PPID, depth+1); up.agent != "" {
				o = owner{agent: up.agent, via: ViaTree, mine: up.mine}
			}
		}
		known[pid] = o
		return o
	}
	live := make(map[key]bool, len(rows))
	out := make([]Proc, 0, len(rows))
	for i := range rows {
		r := &rows[i]
		k := key{r.PID, r.Start}
		live[k] = true
		o := resolve(r.PID, 0)
		if o.agent != "" {
			t.sticky[k] = owner{agent: o.agent, via: ViaTree, mine: o.mine}
		}
		out = append(out, Proc{PID: r.PID, PPID: r.PPID, Agent: o.agent, Via: o.via, Mine: o.mine, Cmd: r.Cmd, exe: r.Exe, Hidden: hidden[r.PID], Job: jobs[r.PID], Asked: asked[r.PID],
			invoked: r.Invoked, Start: r.Start, RSS: r.RSS, At: now})
	}
	t.cpu(rows, out, live, now)
	for k := range t.owners {
		if !live[k] {
			delete(t.owners, k)
		}
	}
	for k := range t.sticky {
		if !live[k] {
			delete(t.sticky, k)
		}
	}
	for k := range t.simAsked {
		if !live[k] {
			delete(t.simAsked, k)
		}
	}
	return out
}

// cpu sets each process's CPU since its last reading from its own CPU time and its reaped children's: all of a process begun since, less
// the last reading of each process gone since from the reaped time of the live ancestor that reaped it, so a program that began and ended
// between two samples counts for whoever ran it. A child can be gone before its reaper's reading holds it (the table is read one process
// at a time): what the reaped time did not cover comes off at the next sample. The time between readings is the time each was taken, not
// the samples' own, which a slow ps puts apart. Readings of different moments can add up to more than the machine has, so the shares are
// scaled down to it. It keeps the readings of the processes in rows and forgets the rest.
func (t *Tracker) cpu(rows []Raw, out []Proc, live map[key]bool, now int64) {
	gone := t.goneUnder(rows, live)
	table := float64(now)
	if len(rows) > 0 && rows[0].Listed > 0 {
		table = rows[0].Listed
	}
	var total float64
	for i := range rows {
		r := &rows[i]
		k := key{r.PID, r.Start}
		at := r.At
		if at == 0 {
			at = float64(now)
		}
		prev, ok := t.marks[k]
		var own, reaped, since float64
		switch {
		case ok && prev.rusage == r.Rusage:
			own, reaped, since = r.CPUSecs-prev.own, r.Reaped-prev.reaped, at-prev.at
		case !ok && t.samples > 0 && r.Start >= t.at:
			own, reaped, since = r.CPUSecs, r.Reaped, at-t.read
		}
		left := max(reaped-prev.owed, 0)
		if since > 0 {
			if secs := own + max(left-gone[i], 0); secs > 0 {
				out[i].CPU = secs / since * 100
				total += out[i].CPU
			}
		}
		t.marks[k] = cpuMark{own: r.CPUSecs, reaped: r.Reaped, at: at, rusage: r.Rusage, ppid: r.PPID, owed: max(gone[i]-left, 0)}
	}
	t.read = table
	if limit := float64(100 * runtime.NumCPU()); total > limit {
		for i := range out {
			out[i].CPU *= limit / total
		}
	}
}

// goneUnder is, by row, the last readings of the processes gone since the last sample whose time that row's reaped time takes: the
// nearest live ancestor of each, which began before it. Their marks are forgotten.
func (t *Tracker) goneUnder(rows []Raw, live map[key]bool) []float64 {
	at := make(map[int]int, len(rows)) // pid -> its row
	for i := range rows {
		at[rows[i].PID] = i
	}
	gone := map[int]cpuMark{}
	began := map[int]int64{}
	for k, m := range t.marks {
		if !live[k] {
			gone[k.pid], began[k.pid] = m, k.start
			delete(t.marks, k)
		}
	}
	secs := make([]float64, len(rows))
	for pid, m := range gone {
		up := m.ppid
		for depth := 0; depth < 64; depth++ {
			if g, ok := gone[up]; ok && g.ppid != up {
				up = g.ppid // it ended too: its own reaper holds both
				continue
			}
			break
		}
		if i, ok := at[up]; ok && up > 1 && rows[i].Rusage && rows[i].Start <= began[pid] {
			secs[i] += m.own + m.reaped + m.owed // what it still owed is in its reaper's reading too
		}
	}
	return secs
}

// markOwn marks the processes no agent owns that are Handline's: the daemon, the parent of an agent's pane (the terminal server, which
// daemonizes away from the daemon; kept while it lives, so it stays Handline's with no pane open), a process of the app bundle, and what
// descends from any of them.
func (t *Tracker) markOwn(procs []Proc, panes map[string]int) {
	self := t.Self
	if self == 0 {
		self = os.Getpid()
	}
	byPID := make(map[int]int, len(procs))
	for i, p := range procs {
		byPID[p.PID] = i
	}
	app := t.App
	if app == "" {
		if !t.exeRead {
			t.exeApp, t.exeRead = appBundle(), true
		}
		app = t.exeApp
	}
	if i, ok := byPID[self]; app == "" && ok { // a daemon built outside the app, started by it
		if j, ok := byPID[procs[i].PPID]; ok {
			app = bundleOf(executableOrCommand(procs[j].exe, procs[j].Cmd))
		}
	}
	roots := map[int]bool{self: true}
	for _, pid := range panes {
		if i, ok := byPID[pid]; ok && procs[i].PPID > 1 {
			roots[procs[i].PPID] = true
		}
	}
	terms := map[key]bool{}
	for _, p := range procs {
		k := key{p.PID, p.Start}
		if roots[p.PID] || t.terms[k] {
			roots[p.PID] = true
			if p.PID != self {
				terms[k] = true
			}
		}
	}
	t.terms = terms
	own := map[int]bool{}
	var mine func(pid, depth int) bool
	mine = func(pid, depth int) bool {
		if o, ok := own[pid]; ok {
			return o
		}
		i, ok := byPID[pid]
		if !ok {
			return false
		}
		p := procs[i]
		o := roots[pid] || (app != "" && strings.HasPrefix(executableOrCommand(p.exe, p.Cmd), app+"/"))
		if !o && depth < 64 && p.PPID > 1 && p.PPID != pid {
			o = mine(p.PPID, depth+1)
		}
		own[pid] = o
		return o
	}
	for i := range procs {
		procs[i].Own = procs[i].Agent == "" && mine(procs[i].PID, 0)
	}
}

// AppBundle is the app bundle this executable is in, "" when it is in none.
func AppBundle() string { return appBundle() }

// appBundle is the outermost .app this executable is in, "" when it is in none.
func appBundle() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return bundleOf(exe)
}

// bundleOf is the outermost .app a path or command is in, "" for none.
func bundleOf(cmd string) string {
	if i := strings.Index(cmd, ".app/"); i >= 0 {
		return cmd[:i+len(".app")]
	}
	return ""
}

// rolled is what a sample leaves for the database: the minutes that ended, and the minute before which rows are deleted, 0 for none.
type rolled struct {
	minutes map[string]minuteAcc // by agent
	prune   int64
}

// roll adds a sample to its minute and gives what is to be written now that the next one began; t.mu is held.
func (t *Tracker) roll(now int64, by map[string]Use) rolled {
	minute := now - now%60
	out := rolled{minutes: map[string]minuteAcc{}}
	for agent, a := range t.acc {
		if a.minute != minute {
			out.minutes[agent] = *a
			delete(t.acc, agent)
		}
	}
	for agent, u := range by {
		a := t.acc[agent]
		if a == nil {
			a = &minuteAcc{minute: minute}
			t.acc[agent] = a
		}
		a.n++
		a.cpuSum += u.CPU
		a.rssSum += u.RSS
		a.cpuMax = max(a.cpuMax, u.CPU)
		a.rssMax = max(a.rssMax, u.RSS)
		a.procsMax = max(a.procsMax, u.Processes)
	}
	if now-t.lastPrun >= 3600 {
		t.lastPrun = now
		out.prune = now - int64(Retain/time.Second)
	}
	return out
}

// write puts r into the database in one transaction, so a database another writer holds is waited for once. It takes no lock of the
// Tracker's: a write transaction may be waiting for one.
func (t *Tracker) write(r rolled) {
	if t.DB == nil || len(r.minutes) == 0 && r.prune == 0 {
		return
	}
	if err := r.keep(t.DB); err != nil && t.Log != nil {
		t.Log("procload: " + err.Error())
	}
}

func (r rolled) keep(db *sql.DB) error {
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for agent, a := range r.minutes {
		if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO load_minutes(minute, agent, cpu_avg, cpu_max, rss_avg, rss_max, procs_max) VALUES (?,?,?,?,?,?,?)`,
			a.minute, agent, a.cpuSum/float64(a.n), a.cpuMax, a.rssSum/int64(a.n), a.rssMax, a.procsMax); err != nil {
			return err
		}
	}
	if r.prune != 0 {
		if _, err := tx.ExecContext(ctx, "DELETE FROM load_minutes WHERE minute < ?", r.prune); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// Run samples every Interval (Every unless set) until stop is closed.
func (t *Tracker) Run(stop <-chan struct{}) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	sysres.Loop(stop, cmp.Or(t.Interval, Every), func(now int64) {
		if err := t.sample(ctx, now); err != nil && ctx.Err() == nil && t.Log != nil {
			t.Log("procload: " + err.Error())
		}
	})
}

// Point is one minute of an agent.
type Point struct {
	Minute         int64
	CPUAvg, CPUMax float64
	RSSAvg, RSSMax int64
	ProcsMax       int
}

// Series is each agent's minutes since from (epoch seconds), oldest first; "" is the processes no agent owns.
func (t *Tracker) Series(from int64) (map[string][]Point, error) {
	out := map[string][]Point{}
	if t.DB == nil {
		return out, nil
	}
	rows, err := t.DB.Query(`SELECT minute, agent, cpu_avg, cpu_max, rss_avg, rss_max, procs_max FROM load_minutes WHERE minute >= ? ORDER BY minute`, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var agent string
		var p Point
		if err := rows.Scan(&p.Minute, &agent, &p.CPUAvg, &p.CPUMax, &p.RSSAvg, &p.RSSMax, &p.ProcsMax); err != nil {
			return nil, err
		}
		out[agent] = append(out[agent], p)
	}
	return out, rows.Err()
}

// AgentUse is one agent in a view.
type AgentUse struct {
	Agent string
	Use
	Env, Tree int // how many of its processes were found by each way
	Top       []Proc
}

// View is the latest sample as the read serves it.
type View struct {
	At        int64
	Machine   sysres.Machine
	Total     Use
	Agents    []AgentUse // the heaviest first
	Handline  AgentUse   // Handline's own processes no agent owns; the agents, Handline and Other add up to Total
	Other     AgentUse   // every other running process
	Processes []Proc     // every owned process, those that ended in the last Keep too, then the heaviest of Handline and of Other
	SampleMS  float64
	Samples   int
}

func heavier(a, b Proc) bool {
	if a.CPU != b.CPU {
		return a.CPU > b.CPU
	}
	if a.RSS != b.RSS {
		return a.RSS > b.RSS
	}
	return a.PID < b.PID
}

// View is the latest sample; ok false before the first.
func (t *Tracker) View() (View, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.samples == 0 {
		return View{}, false
	}
	v := View{At: t.at, Machine: t.machine, Samples: t.samples, SampleMS: float64(t.costSum) / float64(t.samples) / 1e6}
	all := append([]Proc(nil), t.cur...)
	for _, p := range t.ended {
		all = append(all, p)
	}
	sort.Slice(all, func(i, j int) bool { return heavier(all[i], all[j]) })
	group := map[string]*AgentUse{}
	var own, other []Proc
	for _, p := range all {
		if p.Agent == "" {
			if !p.Gone && p.Own {
				own = append(own, p)
			} else if !p.Gone {
				other = append(other, p)
			}
		} else {
			g := group[p.Agent]
			if g == nil {
				g = &AgentUse{Agent: p.Agent}
				group[p.Agent] = g
			}
			if !p.Gone {
				g.CPU, g.RSS, g.Processes = g.CPU+p.CPU, g.RSS+p.RSS, g.Processes+1
				if p.Via == ViaEnv {
					g.Env++
				} else {
					g.Tree++
				}
			}
			if len(g.Top) < topN {
				g.Top = append(g.Top, p)
			}
			v.Processes = append(v.Processes, p)
		}
		if !p.Gone {
			v.Total.CPU, v.Total.RSS, v.Total.Processes = v.Total.CPU+p.CPU, v.Total.RSS+p.RSS, v.Total.Processes+1
		}
	}
	v.Handline, v.Other = part(own), part(other)
	v.Processes = append(append(v.Processes, v.Handline.Top...), v.Other.Top...)
	for _, g := range group {
		v.Agents = append(v.Agents, *g)
	}
	sortAgents(v.Agents)
	return v, true
}

// part sums processes no agent owns, the heaviest first, and keeps the heaviest partMax of them.
func part(procs []Proc) AgentUse {
	var u AgentUse
	for _, p := range procs {
		u.CPU, u.RSS, u.Processes = u.CPU+p.CPU, u.RSS+p.RSS, u.Processes+1
	}
	u.Top = procs[:min(len(procs), partMax)]
	return u
}

// simulator is whether a command is the root of a booted simulator (its launchd_sim) or the Simulator app: what is under the first is
// its descendant.
func simulator(prog, cmd string) bool {
	if prog == "" {
		prog, _, _ = strings.Cut(cmd, " ")
	}
	return path.Base(prog) == "launchd_sim" || strings.Contains(prog, "/Simulator.app/")
}
