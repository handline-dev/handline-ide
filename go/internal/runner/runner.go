// Package runner is a daemon in runner mode (docs/several-machines.md): a joined machine's daemon, which keeps no board. It
// keeps one link open to the master, with its device token, and serves the calls the master drives it with over that link; its local
// socket forwards its agents' calls to the master, each proven the agent's by process descent from a session it opened.
package runner

import (
	"cmp"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/claudetrust"
	"github.com/handline/handline/go/internal/fileon"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/internal/sim"
	"github.com/handline/handline/go/internal/webtab"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/scheduler/procload"
	"maps"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"


	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/holepunch"
	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/jobadopt"
	"github.com/handline/handline/go/internal/loginpath"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/internal/termchan"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/internal/workhook"
	"github.com/handline/handline/go/kit/atomicfile"
	"github.com/handline/handline/go/kit/drops"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/authority"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

// Terminals is what the runner asks of its terminal host.
type Terminals interface {
	CreateTerminal(command, cwd, title, agent string) (handle, why string)
	CloseTerminal(handle string, tab bool) (bool, string)
	RespawnTerminal(handle string) (bool, string)
	ListTerminals() map[string]bool
	Send(handle, text string, enter bool) (bool, string)
	ReadScreen(handle string, limit int) *term.Screen
	PanePid(handle string) int
}

// Tokens is how the runner records and forgets an agent's session: the proof its local socket checks.
type Tokens interface {
	Record(agent string, pid int) bool
	Forget(agent string, pid int) bool
}

// Config is what a runner runs with. Term, Auth and Tokens default to the home's tmux, protected store and session tokens; Control,
// the control-mode client the bytes format streams from, to Term's (term.ControlSpawner).
type Config struct {
	Home, Socket, Sha string
	Master            joined.Master
	Term              Terminals
	Control           func() (termchan.Proc, error)
	// MacAsks follows the macOS permission windows its agents' programs raise (package macask) and tells the master each.
	MacAsks bool
	// Screens is this machine's agents' screen sources; nil is their browsers and devices under Home.
	Screens screenpipe.Opener
	Auth    authority.Authority
	Tokens  Tokens
	// Jobs records the jobs this machine's agents start detached (session.adopt), in Home's protected store; nil is Home's.
	Jobs *sessiontoken.Tokens
	HL   string // the hl its hooks call; paths.HlExe when empty
	Log  func(format string, args ...any)
	// AccountsHome is the home whose account folders hold this machine's Claude logins, "" for Home: a cluster engine on a Mac uses the
	// Mac's own, by path, so each stays logged in (a login is keyed by its folder's path).
	AccountsHome string
	// Accounts is this machine's Claude accounts, whose transcripts' calls the master counts (node.tokens); nil is AccountsHome's
	// account folders logged in to one (a runner keeps no accounts table).
	Accounts func() []string
	// Battery is whether the machine runs on its battery now, which each heartbeat says; nil reads the Mac's power source.
	Battery func() bool
	// Metered is the mark on the machine's network (OnMeteredLink), which each heartbeat says; nil reads the Mac's.
	Metered func() string
	// Meter reads this machine's accounts' usage, which each heartbeat carries; nil reads none.
	Meter Meter
	// DBFile is where this home's board goes when node.promote makes it the master; Door is where it would serve as master, which each
	// heartbeat says (nil: it has no network door, and is not made the master).
	DBFile string
	Door   func() *Door
	// Listen is the daemon's -listen: its port is where this Mac's apps reach the master over the relay (relaydoor.go).
	Listen string
	Waits  Waits
	// RelayProbe is what the relay shows of the shared devices, within the wait it is given; nil asks the relay itself.
	RelayProbe func(wait time.Duration) (hlclient.RelayView, error)
	// Punch is how the direct path to a master on another network is found (holepunch): the zero value a real machine's.
	Punch holepunch.Settings
}

// Waits are a runner's waits, each 0 for its own: how long a heartbeat waits for its answer before the link is ended (hlclient.Quick),
// how long after a direct link ended only the direct door is dialled (DirectFirst), how often a relayed runner asks the direct
// doors (AskDirectEvery), how often one with no place on the relay asks for it (AskPlaceEvery), and how long asking xcode-select or simctl
// what the machine has may take (ProbeWait). Forward is the deadline override for forwarding to older masters, and Sample how often its
// processes are read (procload.Every). MasterGone is how long the master goes unseen before this machine may take over (MasterGoneAfter).
type Waits struct{ Beat, DirectFirst, AskDirect, AskPlace, Probe, Forward, Sample, MasterGone time.Duration }

// Runner is one runner daemon.
type Runner struct {
	cfg    Config
	author accountsrv.AuthorWatch // the account's commit author, as the heartbeat tells it
	local  *rpc.Server
	meters meters // what this machine read of its accounts' usage
	ln     net.Listener
	// relayLn is the relay door; nil without one.
	relayLn net.Listener
	removed atomic.Bool // this runner's device was refused and has no replacement join
	// tabs is this machine's endpoint for the pages of its agents' web tabs; nil until the master gives one.
	tabs *webtab.RunnerDoor
	// turns watches the sessions here, from their hooks and processes, and tells the master each turn (node.turn); hooks records
	// each hook event: the tracker hears it, then the master, or the spool while the master is away.
	turns      *turns.Tracker
	recordIdle map[string]idleRecord // since a saved session's own record first said idle
	hooks      *hooks.Recorder
	// changed is the agents whose turn the master has not been sent since it changed; turnSent wakes the one loop that sends them.
	changed         map[string]bool
	turnSent        chan struct{}
	githubCheckWake chan struct{}
	beatNow         chan struct{} // the link came up: a heartbeat goes at once
	beatMu          sync.Mutex    // order login hooks and heartbeats on the wire
	recordMu        sync.Mutex    // serialize changes to the joined master record
	hasKept         hasKept
	bareMu          sync.Mutex
	bare            map[string]time.Time // when each session's pane was first seen with nothing running in it
	versions        cliupdate.Versions   // the version each CLI file printed, read once for each time it changed
	procs           *procload.Tracker    // every process here and whose it is, and its agents' servers: sampled every procload.Every
	// shown is the ports open in a web tab as the main computer last said, shownKnown that it did (under mu).
	shown         []int
	shownKnown    bool
	conversations map[string]conversationAge
	cleaner       *housekeeping.Orphans // of what agents left running; nil for a home that is not this user's own

	forwardCancel bool          // the link's master supports caller cancellation (under mu)
	linkedTo      joined.Master // the master the link was made to (under mu); cfg.Master may name a later one before the link ends
	linkReady     chan struct{} // closed when a new link is published (under mu)

	seenAt       time.Time // when the master last answered (under mu)
	takeoverSaid string    // why this machine last said it does not take over; only keepLinked's goroutine reads it

	mu          sync.Mutex
	openLocks   sync.Map        // one terminal open at a time per agent
	commitRead  uint64          // orders commit reads before they leave the session lock
	commitBeat  uint64          // advances when a commit is saved under mu
	beatKept    uint64          // latest commitBeat included in an answered heartbeat
	beatKeptCh  chan struct{}   // closed when beatKept advances, under mu
	workAgain   map[string]bool // agents whose work the last answered beat should retry
	removal     *doorRemoval    // the master refused this pairing with removal facts
	rescued     []rescuedWork   // rescues not yet copied to the main computer (rescued.go); read from the file on first use
	rescuedRead sync.Once
	link        *rpc.Link                             // nil while the master is not reached
	relayed     bool                                  // link is over the relay
	lastRelayed bool                                  // the page door may await the outcome of a relay reconnect
	directUntil time.Time                             // no relay is dialled before then: a direct link just ended
	path        *holepunch.Path                       // the direct path found through the relay, nil while there is none (directpath.go)
	onPath      *holepunch.Path                       // the path link is on, nil while it is on none
	pathFailed  time.Time                             // when the last try at a path failed
	pathSaid    string                                // why it failed, as last logged
	opening     sync.Mutex                            // held while a path is looked for (openPath)
	sent        map[string]map[string]homefiles.Stamp // by agent: its files as last sent up
	sendMu      sync.Mutex                            // one send up at a time, so two never cross
	stopped     bool                                  // Close ran: no link is kept from here
	sessions    map[string]session
	ended       map[string]session                             // by agent: the stopped session whose folder is kept (stopped.go)
	ghLogins    *ghlogin.Manager                               // the GitHub logins the master started here, made at the first (githubLogins)
	loginMgr    *weblogin.Manager                              // the logins the master started here, made at the first (logins)
	runLogout   func(argv []string, env map[string]string) int // a test's stand-in for the vendor's logout (team.RunLogout)
	sessionless map[string]time.Time                           // by agent with a device booted here, when a sweep first saw it with no session here
	folders     []string                                       // the folders of the workspaces on this machine, as the master's last heartbeat answer listed them
	originsRead struct {                                       // origins of folders as last read (originsNow): the list read, what it said, when
		of  []string
		got map[string]string
		at  time.Time
		// unpushed is how many branches of each of those folders are only here, read with them.
		unpushed map[string]int
	}
	streams *termchan.Streams   // the master's bytes attaches, ended with the link they go up
	drops   *drops.Store        // the files the owner dropped on windows here (runner.drop)
	chat    chats               // the master's reads of the Chat holders here, ended with the link they go up
	screens *screenpipe.Streams // the master's watches of its agents' screens, ended the same way
	// rescuing is the agents whose session's rescue runs now; rescueFails how many times each one's push failed.
	rescuing         map[string]bool
	rescueFails      map[string]int
	stop             chan struct{}
	once             sync.Once
	pulling          sync.Mutex                   // held by Pull
	workPulling      sync.Mutex                   // held by PullWork
	workFetching     sync.Mutex                   // held by workFetch
	workFetchVersion uint64                       // completed handoff brings, under workFetching
	handoffWake      chan struct{}                // a new link asks for closed handoff refs
	storeCopies      map[string]*boardcopy.Mirror // this machine's copy of each person's store, by person (under pulling)
	copy             boardcopy.Mirror             // this machine's copy of the board as Pull keeps it (under pulling)
	unshared         atomic.Bool                  // the last heartbeat answer says this machine keeps none of the team's data
	leading          bool                         // node.promote makes this machine the master: no pull writes into the copy (under pulling)
	promoting        atomic.Bool
	metered          atomic.Bool // the network was marked (Beat.Metered) at the last heartbeat: held
	unlimited        atomic.Bool // the main computer last answered that the limit on cellular data is off here
	promoted         chan struct{}
	promoteOnce      sync.Once
	// fetching is set while the master's build is fetched (takeBuild); refusedBuild is why each version's build was refused (under
	// mu); again is closed once one was taken, againExe its handlined (under mu).
	fetching     atomic.Bool
	refusedBuild map[string]string
	// keptWrong is the version whose kept part last did not check (under mu): a second time, it is the build that is wrong.
	keptWrong string
	again     chan struct{}
	againOnce sync.Once
	againExe  string
	app       appAsk // the master's latest app_update, for the shell
	// left is closed once the master removed this machine and its home goes back to a board of its own (Left).
	left     chan struct{}
	leftOnce sync.Once
	wg       sync.WaitGroup
}

// session is an agent's terminal the runner opened, kept in runner.json. Agent is the agent's folder under the home once a launch there
// named it: its memory and handoff note go up to the master as they change.
type session struct {
	Handle  string `json:"handle"`
	Session string `json:"session,omitempty"`
	Pid     int    `json:"pid"`
	Agent   string `json:"agent,omitempty"`
	// Memory is the memory folder under the home its launch named: the agent's own, or a temp's agent's; "" for Agent's own.
	Memory        string `json:"memory,omitempty"`
	MemoryUnknown bool   `json:"memory_unknown,omitempty"`
	Folder        string `json:"folder,omitempty"` // the folder it was opened in: the agent's worktree, whose commits the main computer copies
	Launch        string `json:"launch,omitempty"` // identity of the launch prepared for this session
	// Rescued is that what its worktree held was put on a rescue branch: the master no longer places it here.
	Rescued bool `json:"rescued,omitempty"`
	// Committed is the commit its worktree's HEAD last stood at when the post-commit hook ran, and Repo the repository folder the
	// worktree belongs to: what the heartbeat tells the main computer, which copies the commits (workcopy).
	Committed  string `json:"committed,omitempty"`
	Repo       string `json:"repo,omitempty"`
	commitRead uint64 // the last commit read written for this session
	// Stopped marks a session that ended, of which only Folder is kept (stopped.go).
	Stopped bool `json:"stopped,omitempty"`
}

func (s session) same(other session) bool {
	return s.Handle == other.Handle && s.Session == other.Session && s.Pid == other.Pid
}

// Client is the client a runner's hello names on its link: the master takes only that connection for the runner's link.
const Client = "handlined-runner"

// StateFile is where a runner keeps the sessions it opened, so a restart still knows them.
func StateFile(home string) string { return filepath.Join(home, "runner.json") }

// Start starts the runner: its local socket, and the link to the master, redialled until Close.
func Start(cfg Config) (*Runner, error) {
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}
	if cfg.Auth == nil {
		cfg.Auth = authority.New(cfg.Home)
	}
	if cfg.Tokens == nil {
		cfg.Tokens = sessiontoken.New(cfg.Home)
	}
	if cfg.Jobs == nil {
		cfg.Jobs = sessiontoken.New(cfg.Home)
	}
	if cfg.Control == nil {
		if s, ok := cfg.Term.(term.ControlSpawner); ok {
			cfg.Control = termchan.SpawnCommand(s.ControlCommand())
		} else {
			cfg.Control = func() (termchan.Proc, error) { return nil, errors.New("the terminal host streams no bytes") }
		}
	}
	if cfg.HL == "" {
		cfg.HL = cmp.Or(paths.HlExe(), "hl")
	}
	if cfg.AccountsHome == "" {
		cfg.AccountsHome = cfg.Home
	}
	if cfg.Accounts == nil {
		cfg.Accounts = func() []string { return loggedIn(cfg.AccountsHome) }
	}
	defaultBattery, defaultMetered := defaultProbes(&cfg)
	cfg.Waits.Beat = cmp.Or(cfg.Waits.Beat, hlclient.Quick)
	cfg.Waits.DirectFirst = cmp.Or(cfg.Waits.DirectFirst, DirectFirst)
	cfg.Waits.AskDirect = cmp.Or(cfg.Waits.AskDirect, AskDirectEvery)
	cfg.Waits.AskPlace = cmp.Or(cfg.Waits.AskPlace, AskPlaceEvery)
	cfg.Waits.Probe = cmp.Or(cfg.Waits.Probe, ProbeWait)
	if err := workhook.WriteHooks(cfg.Home, cfg.HL); err != nil {
		return nil, fmt.Errorf("hooks: %w", err)
	}
	if err := installAgentHooks(cfg); err != nil {
		return nil, fmt.Errorf("agent hooks: %w", err)
	}
	r := &Runner{cfg: cfg, author: accountsrv.AuthorWatch{Home: cfg.Home}, sessions: map[string]session{}, ended: map[string]session{}, sent: map[string]map[string]homefiles.Stamp{},
		sessionless: map[string]time.Time{}, rescuing: map[string]bool{}, rescueFails: map[string]int{}, stop: make(chan struct{}), changed: map[string]bool{}, turnSent: make(chan struct{}, 1),
		beatNow: make(chan struct{}, 1), githubCheckWake: make(chan struct{}, 1), handoffWake: make(chan struct{}, 1), promoted: make(chan struct{}), seenAt: time.Now(),
		refusedBuild: map[string]string{}, again: make(chan struct{}), left: make(chan struct{}), meters: meters{home: cfg.AccountsHome, meter: cfg.Meter}}
	r.configureProbes(defaultBattery, defaultMetered)
	r.metered.Store(r.cfg.Metered() != "") // before the first pull, which may run ahead of the first heartbeat
	r.drops = drops.New(protected.RootFor(cfg.Home))
	r.sweepDrops() // the windows of what is left from before this start are gone or ended
	r.procs = &procload.Tracker{Home: cfg.Home, Interval: cfg.Waits.Sample, Panes: r.panes, SimulatorOf: r.simulatorOf,
		Log: func(s string) { cfg.Log("runner: %s", s) }}
	control := termchan.NewControlLink(cfg.Control, true)
	r.streams = termchan.NewStreams(func() *termchan.ControlLink { return control })
	screens := cfg.Screens
	if screens == nil {
		screens = screenpipe.ByKind(map[string]screenpipe.Opener{"browser": browser.Opener(cfg.Home), sim.Source: sim.Opener(cfg.Home)})
	}
	r.screens = &screenpipe.Streams{Open: screens, Shut: screenpipe.ShutByKind(map[string]screenpipe.Shutter{"browser": browser.Shutter(cfg.Home), sim.Source: sim.Shutter(cfg.Home)})}
	if b, err := os.ReadFile(StateFile(cfg.Home)); err == nil {
		if err := json.Unmarshal(b, &r.sessions); err != nil {
			return nil, fmt.Errorf("%s: %w", StateFile(cfg.Home), err)
		}
		r.splitStopped()
	}
	savedSessions := maps.Clone(r.sessions)
	r.local = rpc.NewServer(cfg.Auth, cfg.Sha, 0, "local", cfg.Log)
	r.local.Register("work.committed", rpc.Method{Role: "agent", Handler: r.committed})
	r.local.Register("node.promote", rpc.Method{Waits: true, Handler: r.promote})
	r.local.Register("daemon.login_path", rpc.Method{Handler: loginpath.Handler(r.refreshCLIs)})
	r.local.Register("session.adopt", rpc.Method{Handler: jobadopt.Handler(cfg.Jobs)}) // the job's processes are this machine's
	if testAccountFault != nil {
		testAccountFault(r.local, cfg.AccountsHome)
	}
	r.local.Fallback = r.forward
	r.prepareTurns(savedSessions)
	if cfg.AccountsHome != cfg.Home {
		lendLogins(cfg.AccountsHome)
	}
	if cfg.Socket != "" {
		os.Remove(cfg.Socket)
		ln, err := peer.ListenPrivate(cfg.Socket)
		if err != nil {
			return nil, err
		}
		r.ln = ln
		r.wg.Add(1)
		go r.accept()
	}
	r.openRelayDoor()
	r.noteSavedCommits(savedSessions)
	r.cleaner = r.orphans()
	r.wg.Add(13)
	go func() { defer r.wg.Done(); r.procs.Run(r.stop) }()
	go r.devicesLoop()
	go r.heartbeats()
	go r.watchApp()
	durableLogins := r.logins()
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		durableLogins.RetireLoop(r.stop, func() []string { return AccountFolders(cfg.AccountsHome) }, procload.ConfigInUse)
	}()
	go r.meter()
	go r.keepLinked()
	go r.mirror()
	go r.sweepHandoffs()
	go r.sendUp()
	go r.drainSpool()
	go r.sendTokens()
	go r.sendTurns()
	if len(savedSessions) != 0 {
		r.wg.Add(1)
		go r.watchSavedTurns(savedSessions)
	}
	go r.githubChecks()
	if cfg.MacAsks && runtime.GOOS == "darwin" {
		r.wg.Add(1)
		go r.macAsks()
	}
	return r, nil
}

// Close stops the runner; the sessions it opened keep running.
func (r *Runner) Close() {
	r.once.Do(func() {
		close(r.stop)
		if r.ln != nil {
			r.ln.Close()
		}
		if r.relayLn != nil {
			r.relayLn.Close()
		}
		r.mu.Lock()
		r.stopped = true
		if r.link != nil {
			r.link.Close()
		}
		path := r.path
		r.path = nil
		tabs, logins, ghLogins := r.tabs, r.loginMgr, r.ghLogins
		r.mu.Unlock()
		if path != nil {
			path.Close()
		}
		if tabs != nil {
			tabs.Close()
		}
		if logins != nil {
			logins.Close()
		}
		if ghLogins != nil {
			ghLogins.Close()
		}
	})
	r.wg.Wait()
}

func (r *Runner) accept() {
	defer r.wg.Done()
	for {
		c, err := r.ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer c.Close()
			r.local.Serve(rpc.NewLineTransport(c), peer.PID(c))
		}()
	}
}

// forward is every local call but hello: an agent's call goes to the master as that agent; anyone else is refused.
func (r *Runner) forward(c *rpc.Conn, name string, params map[string]any) (any, error) {
	if err := r.cfg.Auth.SessionsReadable(); err != nil {
		return nil, rpc.Refused("this runner cannot read its agents' sessions, so it forwards nothing", "agent", "")
	}
	if c.Caller.Kind != "agent" {
		return nil, rpc.Refused("this daemon is a runner: it forwards only the calls of the agents it runs", "agent", "")
	}
	if strings.HasPrefix(name, "runner.") {
		return nil, rpc.Refused(name+" is the main computer's call, on the runner's link", "link", "")
	}
	if name == "hook.record" {
		return r.hooks.Record(c, params)
	}
	if name == "task.done" || name == "task.handoff" {
		if params == nil {
			params = make(map[string]any)
		}
		delete(params, "work")
		r.mu.Lock()
		session := r.sessions[c.Caller.Key]
		r.mu.Unlock()
		if session.Folder != "" {
			r.noteCommit(c.Caller.Key, session)
			branch, _ := params["branch"].(string)
			if work := finishWork(session.Folder, branch, r.gitOut); work != nil {
				params["work"] = work
			}
		}
	}
	r.mu.Lock()
	l := r.link
	cancelable := r.forwardCancel
	r.mu.Unlock()
	if l == nil {
		return nil, rpc.Refused("the main computer cannot be reached now", "master", "")
	}
	switch name {
	case "session.launch_prepare":
		return r.launch(l, c.Caller.Key, params)
	case "lease.take":
		return r.takeLease(l, cancelable, c, params)
	}
	params, err := r.uploadNamed(l, c.Caller.Key, name, params)
	if err != nil {
		return nil, err
	}
	res, err := r.forwardOn(l, cancelable, c, name, params, 0)
	if err != nil {
		return res, err
	}
	return r.swapEndpoint(c.Caller.Key, name, res)
}

// keepLinked keeps the link to the master open, dialling again after a wait that grows to a minute while it cannot, until the master
// refuses the device token.
func (r *Runner) keepLinked() {
	defer r.wg.Done()
	wait := time.Second
	for {
		master := r.master()
		up, err := r.linkOnce(master)
		select {
		case <-r.stop:
			return
		default:
		}
		if up {
			wait = time.Second
		} else if rpc.IsUnpaired(err) && !r.rejoined() {
			r.mu.Lock()
			r.removal = removalForDoor(master.Token, err)
			r.removed.Store(true)
			r.wakeForwarders()
			r.mu.Unlock()
			hlclient.LetRelayGo(r.cfg.Home)
			r.retire(r.master().First(), err)
			return
		} else {
			if rpc.IsUnpaired(err) {
				hlclient.LetRelayGo(r.cfg.Home) // dial the replacement pairing with its own grant
			}
			if !r.lookForMaster() { // it may have moved
				r.takeOverUnseen()
			}
		}
		r.cfg.Log("runner: the link to the main computer at %s ended: %v; again in %s", r.master().First(), err, wait)
		select {
		case <-r.stop:
			return
		case <-time.After(wait):
		}
		wait = min(2*wait, time.Minute)
	}
}

// rejoined is whether the home keeps another credential than the one the master refused (the machine joined again in place): the
// runner dials with that one.
func (r *Runner) rejoined() bool {
	r.recordMu.Lock()
	defer r.recordMu.Unlock()
	kept, ok := joined.Of(r.cfg.Home)
	r.mu.Lock()
	defer r.mu.Unlock()
	if !ok || kept.Token == r.cfg.Master.Token {
		return false
	}
	r.cfg.Master = kept
	return true
}

// retire ends this runner's part in the cluster once its master no longer knows its device: it dials no more, each session's work goes
// to a rescue branch and the session stops, as the master took its tasks back, and the home is marked removed for the app that keeps it.
func (r *Runner) retire(addr string, refusal error) {
	r.cfg.Log("runner: the main computer at %s no longer knows this machine's device (removed, or joined again): this runner stops dialling it", addr)
	r.mu.Lock()
	agents := make([]string, 0, len(r.sessions))
	for a := range r.sessions {
		agents = append(agents, a)
	}
	r.mu.Unlock()
	var kept []string
	for _, a := range agents {
		if folder := r.rescueNow(a); folder != "" {
			kept = append(kept, folder)
		}
	}
	select {
	case <-r.stop: // stopped before every session was rescued: the next start retires again
		return
	default:
	}
	mark := joined.Removed{At: time.Now().Unix(), Master: addr, Cluster: r.master().Cluster, Kept: kept}
	if was, ok := joined.RemovedOf(r.cfg.Home); ok { // marked at an earlier start, whose sessions are gone now
		mark.At, mark.By = was.At, was.By
		mark.Cluster = cmp.Or(mark.Cluster, was.Cluster)
		for _, f := range was.Kept {
			if !slices.Contains(mark.Kept, f) {
				mark.Kept = append(mark.Kept, f)
			}
		}
	}
	if by, at := removalFacts(refusal); at > 0 {
		mark.At, mark.By = at, by
	}
	if err := joined.MarkRemoved(r.cfg.Home, mark); err != nil {
		r.cfg.Log("runner: the home is not marked removed: %v", err)
		return
	}
	r.mu.Lock()
	open := len(r.sessions)
	r.mu.Unlock()
	if open > 0 {
		r.cfg.Log("runner: %d session(s) here did not stop: this home stays in the team until they do", open)
	} else if r.ownBoardAside() {
		r.cfg.Log("runner: this home set its own board aside to join: it leaves the team and starts again on that board")
		r.leftOnce.Do(func() { close(r.left) })
	}
}

// ownBoardAside is whether this home's join set a board of its own aside (joined.BoardOf names it, and it is there), which it starts
// again on once it leaves. A home the app made for a cluster beside the Mac's own never had a board, so it has none to go back to.
func (r *Runner) ownBoardAside() bool {
	v, ok := joined.BoardOf(r.cfg.Home)
	if !ok || !joined.AsideName(v) || r.cfg.DBFile == "" {
		return false
	}
	_, err := os.Stat(filepath.Join(filepath.Dir(r.cfg.DBFile), v))
	return err == nil
}

// runsFrom is whether exe, or this process's executable when exe is "", is in dir.
func runsFrom(dir, exe string) bool {
	if exe == "" {
		var err error
		if exe, err = os.Executable(); err != nil {
			return true
		}
	}
	a, errA := filepath.EvalSymlinks(filepath.Dir(exe))
	b, errB := filepath.EvalSymlinks(dir)
	return errA == nil && errB == nil && a == b
}

// Left is closed once the master removed this machine and the home has a board of its own to go back to: main stops the runner, calls
// Leave and starts again as the master of that board.
func (r *Runner) Left() <-chan struct{} { return r.left }

// Leave drops what home kept for the cluster that removed it: the master's credential (last, so a start cut off before it retires and
// leaves again), its place on the relay unless it is the home's own sign-in, the copy of the cluster's board, the master's build unless
// next, the handlined it starts again on ("" for this one), is in it, and the runner's own files. The removed mark, the record of the
// board set aside and the worktrees it names stay. Call it with the runner stopped.
func Leave(home, next string) error {
	var errs []error
	drop := []string{boardcopy.Dir(home), RescuedFile(home), DoorsFile(home), StateFile(home), TokensFile(home), AppUpdateFile(home)}
	if !runsFrom(BuildDir(home), next) {
		drop = append(drop, BuildDir(home), BuildDir(home)+".part")
	}
	if people, err := os.ReadDir(paths.PeopleDir(home)); err == nil {
		for _, e := range people { // the copies of the people's stores
			drop = append(drop, boardcopy.StoreDir(home, e.Name()))
		}
	}
	for _, p := range drop {
		if err := os.RemoveAll(p); err != nil {
			errs = append(errs, err)
		}
	}
	if err := accountsrv.Leave(home); err != nil {
		errs = append(errs, err)
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return joined.Forget(home)
}

// sameNetworkOnly is what a runner linked over the relay refuses its master: a live screen.
var sameNetworkOnly = map[string]bool{"runner.screen.attach": true, "runner.screen.input": true}

// AskPlaceEvery is how often a runner with no place on the relay asks its master for one.
const AskPlaceEvery = time.Minute

// placeOnRelay asks the master for this machine's place on the relay once the link is up, and again until it has one or over closes: a
// machine joined before its master signed in is registered once it has, and every machine keeps the owner machines' keys as they are
// now, so it reaches a master that moved.
func (r *Runner) placeOnRelay(l *rpc.Link, over <-chan struct{}) {
	pub, err := hlclient.EncPub(r.cfg.Home)
	if err != nil {
		r.cfg.Log("runner: no key for the relay: %v", err)
		return
	}
	said := ""
	for {
		place, err := r.askPlace(l, pub)
		if e := (*rpc.Error)(nil); errors.As(err, &e) && e.RPCCode == rpc.NoSuchMethod { // a master from before the relay
			return
		}
		if place != nil && err == nil {
			r.keepPlace(place)
			return
		}
		why := ""
		if err != nil && !errors.Is(err, rpc.ErrHungUp) {
			why = err.Error()
		}
		if why != "" && why != said {
			r.cfg.Log("runner: the main computer gave no place on the relay: %s", why)
		}
		said = why
		select {
		case <-over:
			return
		case <-time.After(r.cfg.Waits.AskPlace):
		}
	}
}

// askPlace is this machine's place on the relay as the master answers it; nil when the master is not signed in.
func (r *Runner) askPlace(l *rpc.Link, pub string) (map[string]any, error) {
	ask := func(renew bool) (map[string]any, error) {
		got, err := l.Call("device.relay", map[string]any{"enc_pub": pub, "renew": renew,
			"request_id": "relay-" + strconv.FormatInt(time.Now().UnixNano(), 10)}, hlclient.Quick)
		place, _ := got["relay"].(map[string]any)
		return place, err
	}
	// A sign-out still owed keeps the record a new place would go in, and no removals loop runs on a runner: it is finished here
	// first, and until it is nothing is asked, since the master would register this machine again each time.
	_, err := accountsrv.SettleSignOut(r.cfg.Home)
	if accountsrv.GrantStanding(r.cfg.Home).State == accountsrv.StateSigningOut {
		return nil, errors.Join(accountsrv.ErrSigningOut, err)
	}
	kept, has := accountsrv.Load(r.cfg.Home)
	place, err := ask(!has)
	if device, _ := place["device"].(string); err == nil && has && device != "" && device != kept.Device {
		if key, _ := place["key"].(string); key == "" { // the key this home keeps is another master's
			return ask(true)
		}
	}
	return place, err
}

func (r *Runner) keepPlace(place map[string]any) {
	r.recordMu.Lock()
	defer r.recordMu.Unlock()
	r.keepPlaceLocked(place)
}

func (r *Runner) keepPlaceLocked(place map[string]any) {
	r.mu.Lock()
	token := r.cfg.Master.Token
	r.mu.Unlock()
	if kept, ok := joined.Of(r.cfg.Home); (ok && kept.Token != token) || (!ok && token != "") {
		if keys := relayKeysOf(place["keys"]); len(keys) > 0 {
			r.mu.Lock()
			r.cfg.Master.Keys = keys
			r.mu.Unlock()
		}
		return
	}
	if err := hlclient.KeepRelay(r.cfg.Home, token, place); err != nil {
		r.cfg.Log("runner: its place on the relay was not kept: %v", err)
		return
	}
	if keys := relayKeysOf(place["keys"]); len(keys) > 0 {
		r.mu.Lock()
		r.cfg.Master.Keys = keys
		r.mu.Unlock()
	}
}

func relayKeysOf(raw any) []string {
	values, _ := raw.([]any)
	keys := make([]string, 0, len(values))
	for _, value := range values {
		if key, ok := value.(string); ok {
			if _, err := relay.DecodePeerKey(key); err == nil {
				keys = append(keys, key)
			}
		}
	}
	return keys
}

func (r *Runner) keepRelayKeys(raw any) {
	keys := relayKeysOf(raw)
	if len(keys) == 0 {
		return
	}
	r.recordMu.Lock()
	defer r.recordMu.Unlock()
	r.mu.Lock()
	same := slices.Equal(r.cfg.Master.Keys, keys)
	r.mu.Unlock()
	if !same {
		r.keepPlaceLocked(map[string]any{"keys": raw})
	}
}

// linkIdle is how long the link waits for the master's next call before it dials again; the master drops an idle one after an hour.
const linkIdle = rpc.IdleTimeout + time.Minute

// linkOnce dials the master, says hello with the device token and serves the master's calls until the link ends; up is whether hello
// was answered.
func (r *Runner) linkOnce(m joined.Master) (up bool, err error) {
	ws, found, err := hlclient.DialMasterFound(m.Addrs, m.Fingerprint, m.Signer)
	if found != "" {
		r.keepFoundDoor(found)
		m.Addrs = append(slices.Clone(m.Addrs), found) // what hello keeps (obey) is this list
	}
	relayed := false
	var onPath *holepunch.Path
	if err == nil {
		hlclient.LetRelayGo(r.cfg.Home)
		r.dropPath(nil)
	} else if r.directFirst() {
		return false, err
	} else if pws, p := r.dialOnPath(m.Token); p != nil {
		ws, onPath = pws, p
		hlclient.LetRelayGo(r.cfg.Home)
	} else {
		rws, rerr := hlclient.DialRelayDoor(r.cfg.Home, "/rpc", nil)
		if rerr != nil {
			if !errors.Is(rerr, hlclient.ErrNoRelay) {
				if !rpc.IsUnpaired(rerr) {
					hlclient.LetRelayGo(r.cfg.Home) // the next dial makes a fresh session
				}
				err = fmt.Errorf("%w; over the relay: %w", err, rerr)
			} else if len(m.Addrs) > 0 {
				err = hlclient.NotReachableOn(err)
			}
			return false, err
		}
		ws, relayed = rws, true
	}
	var l *rpc.Link
	l = rpc.NewLink(rpc.NewWSTransport(ws), func(method string, p map[string]any) (any, error) {
		r.mu.Lock() // Close waits for the calls under way, so none writes in the home after it
		if r.stopped {
			r.mu.Unlock()
			return nil, rpc.Refused("the runner is stopping", "state", "")
		}
		r.wg.Add(1)
		r.mu.Unlock()
		defer r.wg.Done()
		if relayed && sameNetworkOnly[method] {
			return nil, rpc.Refused(rpc.SameNetworkOnly, "relay", "")
		}
		switch method { // a stream's notices go up this link, and end with it
		case "runner.terminal.open":
			return r.openOnLink(l, p)
		case "runner.attach":
			return r.attach(p, l.Notify)
		case "runner.chat.read":
			return r.chatRead(p, l.Notify)
		case "runner.port.open", "runner.running.open":
			return r.openPortOnLink(method, p, onPath, relayed)
		}
		if method == "runner.screen.attach" {
			id, _ := p["stream"].(string)
			agent, _ := p["agent"].(string)
			source, _ := p["source"].(string)
			return r.screens.Attach(id, agent, source, l.Notify)
		}
		return r.serve(method, p)
	})
	ended := make(chan error, 1)
	go func() { ended <- l.Run(linkIdle) }()
	got, err := l.Call("hello", map[string]any{"client": Client, "protocol": rpc.Protocol, "token": m.Token}, hlclient.Quick)
	if err == nil {
		m, err = r.heard(m, hlclient.MasterIn(got))
	}
	if err != nil {
		l.Close()
		<-ended
		return false, fmt.Errorf("hello: %w", err)
	}
	r.obey(m)
	r.mu.Lock()
	if r.stopped { // Close ran while this dialled: it saw no link to close
		r.mu.Unlock()
		l.Close()
		<-ended
		return true, errors.New("the runner is stopping")
	}
	r.link, r.relayed, r.lastRelayed, r.onPath = l, relayed, relayed, onPath
	r.conversations = nil
	r.wakeHandoffCleanup()
	r.linkedTo = m
	r.seenAt = time.Now() // it answered the hello
	r.forwardCancel, _ = got[ForwardCancelCapability].(bool)
	r.wakeForwarders()
	agents := make([]string, 0, len(r.sessions))
	for a := range r.sessions {
		agents = append(agents, a)
	}
	r.mu.Unlock()
	if relayed {
		r.cfg.Log("runner: linked to the main computer over the relay")
	} else if onPath != nil {
		r.cfg.Log("runner: linked to the main computer on a direct path")
	} else {
		r.cfg.Log("runner: linked to the main computer at %s", ws.RemoteAddr())
	}
	over := make(chan struct{})
	go r.placeOnRelay(l, over)
	if relayed {
		go r.leaveRelay(l, over)
	}
	if err := joined.ClearRemoved(r.cfg.Home); err != nil {
		r.cfg.Log("runner: %v", err)
	}
	r.beatSoon()
	for _, a := range agents { // what changed while the link was down
		r.tellTurn(a)
	}
	err = <-ended
	close(over)
	r.mu.Lock()
	r.link, r.relayed, r.onPath = nil, false, nil
	r.forwardCancel = false
	if !relayed {
		r.directUntil = time.Now().Add(r.cfg.Waits.DirectFirst)
	}
	r.mu.Unlock()
	r.streams.DetachAll()
	r.chatDetachAll()
	r.screens.DetachAll()
	return true, err
}

func (r *Runner) openOnLink(link *rpc.Link, p map[string]any) (any, error) {
	agent, _ := p["agent"].(string)
	command, _ := p["command"].(string)
	session, _ := p["session"].(string)
	folder, _ := p["folder"].(string)
	args, _ := launchArguments(command)
	return r.open(link, agent, session, folder, r.localLaunch(agent, args, command))
}

// serve is a call the master sends on the link.
func (r *Runner) serve(method string, p map[string]any) (any, error) {
	str := func(k string) string { s, _ := p[k].(string); return s }
	switch method {
	case "runner.keys", "runner.screen", "runner.input":
		if r.chatHeadless(str("handle")) {
			return nil, rpc.Refused(str("handle")+" runs in Chat mode: no key or screen read reaches it", "headless", "")
		}
	}
	if windowCalls[method] {
		return r.windows(method, p)
	}
	if loginCalls[method] {
		return r.login(method, p)
	}
	if githubCalls[method] {
		return r.github(method, p)
	}
	switch method {
	case "runner.terminal.open":
		agent, command := str("agent"), str("command")
		args, _ := launchArguments(command)
		return r.open(nil, agent, str("session"), str("folder"), r.localLaunch(agent, args, command))
	case "runner.keys":
		enter, _ := p["enter"].(bool)
		paste, _ := p["paste"].(bool)
		handle, keys := str("handle"), str("keys")
		var ok bool
		var why string
		if paste {
			ok, why = term.Paste(r.cfg.Term, handle, keys)
		} else {
			ok, why = r.cfg.Term.Send(handle, r.localLaunchKeys(handle, keys), enter)
		}
		if !ok {
			return nil, rpc.Refused("could not type into "+str("handle")+": "+why, "terminal", "")
		}
		return map[string]any{"accepted": true}, nil
	case "runner.running.stop":
		return r.stopRunning(p)
	case "runner.server.stop":
		port, ok := rpc.AsInt(p["port"])
		if !ok || port < 1 || port > 65535 {
			return nil, rpc.BadRequestError("port is a number from 1 to 65535", "port", rpc.InvalidParams)
		}
		n, err := r.procs.StopServer(str("agent"), int(port), 3*time.Second)
		if errors.Is(err, procload.ErrNoServer) {
			return nil, rpc.NotFoundError(fmt.Sprintf("%s lists no server on port %d here", str("agent"), port))
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"stopped": n}, nil
	case "runner.screen":
		rows := 50
		if n, ok := rpc.AsInt(p["rows"]); ok && n > 0 {
			rows = int(n)
		}
		if styled, _ := p["styled"].(bool); styled {
			sr, ok := r.cfg.Term.(term.StyledReader)
			var got []string
			if ok {
				got = sr.ReadScreenANSI(str("handle"), rows)
			}
			if got == nil {
				return nil, rpc.NotFoundError("no styled screen for " + str("handle"))
			}
			return map[string]any{"rows": got}, nil
		}
		s := r.cfg.Term.ReadScreen(str("handle"), rows)
		if s == nil {
			return nil, rpc.NotFoundError("no screen for " + str("handle"))
		}
		return map[string]any{"rows": append([]string{}, s.Tail...)}, nil
	case "runner.input":
		data, err := base64.StdEncoding.DecodeString(str("data"))
		if err != nil || len(data) == 0 {
			return nil, rpc.BadRequestError("data is base64", "data", rpc.InvalidParams)
		}
		bs, ok := r.cfg.Term.(term.BytesSender)
		if !ok {
			return nil, rpc.Refused("this runner's terminal host cannot send raw bytes", "unsupported", "")
		}
		if ok, why := bs.SendBytes(str("handle"), data); !ok {
			return nil, rpc.Refused("could not type into "+str("handle")+": "+why, "terminal", "")
		}
		return map[string]any{"accepted": true}, nil
	case "runner.size", "runner.resize":
		sz, ok := r.cfg.Term.(term.Sizer)
		if !ok {
			return nil, rpc.Refused("this runner's terminal host has no size", "unsupported", "")
		}
		if method == "runner.size" {
			cols, rows, ok := sz.Size(str("handle"))
			if !ok {
				return nil, rpc.NotFoundError("no size for " + str("handle"))
			}
			return map[string]any{"cols": cols, "rows": rows}, nil
		}
		cols, ok1 := rpc.AsInt(p["cols"])
		rows, ok2 := rpc.AsInt(p["rows"])
		if !ok1 || !ok2 {
			return nil, rpc.BadRequestError("cols and rows are integers", "cols", rpc.InvalidParams)
		}
		if ok, why := sz.Resize(str("handle"), int(cols), int(rows)); !ok {
			return nil, rpc.Refused("could not resize "+str("handle")+": "+why, "unsupported", "")
		}
		return map[string]any{"accepted": true}, nil
	case "runner.detach":
		r.streams.Detach(str("stream"))
		r.chatDetach(str("stream"))
		r.screens.Detach(str("stream"))
		return map[string]any{"accepted": true}, nil
	case "runner.screen.input":
		if err := r.screens.Input(str("stream"), p["event"]); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	case "runner.screen.release":
		if err := r.screens.Release(str("agent"), str("source")); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	case "runner.screen.close":
		if err := r.screens.Close(str("agent"), str("source")); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	case "runner.resync":
		if err := r.streams.Resync(str("stream"), str("reason")); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	case "runner.history":
		before, ok1 := rpc.AsInt(p["before"])
		limit, ok2 := rpc.AsInt(p["limit"])
		if !ok1 || !ok2 {
			return nil, rpc.BadRequestError("before and limit are integers", "before", rpc.InvalidParams)
		}
		return r.streams.History(str("handle"), int(before), int(limit))
	case "runner.stop":
		return r.close(str("agent"), str("handle"))
	case "runner.respawn":
		return r.respawn(str("handle"))
	case "runner.terminals":
		set := r.cfg.Term.ListTerminals()
		if set == nil {
			return nil, errors.New("the terminal host could not list its terminals")
		}
		handles := []string{}
		for h := range set {
			handles = append(handles, h)
		}
		return map[string]any{"handles": handles}, nil
	case "runner.chat.list":
		return r.chatList()
	case "runner.chat.ack":
		return r.chatAck(p)
	case "runner.chat.write":
		return r.chatWrite(p)
	case "runner.chat.write_bound":
		return r.chatWriteBound(p)
	case "runner.chat.identify":
		return r.chatIdentify(p)
	case "runner.chat.serves":
		return r.chatServes(p)
	case "runner.chat.close":
		return r.chatClose(p)
	case "runner.home":
		return map[string]any{"home": r.cfg.Home}, nil
	case "runner.files":
		files, err := homefiles.FromWire(p["files"])
		if err != nil {
			return nil, rpc.BadRequestError(err.Error(), "files", rpc.InvalidParams)
		}
		if err := applyAgentFiles(r.cfg, files, homefiles.Strings(p["deleted"])); err != nil {
			return nil, rpc.Refused(err.Error(), "path", "")
		}
		return map[string]any{"accepted": true}, nil
	case "runner.flush":
		if err := r.sendAgent(str("agent")); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	case "runner.git":
		return r.diskGit(p)
	case "runner.git.lines":
		return r.diskGitLines(p)
	case "runner.path":
		return diskPath(p)
	case "runner.mkdir":
		return diskMkdir(p)
	case "runner.project":
		return r.project(p)
	case "runner.work.pull":
		return r.workPull(p)
	case "runner.work.edits":
		return r.workEdits(p)
	case "runner.work.release":
		return r.releaseWork(str("agent"))
	case "runner.work.fetch":
		return r.workFetch(p)
	case "runner.cli.update":
		return r.cliUpdate(p)
	case "runner.cli.install":
		return r.cliInstall(p)
	case "runner.file":
		return fileon.Serve(p)
	case "runner.running":
		return diskRunning(p)
	case "runner.setup":
		return diskSetup(p)
	case "runner.promote":
		return r.promoteAsked()
	case "runner.set_aside":
		return r.setAside(p)
	}
	return nil, rpc.BadRequestError("no such method: "+method, "method", rpc.NoSuchMethod)
}

// attach starts a stream of the terminal's bytes for the master: its answer is the snapshot, and each notice after it goes up the link
// with notify (termchan.Streams).
func (r *Runner) attach(p map[string]any, notify func(string, map[string]any) bool) (any, error) {
	id, _ := p["stream"].(string)
	handle, _ := p["handle"].(string)
	history, _ := rpc.AsInt(p["history"])
	return r.streams.Attach(id, handle, int(min(max(history, 0), termchan.MaxHistory)), notify)
}

// open opens agent's terminal in folder with command typed at its shell, and records its shell as the agent's session: what runs
// there descends from it, which is what the local socket proves.
func (r *Runner) open(link *rpc.Link, agent, sessionID, folder, command string) (any, error) {
	unlock := r.lockSession(agent)
	defer unlock()
	if link != nil {
		r.mu.Lock()
		current := r.link == link
		r.mu.Unlock()
		if !current {
			return nil, rpc.Refused("the main computer link was replaced", "link", "")
		}
	}
	return r.openLocked(agent, sessionID, folder, command)
}

func (r *Runner) lockSession(agent string) func() {
	value, _ := r.openLocks.LoadOrStore(agent, &sync.Mutex{})
	openLock := value.(*sync.Mutex)
	openLock.Lock()
	return openLock.Unlock
}

func (r *Runner) openLocked(agent, sessionID, folder, command string) (any, error) {
	if agent == "" || folder == "" {
		return nil, rpc.BadRequestError("agent and folder are strings", "agent", rpc.InvalidParams)
	}
	r.mu.Lock()
	old, had := r.sessions[agent]
	r.mu.Unlock()
	if had { // one session an agent: the one before it no longer proves itself the agent's
		if _, err := r.closeLocked(agent, old.Handle); err != nil {
			return nil, err
		}
	}
	if err := r.hookUp(folder); err != nil { // a session whose commits would not be pushed is not opened
		return nil, fmt.Errorf("the hooks of %s could not be set: %w", folder, err)
	}
	// The pane is opened empty and recorded as the agent's before its command is typed: the command is hl launch, whose first call here
	// must find its pane already the agent's, however busy the machine.
	handle, why := r.cfg.Term.CreateTerminal("", folder, agent, agent)
	if handle == "" {
		return nil, fmt.Errorf("could not open a terminal for %s: %s", addr.Ref(agent), why)
	}
	pid := r.cfg.Term.PanePid(handle)
	if pid == 0 || !r.cfg.Tokens.Record(agent, pid) {
		r.cfg.Term.CloseTerminal(handle, true)
		return nil, fmt.Errorf("the session of %s could not be recorded, so it is not opened", addr.Ref(agent))
	}
	// The session is held before the command is typed too: the launch it asks for is written into it, and can ask before Send returns.
	r.mu.Lock()
	ended, stopped := r.ended[agent]
	delete(r.ended, agent)
	opened := session{Handle: handle, Session: sessionID, Pid: pid, Folder: folder}
	r.sessions[agent] = opened
	r.mu.Unlock()
	if ok, why := r.cfg.Term.Send(handle, command, true); !ok {
		r.cfg.Tokens.Forget(agent, pid)
		r.cfg.Term.CloseTerminal(handle, true)
		r.mu.Lock()
		if r.sessions[agent].Handle == handle { // else opened again or stopped meanwhile: that call's record stands
			delete(r.sessions, agent)
			if stopped {
				r.ended[agent] = ended
			}
		}
		err := r.save() // another call may have saved the session meanwhile
		r.mu.Unlock()
		return nil, errors.Join(fmt.Errorf("could not type the launch into %s's terminal: %s", addr.Ref(agent), why), err)
	}
	r.mu.Lock()
	err := r.save()
	r.mu.Unlock()
	if err != nil {
		return nil, err
	}
	r.noteCommit(agent, opened)
	r.beatSoon() // the master hears of what it holds now
	return map[string]any{"handle": handle}, nil
}

func (r *Runner) close(agent, handle string) (any, error) {
	unlock := r.lockSession(agent)
	defer unlock()
	return r.closeLocked(agent, handle)
}

func (r *Runner) closeLocked(agent, handle string) (any, error) {
	r.mu.Lock()
	s, ok := r.sessions[agent]
	r.mu.Unlock()
	if !ok || s.Handle != handle {
		return nil, rpc.NotFoundError(addr.Ref(agent) + " has no session " + handle + " here")
	}
	if ok, why := r.cfg.Term.CloseTerminal(handle, true); !ok {
		return nil, fmt.Errorf("could not close %s: %s", handle, why)
	}
	return map[string]any{"accepted": true}, r.forgetSession(agent, s)
}

// forgetSession drops agent's session s, which is no longer the agent's proof, and what was sent up of its files; a session opened
// for the agent since stays. Its folder is kept (stopped.go).
func (r *Runner) forgetSession(agent string, s session) error {
	r.cfg.Tokens.Forget(agent, s.Pid)
	r.mu.Lock()
	if current, ok := r.sessions[agent]; ok && current.same(s) {
		delete(r.sessions, agent)
		r.keepStopped(agent, s)
	}
	err := r.save()
	r.mu.Unlock()
	r.sendMu.Lock()
	delete(r.sent, agent)
	r.sendMu.Unlock()
	return err
}

func (r *Runner) sessionInPane(handle string) (string, session) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for agent, current := range r.sessions {
		if current.Handle == handle {
			return agent, current
		}
	}
	return "", session{}
}

// respawn leaves a fresh shell in a session's terminal and records that shell as the agent's session in place of the one it ended.
func (r *Runner) respawn(handle string) (any, error) {
	agent, s := r.sessionInPane(handle)
	if agent == "" {
		return nil, rpc.NotFoundError("no session " + handle + " here")
	}
	unlock := r.lockSession(agent)
	defer unlock()
	r.mu.Lock()
	current, exists := r.sessions[agent]
	r.mu.Unlock()
	if !exists || !current.same(s) {
		return nil, rpc.NotFoundError("no session " + handle + " here")
	}
	if ok, why := r.cfg.Term.RespawnTerminal(handle); !ok {
		return nil, fmt.Errorf("could not restart the shell of %s: %s", handle, why)
	}
	r.cfg.Tokens.Forget(agent, s.Pid)
	pid := r.cfg.Term.PanePid(handle)
	recorded := pid != 0 && r.cfg.Tokens.Record(agent, pid)
	if !recorded {
		r.cfg.Term.CloseTerminal(handle, true)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	current, ok := r.sessions[agent]
	if !ok || !current.same(s) { // opened again or stopped meanwhile: that call's record stands
		return map[string]any{"accepted": true}, nil
	}
	if !recorded {
		delete(r.sessions, agent)
		r.keepStopped(agent, s)
		return nil, errors.Join(fmt.Errorf("the new shell of %s could not be recorded, so its terminal is closed", agent), r.save())
	}
	current.Pid = pid
	current.Launch = ""
	r.sessions[agent] = current
	return map[string]any{"accepted": true}, r.save()
}

// launch is hl launch's session.launch_prepare: the master builds the launch for this home and sends the files it starts with, which are
// written here before hl execs what it answered. An account folder it names is AccountsHome's.
func (r *Runner) launch(l *rpc.Link, agent string, params map[string]any) (any, error) {
	r.mu.Lock()
	before, existed := r.sessions[agent]
	r.mu.Unlock()
	if !existed {
		return nil, fmt.Errorf("%s has no session here to launch in", agent)
	}
	forwarded := make(map[string]any, len(params)+1)
	maps.Copy(forwarded, params)
	forwarded["runner_clis"] = launchCLIs()
	got, err := l.Call("node.launch", map[string]any{"agent": agent, "params": forwarded}, hlclient.DeadlineOf("session.launch_prepare"))
	if err != nil {
		return nil, err
	}
	files, err := homefiles.FromWire(got["files"])
	if err != nil {
		return nil, fmt.Errorf("the main computer's files for %s: %w", agent, err)
	}
	dir, _ := got["agent_dir"].(string)
	if !homefiles.Inside(dir) {
		return nil, fmt.Errorf("the main computer named %q as the agent's folder", dir)
	}
	memory, _ := got["memory_dir"].(string) // a master of an older build names none: the agent's own
	if memory == "" {
		memory = filepath.Join(dir, "memory")
	}
	if ok, _ := filepath.Match(filepath.Join("agents", "*", "memory"), memory); !ok || !homefiles.Inside(memory) {
		return nil, fmt.Errorf("the main computer named %q as the agent's memory folder", memory)
	}
	// Its memory is the master's, in the answer or sent as runner.files ahead of it when too big: a file left here by a session before,
	// which the master no longer has, goes. A folder another session here works in (an agent and its temp) is newer here than there
	// until that session sends it up, so it stays as it is.
	shared := r.memoryInUse(agent, memory)
	if shared {
		files = slices.DeleteFunc(files, func(f homefiles.File) bool { return strings.HasPrefix(f.Path, memory+string(filepath.Separator)) })
	}
	shipped := map[string]bool{}
	for _, f := range files {
		shipped[f.Path] = true
	}
	for _, p := range homefiles.Strings(got["shipped"]) {
		shipped[p] = true
	}
	var stale []string
	for p := range homefiles.Stamps(r.cfg.Home, filepath.Join(r.cfg.Home, memory)) {
		if !shared && !shipped[p] {
			stale = append(stale, p)
		}
	}
	if err := applyAgentFiles(r.cfg, files, stale); err != nil {
		return nil, fmt.Errorf("the main computer's files for %s not written: %w", agent, err)
	}
	if err := removeAgentNotes(filepath.Join(r.cfg.Home, dir)); err != nil {
		return nil, fmt.Errorf("the old handoff notes for %s could not be removed: %w", agent, err)
	}
	s, ok, err := r.keepLaunch(agent, before, dir, memory, got["env"])
	if !ok {
		return nil, fmt.Errorf("%s has no session here to launch in", agent)
	}
	if err != nil {
		return nil, err
	}
	r.sendMu.Lock()
	r.sent[agent] = homefiles.Stamps(r.cfg.Home, r.agentFiles(s)...) // what came down is what the master has
	r.sendMu.Unlock()
	// The key folders the session is kept from are this machine's store's, which another user name or home path puts elsewhere.
	keys := sessiontoken.New(r.cfg.Home)
	keys.EnsureKeyFolders()
	store, _ := got["protected"].(string)
	if !filepath.IsAbs(store) || filepath.Base(filepath.Dir(store)) != "protected" {
		store = ""
	}
	logins := func(v any) any {
		v = homefiles.Swap(v, store, keys.Store.Root)
		return homefiles.Swap(v, paths.AccountsDir(r.cfg.Home), paths.AccountsDir(r.cfg.AccountsHome))
	}
	env := homefiles.Strings(logins(got["env"]))
	env = slices.DeleteFunc(env, func(entry string) bool { return strings.HasPrefix(entry, runnerHookBin+"=") })
	env = append(env, runnerHookBin+"="+r.cfg.HL)
	argv := r.useCurrentLogin(env, logins(got["argv"]))
	if local, _ := got["binary_local"].(bool); local {
		if translated, ok := argv.([]any); ok && len(translated) != 0 {
			translated[0] = got["argv"].([]any)[0]
		}
	}
	out := map[string]any{"argv": argv, "env": env, "warnings": got["warnings"]}
	config, codexSetup := logins(got["codex_mcp"]).(string)
	trust, _ := got["trust"].(bool)
	switch {
	case codexSetup:
		r.setupSharedLaunch(out, env, agent, s.Folder, "codex", config)
	case trust && r.cfg.AccountsHome != r.cfg.Home:
		if err := r.setupBorrowedClaude(out, env, dir, s.Folder); err != nil {
			return nil, err
		}
	case trust:
		r.setupSharedLaunch(out, env, agent, s.Folder, team.DefaultVendor, "")
	}
	if h, ok := got["hold"].(map[string]any); ok { // a Chat session: its holder serves under this home's chat folder
		sock, _ := h["socket"].(string)
		if sock != paths.ChatSocket(r.cfg.Home, agent) {
			return nil, fmt.Errorf("the main computer named %q as %s's holder", sock, agent)
		}
		if err := os.MkdirAll(filepath.Dir(sock), 0o700); err != nil {
			return nil, err
		}
		if init, ok := h["init"]; ok {
			h = maps.Clone(h)
			h["init"] = logins(init)
		}
		out["hold"] = h
	}
	if trust {
		r.trust(agent, s.Folder)
	}
	return out, nil
}

func launchCLIs() map[string]map[string]string {
	clis := make(map[string]map[string]string)
	for _, vendor := range team.KnownVendors() {
		driver, ok := agent.New(vendor, agent.Host{})
		if !ok {
			continue
		}
		path := driver.Binary()
		if !filepath.IsAbs(path) {
			continue
		}
		cli := map[string]string{"path": path}
		if vendor == codex.Vendor {
			cli["version"] = codex.BinaryVersion(path)
		}
		clis[vendor] = cli
	}
	return clis
}

// useCurrentLogin updates a launch prepared from an older runner heartbeat.
func (r *Runner) useCurrentLogin(env []string, argv any) any {
	const codexVendor = "codex"
	for _, vendor := range []string{team.DefaultVendor, codexVendor} {
		key := team.ConfigDirEnv(vendor) + "="
		for index, entry := range env {
			if previous, ok := strings.CutPrefix(entry, key); ok {
				current := team.CurrentLoginForLaunch(r.cfg.AccountsHome, vendor, previous)
				env[index] = key + current
				argv = homefiles.Swap(argv, previous, current)
			}
		}
	}
	return argv
}

func (r *Runner) setupSharedLaunch(out map[string]any, env []string, agent, cwd, vendor, config string) {
	for _, entry := range env {
		dir, ok := strings.CutPrefix(entry, team.ConfigDirEnv(vendor)+"=")
		if !ok {
			continue
		}
		warnings := homefiles.Strings(out["warnings"])
		// Every shared item for an account of this runner's own home, not only the instructions: a folder made before the shared settings
		// existed has no hooks until its next launch links them. A login lent from another home gets the instructions only, as its hooks are
		// the engine's to prepare. The account's own real file is never replaced.
		link := team.LinkSharedInstructions
		if r.cfg.AccountsHome == r.cfg.Home {
			link = team.LinkAccountConfig
		}
		if err := link(r.cfg.Home, dir, vendor); err != nil {
			warnings = append(warnings, fmt.Sprintf("warning: shared settings could not be linked (%v)", err))
		}
		argv := homefiles.Strings(out["argv"])
		if vendor == "codex" && codex.HasLaunchProfiles(argv) {
			out["argv"] = team.WithCodexProfile(argv, r.cfg.Home, dir, cwd, agent, config, func(msg string) {
				warnings = append(warnings, msg)
			})
		}
		out["warnings"] = warnings
		return
	}
}

// trust marks folder trusted in the config of each of this machine's claude accounts, as the master marks its own, so the session
// opens without the folder-trust dialog on whichever it starts on.
func (r *Runner) trust(agent, folder string) {
	var dirs []string
	for _, name := range AccountFolders(r.cfg.AccountsHome) {
		if team.AccountVendor(r.cfg.AccountsHome, name) != team.DefaultVendor {
			continue
		}
		if a, ok := loggedInAccount(r.cfg.AccountsHome, name); ok {
			dirs = append(dirs, filepath.Join(r.cfg.AccountsHome, a.Dir))
		}
	}
	claudetrust.Prepare(folder, dirs, func(f string, a ...any) { r.cfg.Log("  %s: "+f, append([]any{agent}, a...)...) })
}

// SendEvery is how often the runner looks for an agent's memory and handoff note having changed.
const SendEvery = 2 * time.Second

// sendUp sends each agent's changed files up to the master until Close.
func (r *Runner) sendUp() {
	defer r.wg.Done()
	t := time.NewTicker(SendEvery)
	defer t.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-t.C:
		}
		r.mu.Lock()
		agents := make([]string, 0, len(r.sessions))
		for a, s := range r.sessions {
			if s.Agent != "" && r.link != nil { // with no master to send to, they wait for the next look
				agents = append(agents, a)
			}
		}
		r.mu.Unlock()
		for _, a := range agents {
			if err := r.sendAgent(a); err != nil {
				r.cfg.Log("runner: %s's files not sent to the main computer: %v", a, err)
			}
		}
	}
}

// memoryInUse is whether a session here other than agent's works in the memory folder memory.
func (r *Runner) memoryInUse(agent, memory string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for a, s := range r.sessions {
		if a != agent && s.Agent != "" && s.memory() == memory {
			return true
		}
	}
	return false
}

// agentFiles are the files of a session's agent that go up: its memory and its handoff note.
func (r *Runner) agentFiles(s session) []string {
	var files []string
	if !s.MemoryUnknown {
		files = append(files, filepath.Join(r.cfg.Home, s.memory()))
	}
	dir := filepath.Join(r.cfg.Home, s.Agent)
	entries, _ := os.ReadDir(dir)
	for _, entry := range entries {
		if !entry.IsDir() && paths.IsHandoffNote(entry.Name()) {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}
	return files
}

func removeAgentNotes(dir string) error {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if !entry.IsDir() && paths.IsHandoffNote(entry.Name()) {
			if err := os.Remove(filepath.Join(dir, entry.Name())); err != nil && !os.IsNotExist(err) {
				return err
			}
		}
	}
	return nil
}

// memory is the session's memory folder under the home.
func (s session) memory() string {
	if s.Memory != "" {
		return s.Memory
	}
	return filepath.Join(s.Agent, "memory")
}

// upPath is path (under the home) as node.agent_files names it: memory/<file> for its memory, else under its agent's folder.
func (s session) upPath(path string) (string, error) {
	if rel, err := filepath.Rel(s.memory(), path); err == nil && homefiles.Inside(rel) {
		return filepath.Join("memory", rel), nil
	}
	return filepath.Rel(s.Agent, path)
}

// sendAgent sends the agent's files that changed since they were last sent: node.agent_files, by path under its folder.
func (r *Runner) sendAgent(agent string) error {
	r.sendMu.Lock()
	defer r.sendMu.Unlock()
	r.mu.Lock() // under sendMu, so a close that forgot the agent meanwhile is seen
	s, ok := r.sessions[agent]
	l := r.link
	r.mu.Unlock()
	if !ok || s.Agent == "" {
		return rpc.NotFoundError(addr.Ref(agent) + " has no session here")
	}
	if l == nil {
		return errors.New("the main computer cannot be reached now")
	}
	now := homefiles.Stamps(r.cfg.Home, r.agentFiles(s)...)
	changed, gone := homefiles.Changed(r.sent[agent], now)
	if len(changed) == 0 && len(gone) == 0 {
		return nil
	}
	var abs []string
	for _, p := range changed {
		abs = append(abs, filepath.Join(r.cfg.Home, p))
	}
	files, err := homefiles.Collect(r.cfg.Home, abs...)
	if err != nil {
		return err
	}
	for i := range files {
		if files[i].Path, err = s.upPath(files[i].Path); err != nil {
			return err
		}
	}
	deleted := make([]string, 0, len(gone))
	for _, p := range gone {
		rel, err := s.upPath(p)
		if err != nil {
			return err
		}
		deleted = append(deleted, rel)
	}
	for _, m := range homefiles.Messages(files, deleted) {
		m["agent"] = agent
		if _, err := l.Call("node.agent_files", m, hlclient.Quick); err != nil {
			return err
		}
	}
	r.sent[agent] = now
	return nil
}

// save writes the sessions, running and stopped, to runner.json; called with r.mu held.
func (r *Runner) save() error {
	b, err := json.Marshal(r.keptInFile())
	if err != nil {
		return err
	}
	return atomicfile.Write(StateFile(r.cfg.Home), string(b))
}

// sessionPid is the process of agent's session here, 0 for none: its exit ends the session's turn.
func (r *Runner) sessionPid(agent string) int {
	r.mu.Lock()
	s, ok := r.sessions[agent]
	r.mu.Unlock()
	if ok && s.Pid == 0 && r.cfg.Term != nil {
		return r.cfg.Term.PanePid(s.Handle)
	}
	return s.Pid
}

// linked is the link to the master, nil while it is not reached.
func (r *Runner) linked() *rpc.Link {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.link
}

// held is whether the limit on cellular data holds this machine's pulls now.
func (r *Runner) held() bool { return r.metered.Load() && !r.unlimited.Load() }

// linkedHow is the link to the master now and whether it is over the relay.
func (r *Runner) linkedHow() (*rpc.Link, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.link, r.relayed
}

// tellTurn marks agent's turn for the master (node.turn), sent by sendTurns. While the master is away nothing is sent: the link's next
// start tells every session's.
func (r *Runner) tellTurn(agent string) {
	r.mu.Lock()
	r.changed[agent] = true
	r.mu.Unlock()
	select {
	case r.turnSent <- struct{}{}:
	default:
	}
	r.appTurnChanged()
}

// sendTurns sends each marked agent's turn as the tracker holds it when it is sent, one at a time: a newer view is never overtaken by
// an older one, and changes that came meanwhile go as one.
func (r *Runner) sendTurns() {
	defer r.wg.Done()
	var fencedLink *rpc.Link
	fenced := map[string]bool{}
	waiting := map[string]time.Time{}
	logged := map[string]bool{}
	for {
		select {
		case <-r.stop:
			return
		case <-r.turnSent:
		}
		r.mu.Lock()
		agents := r.changed
		r.changed = map[string]bool{}
		l := r.link
		r.mu.Unlock()
		if l == nil {
			continue
		}
		if l != fencedLink {
			fencedLink = l
			fenced = map[string]bool{}
			waiting = map[string]time.Time{}
			logged = map[string]bool{}
		}
		var retry []string
		fenceWait := false
		for agent := range agents {
			if r.hooks != nil && !fenced[agent] {
				if !r.passTurnFence(agent, waiting, logged) {
					retry = append(retry, agent)
					fenceWait = true
					continue
				}
				fenced[agent] = true
			}
			view := r.turns.ViewOf(agent)
			if r.hooks != nil {
				var err error
				view, err = r.hooks.ViewOf(agent)
				if err != nil {
					retry = append(retry, agent)
					continue
				}
			}
			r.mu.Lock()
			current := r.sessions[agent]
			r.mu.Unlock()
			if current.Launch != "" && view.Launch != current.Launch {
				view = turns.View{Launch: current.Launch}
			}
			if _, err := l.Call("node.turn", map[string]any{"agent": agent, "view": view}, hlclient.Quick); err != nil {
				r.cfg.Log("runner: %s: its turn did not reach the main computer: %v", agent, err)
				var refused *rpc.Error
				if !errors.As(err, &refused) || refused.Data["gate"] != "not_on_node" {
					retry = append(retry, agent)
				}
			}
		}
		if len(retry) != 0 {
			delay := time.Second
			if fenceWait {
				delay = 100 * time.Millisecond
			}
			select {
			case <-r.stop:
				return
			case <-time.After(delay):
			}
			r.mu.Lock()
			if r.link == l {
				for _, agent := range retry {
					r.changed[agent] = true
				}
			}
			r.mu.Unlock()
			select {
			case r.turnSent <- struct{}{}:
			default:
			}
		}
	}
}

const loginHookObserved = "runner_login_observed"

func (r *Runner) loginFolder(kind string, data map[string]any) string {
	errType, _ := data["error"].(string)
	if kind == "Stop" || kind == "StopFailure" && (&team.Stall{Error: errType}).LoginExpired() {
		path, _ := data["transcript_path"].(string)
		return transcriptFolder(r.cfg.AccountsHome, path)
	}
	return ""
}

func (r *Runner) observeLoginHook(kind string, data map[string]any) {
	if folder := r.loginFolder(kind, data); folder != "" {
		now := time.Now()
		data[loginHookObserved] = now.Format(time.RFC3339Nano)
		if r.meters.noteLogin(folder, kind == "StopFailure", now) {
			r.beatSoon()
		}
	}
}

// sendHook is hooks.Recorder's Forward: the event to the master as the agent's own hook.record, its nudge back.
func (r *Runner) sendHook(agent, kind string, data map[string]any, requestID string, at int64) (string, error) {
	r.noteStarts(agent, data, at)
	if folder := r.loginFolder(kind, data); folder != "" {
		failed := kind == "StopFailure"
		if failed {
			defer r.beatSoon()
			r.beatMu.Lock()
			defer r.beatMu.Unlock()
		}
		stamp, _ := data[loginHookObserved].(string)
		observed, err := time.Parse(time.RFC3339Nano, stamp)
		if err != nil { // hl can spool a hook while this runner is stopped
			observed = time.Unix(at, 0)
		}
		if r.meters.noteLogin(folder, failed, observed) {
			r.beatSoon()
		}
		data = maps.Clone(data)
		delete(data, loginHookObserved)
		if failed {
			data["runner_login_folder"] = folder
		}
	}
	l := r.linked()
	if l == nil {
		return "", hooks.ErrUnreached
	}
	got, err := l.Call("node.forward", map[string]any{"agent": agent, "method": "hook.record", "client": "hl",
		"params": map[string]any{"agent": agent, "kind": kind, "data": data, "at": at, "request_id": requestID}}, hlclient.Quick)
	var refused *rpc.Error
	if err != nil && !errors.As(err, &refused) {
		return "", fmt.Errorf("%w: %v", hooks.ErrUnreached, err)
	}
	if err != nil {
		return "", err
	}
	r.tellTurn(agent) // a hook that moves no state can still change the view (doing, settled)
	nudge, _ := got["nudge"].(string)
	return nudge, nil
}

// drainSpool sends what was spooled while the master was away, in order, once it is reached again.
func (r *Runner) drainSpool() {
	defer r.wg.Done()
	for {
		select {
		case <-r.stop:
			return
		case <-time.After(hooks.SpoolEvery):
		}
		if r.linked() == nil {
			continue
		}
		if _, err := r.hooks.Ingest(); err != nil && !errors.Is(err, hooks.ErrUnreached) {
			r.cfg.Log("runner: the hook spool: %v", err)
		}
		if err := r.hooks.NoteFailedTurns(); err != nil {
			r.cfg.Log("runner: failed turns: %v", err)
		}
	}
}

// runnerTurns is hooks.Recorder's FailedTurns for the sessions of Home's accounts: the account is the one whose folder holds the transcript.
type runnerTurns struct{ team.HooklessAccounts }

func (l runnerTurns) FailedTurn(_, transcript string) (agent.FailedTurn, bool) {
	return l.HooklessAccounts.FailedTurn(accountOf(l.Home, transcript), transcript)
}

// accountOf is the account whose folder under home holds path, "" when none does. A home with no accounts table (a lent machine)
// names an account by its folder.
func accountOf(home, path string) string {
	folder := transcriptFolder(home, path)
	return cmp.Or(paths.AccountOfFolder(home, folder), folder)
}

// transcriptFolder is the raw name the runner reports in its heartbeat.
func transcriptFolder(home, path string) string {
	rel, err := filepath.Rel(paths.AccountsDir(home), path)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return ""
	}
	parts := strings.Split(rel, string(filepath.Separator))
	folder := parts[0]
	if folder == paths.Unregistered && len(parts) > 1 { // a folder a login its master started made
		folder = parts[1]
	}
	return folder
}

// transcriptWait bounds a transcript line's send: the tracker's watcher waits on it, and its Esc and doing reads with it.
const transcriptWait = 3 * time.Second

// transcriptLines sends what each line of agent's session transcript holds for chat to the master (node.transcript).
func (r *Runner) transcriptLines(agent, session string) func([]byte) {
	return r.subagentTranscriptLines(agent, session, "")
}

func (r *Runner) subagentTranscriptLines(agent, session, parent string) func([]byte) {
	return func(line []byte) {
		at, rows := transcript.RowsUnder(line, parent)
		l := r.linked()
		if len(rows) == 0 || l == nil {
			return
		}
		params := map[string]any{"agent": agent, "session": session, "at": at, "rows": rows}
		if !rpc.FitsMessage(params) { // sent, it would end the link
			r.cfg.Log("runner: %s: a transcript line with more rows than the link carries was left out of chat", agent)
			return
		}
		if _, err := l.Call("node.transcript", params, transcriptWait); err != nil {
			r.cfg.Log("runner: %s: transcript rows did not reach the main computer: %v", agent, err)
		}
	}
}

// TokensEvery is how often a runner reads what its accounts' transcripts gained and sends it to the master.
const TokensEvery = 30 * time.Second

// TokensFile is where a runner keeps how far it has sent each account's transcripts.
func TokensFile(home string) string { return filepath.Join(home, "token-offsets.json") }

// sendTokens reads, every TokensEvery, the calls this machine's accounts' transcripts gained and sends them to the master
// (node.tokens), which counts them in its usage. A file's position moves only once the master has taken its calls, so a call is never
// lost; one sent twice counts once there (token_calls is keyed by session and request).
func (r *Runner) sendTokens() {
	defer r.wg.Done()
	u := &usage.Env{Home: r.cfg.AccountsHome}
	for {
		select {
		case <-r.stop:
			return
		case <-time.After(TokensEvery):
		}
		if err := r.SendTokens(u); err != nil {
			r.cfg.Log("runner: tokens: %v", err)
		}
	}
}

// SendTokens is one pass of sendTokens.
func (r *Runner) SendTokens(u *usage.Env) error {
	l := r.linked()
	if l == nil {
		return nil
	}
	kept := map[string]map[string]any{}
	if b, err := os.ReadFile(TokensFile(r.cfg.Home)); err == nil {
		json.Unmarshal(b, &kept)
	}
	var failed error
	for _, acct := range r.cfg.Accounts() {
		calls, moved, ok := u.NewCalls(acct, kept[acct], usage.BytesPerTick)
		if !ok {
			continue
		}
		if len(calls) > 0 {
			if _, err := l.Call("node.tokens", map[string]any{"account": acct, "calls": calls}, hlclient.Quick); err != nil {
				failed = errors.Join(failed, fmt.Errorf("%s: %w", acct, err)) // kept where it was, sent again next pass; the others go on
				continue
			}
		}
		kept[acct] = moved
		b, err := json.Marshal(kept)
		if err != nil {
			return err
		}
		if err := atomicfile.Write(TokensFile(r.cfg.Home), string(b)); err != nil {
			return err
		}
	}
	return failed
}

// MirrorEvery is how often a runner pulls what the board's copy on the master gained.
const MirrorEvery = time.Second

// mirror keeps this machine's copy of the master's board (boardcopy.Dir) up to date, if it is shared: each pull brings what it lacks
// and drops what the master dropped. An unshared one is refused, and keeps no copy.
func (r *Runner) mirror() {
	defer r.wg.Done()
	var workAt time.Time
	for {
		select {
		case <-r.stop:
			return
		case <-time.After(MirrorEvery):
		}
		if err := r.Pull(); err != nil {
			r.cfg.Log("runner: the board's copy: %v", err)
		}
		if time.Since(workAt) >= WorkMirrorEvery {
			workAt = time.Now()
			if err := r.PullWork(); err != nil {
				r.cfg.Log("runner: the commits of tasks: %v", err)
			}
		}
	}
}

// Pull is one pass of mirror: it pulls until the copy here holds all of the master's: the board's, then each person's store this machine
// may keep (pullStores). One pull at a time: two would write the same files' pieces. Over the relay it pulls nothing: every byte there is counted, so the copy waits for a direct link, falling behind
// meanwhile as node.status shows.
func (r *Runner) Pull() error {
	r.pulling.Lock()
	defer r.pulling.Unlock()
	r.copy.Dir = boardcopy.Dir(r.cfg.Home)
	if r.unshared.Load() {
		return r.dropCopies()
	}
	err := r.pullCopy(&r.copy, "")
	return errors.Join(err, r.pullStores())
}

// pullCopy pulls until the mirror m (of the board, or of the store of person) holds all of the master's copy; it is dropped when the
// master refuses this machine one.
func (r *Runner) pullCopy(m *boardcopy.Mirror, person string) error {
	dir := m.Dir
	for {
		l, relayed := r.linkedHow()
		if l == nil || relayed || r.held() || r.leading {
			return nil
		}
		at, err := m.At()
		if err != nil {
			return err
		}
		pos := map[string]any{"upto": at.Upto, "parts": at.Parts}
		if person != "" {
			pos["store"] = person
		}
		if at.Snapshot != nil {
			pos["snapshot"] = at.Snapshot
		}
		got, err := l.Call("node.copy.pull", pos, hlclient.Quick)
		var refused *rpc.Error
		if errors.As(err, &refused) && (refused.Data["gate"] == "owner") { // only shared machines keep one
			m.Forget()
			return os.RemoveAll(dir)
		}
		if errors.As(err, &refused) && (refused.Data["gate"] == "relay" || refused.Data["gate"] == "cellular") { // the link went over the relay, or onto cellular data, meanwhile
			return nil
		}
		if err != nil {
			return err
		}
		b, err := json.Marshal(got)
		if err != nil {
			return err
		}
		var res boardcopy.Answer
		if err := json.Unmarshal(b, &res); err != nil {
			return err
		}
		if cleared, err := boardcopy.Adopt(dir, res.Board); err != nil || cleared { // what it answered was for files no longer here
			m.Forget()
			if err != nil {
				return err
			}
			continue
		}
		if err := m.Take(res); err != nil {
			return err
		}
		if !res.More {
			return nil
		}
	}
}
