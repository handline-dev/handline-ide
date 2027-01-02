// Package daemon runs the listeners: the local socket, and the optional network listener, one contract on both.
package daemon

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"time"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	_ "github.com/handline/handline/go/agentctl/agent/vendors"
	"github.com/handline/handline/go/agentctl/chatport"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/agenthost"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/actioncancel"
	"github.com/handline/handline/go/internal/adminwrites"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/chats"
	"github.com/handline/handline/go/internal/chatterm"
	"github.com/handline/handline/go/internal/chatwrites"
	"github.com/handline/handline/go/internal/cliupdate"
	"github.com/handline/handline/go/internal/cliupdates"
	"github.com/handline/handline/go/internal/computeruse"
	"github.com/handline/handline/go/internal/deskrpc"
	"github.com/handline/handline/go/internal/filerw"
	"github.com/handline/handline/go/internal/groups"
	"github.com/handline/handline/go/internal/holepunch"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/inputhold"
	"github.com/handline/handline/go/internal/loginpath"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/office"
	"github.com/handline/handline/go/internal/pausewrites"
	"github.com/handline/handline/go/internal/peoplewrites"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/internal/prefs"
	"github.com/handline/handline/go/internal/presence"
	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/screen"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/internal/termchan"
	"github.com/handline/handline/go/internal/traffic"
	"github.com/handline/handline/go/internal/watcher"
	"github.com/handline/handline/go/internal/webtab"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/version"
	"github.com/handline/handline/go/protocol/authority"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/access"
	"github.com/handline/handline/go/scheduler/leases"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/runs"
	"github.com/handline/handline/go/scheduler/schedules"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/landok"
	"github.com/handline/handline/go/taskboard/supervisor"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// daemonLock is the name of the lock that keeps one daemon running per home.
const daemonLock = "daemon"

type Config struct {
	BringFinish taskwrites.BringFinish
	Home        string
	DBFile      string
	SocketFile  string
	// Claude is the claude binary agents are run with, for daemon.status missing_tools; empty: the daemon runs no agent side.
	Claude string
	// Listen is the address the network listener binds; empty leaves it off. With CertFile and KeyFile it is a TLS
	// WebSocket. With neither it is plain: Listen is ":PORT" (the VPN interface address is found) or a VPN
	// interface or loopback address, and it serves plain HTTP/ws.
	Listen            string
	CertFile, KeyFile string
	Log               func(format string, args ...any)
	Auth              authority.Authority // nil: the protected store of Home

	WebDir string // the built web UI the listener serves on its own origin; empty serves none
	// AccountServer is where a sign-in on this master goes (https://host); "" for $HANDLINE_ACCOUNT_SERVER, else Handline's own.
	AccountServer string
	Advertise     string // the host:port a pairing code names, when it differs from where the listener binds
	// AddressesHome is the home whose network_addresses the doors serve, "" for Home: a cluster engine serves those of its Mac's own
	// daemon, a fact about the machine, read live so a change in that home's Settings reaches the engine at its next relisten.
	AddressesHome string

	Terminal term.Backend // the host the daemon reads panes from; nil is the configured one (tests give a fake)
	// Turns, when set, says whether a terminal agent is mid-turn from its hooks and transcript; nil reads its screen (-turns-from-hooks).
	Turns *turns.Tracker
	// StopForLogout ends an account's sessions on a machine for a logout (compose.Parts.StopForLogout); nil ends none.
	StopForLogout func(node, account string) (release func(), err error)
	// ChatPort reads the streams of the agents in Chat mode; nil knows none.
	ChatPort func() *chatport.Port
	// Punch is how the direct path to a runner on another network is found (holepunch): the zero value a real machine's.
	Punch holepunch.Settings
	// BoardCopy keeps a copy of the board for the owner's runners (boardcopy): a master's daemon runs with it.
	BoardCopy bool
	// Discoverable announces the master's direct door on the LAN (DNS-SD), so a joined machine whose stored addresses no longer answer finds
	// it by its fingerprint: a master's daemon runs with it.
	Discoverable bool
	// MacAsks follows the macOS permission windows the agents' programs here raise (package macask): a daemon that runs agents on macOS.
	MacAsks bool

	// EnsureFounderKey makes the founder key when there is none and reports whether the store could be written (the daemon main sets it
	// to the home's tokens: the store is outside the home, so a test leaves it nil).
	EnsureFounderKey func() bool

	// Watch runs the detectors that turn the board's changes into rows of the stream.
	Watch bool
	// HealthEvery is how often DaemonStatus.health is looked at for a change to tell; 0 is healthEvery.
	HealthEvery time.Duration
	// UpdateEvery is how often the master's Auto update is looked at; 0 is stepEvery.
	UpdateEvery time.Duration
	// Load, when set, is the process tracker shared with the agent views (its servers) and the load gate (its machine), run whether or
	// not Watch is; the daemon gives it the database and the panes. Nil makes one for Watch.
	Load *procload.Tracker
	// Screens, when set, is the screen pipeline shared with the agent views (their open sources); the daemon gives it the sources, the
	// runners and the telling. Nil makes one.
	Screens *screenpipe.Hub
	// WebTabs, when set, is the desktop app's web tabs shared with the held changes the tick applies (a retire lets go of its tab). Nil
	// makes them.
	WebTabs *webtab.Tabs
	// Context is the model id and context figures of an agent on an account (agent.strip). Nil leaves them null.
	Context func(agent, account string) (string, *int, *int64, int)
	// Delivery is what the supervisor knows of why a queued line waits (a chat line's sending_reason). Nil leaves out the reasons that need it.
	Delivery reads.Delivery
	// KeepAwake is whether the sleep lock is held now, and since when (DaemonStatus.keep_awake.held). Nil reads as not held.
	KeepAwake func() (bool, time.Time)
	// SlowTick is the line of a tick that ran long in the last minutes, for the slowness watch; nil or "" for none.
	SlowTick func() string
	// Session makes the env of the session methods (session.start, wake, stop, restart, park, interrupt) once the lifecycle is built; nil
	// serves none of them.
	Session func() *sessionrpc.Env
	// PromptChanged is told an agent whose prompt row opened or went, so its stored view follows the card at once. Nil leaves it to the tick.
	PromptChanged func(agent string)
	// RefreshAgents schedules agent view refreshes when machine facts change.
	RefreshAgents func()
	// AccountChanged is told an account that was added or whose login moved, here or on a runner, so the stored views of its person's seats
	// follow at once. Nil leaves it to the tick.
	AccountChanged func(account string)
	// Held is the session calls a held roster change is carried by, false before the tick is built: a call waiting on one carries it
	// itself, not only the tick. Nil leaves it to the tick.
	Held func() (proposalwrites.HeldPorts, bool)
	// Tools is the tools (vendors) an agent may move to, each with an account it may run on; nil before the lifecycle is built, and
	// nil serves every tool.
	Tools        func(agent string) []string
	LoginNeedFor func(agent, person, target string) (*team.LoginNeed, string, error)
	// OnPrompts is given the prompt code once it is built, so a Chat agent's asks are raised and answered through it. Nil gives it nobody.
	OnPrompts func(*prompts.Env)
	// OnOpen is given the database once it is open, for the parts built before it was (the supervisor's ports, the tick), and the
	// runners linked to this master.
	OnOpen func(db *sql.DB, env *supervisor.Env, runners *nodes.Registry)
	// BeforeClose is called by Close once the connections have ended, before the database closes, to wait for work the parts run off
	// the caller (the heal steps).
	BeforeClose func()
	// StopWork, when set, stops the tick and returns once it has: the master hands over, or a newer one outranked it.
	StopWork func()
	// machine is what a test has this daemon read in place of its machine, one per daemon (Start makes it); interfaces, when set,
	// lists the interface addresses in place of the machine's.
	machine    *machineView
	interfaces func() ([]ifaceAddr, error)
}

// Daemon is a running daemon. Close stops the listeners and waits for the connections to end.
type Daemon struct {
	sessionReleaseLocks sync.Map
	cliupdatesOnce      sync.Once
	cliupdatesEnv       *cliupdates.Env // the updates of vendors' CLIs on machines (device.update_cli)
	cliVersions         cliupdate.Versions
	cfg                 Config
	db                  *sql.DB
	lent                func() // takes db back from the shared handles (store.Lend)
	copier              *boardcopy.Copier
	stores              boardcopy.Stores // the copies of the person stores this board machine holds
	hooks               *hooks.Recorder
	files               *filerw.Env        // file.read, file.write and the shared docs
	pause               pauseClock         // the founder's pause of new work: its until tells the status topic
	health              healthWatch        // the health the status topic was last told
	hclock              *reads.HealthClock // since when health has had its level, for every server

	// cancels is each kind of long action's own cancel, which action.cancel calls.
	cancels actioncancel.Registry

	// headless is whether a terminal runs a Chat session now, as agent.get tells it: for the agent rows' session_mode_now.
	headless           func(agent, handle string) bool
	settled            *watcher.Settled // nil without Watch
	tally              rpc.Tally        // the calls both servers answer, logged each minute (tallyLoop)
	enrollMu           sync.Mutex       // one machine registers at the account server at a time (relayEnroll)
	relayKeysMu        sync.RWMutex
	relayKeysCached    []string            // the last owner-machine list sent on heartbeats
	relayRegistrations []accountsrv.Device // the last successful account-server list
	relayListKnown     bool
	shareMu            sync.Mutex    // one change to what is asked and answered of a device's Share at a time
	strangers          sync.Map      // the owner registrations this master did not pair, each logged once (masterKeys)
	joinMu             sync.Mutex    // serializes joins and invite record changes
	inviteWake         chan struct{} // a new invite to check
	people             *peoplewrites.Env
	removalWake        chan struct{} // a removal to ask the account server for
	deviceAsks         *deviceAsks
	traffic            traffic.Meter   // what the network doors carry to each kind of device, written each minute (tallyLoop)
	views              reads.ViewCache // the agents' view fields, shared by every read of them
	weeks              reads.WeekLog   // what the accounts' weeks used, shared by every read of them
	loginObservations  reads.LoginObservations
	logins             *weblogin.Manager // the web logins
	ghLogins           *ghlogin.Manager  // the people's GitHub logins
	githubCheckWake    chan struct{}
	githubReportMu     sync.Mutex // orders the local folder snapshot with its durable report

	acctMu        sync.Mutex        // one account.changed is made and published at a time, so the topic gets a login's moves in order
	acctSeq       map[string]uint64 // the number of the last move published for each account
	prompts       *prompts.Env
	usageSeen     map[string]string     // the usage loop's own: each account's row as last told the accounts topic (usageKey); nil before the first look
	tchan         *termchan.Env         // the terminal channel and the input hold
	screens       *screenpipe.Hub       // the agents' screen sources, watched and held
	helper        computeruse.Client    // the helper that reads and captures another app's window, started on first use
	pages         pageFollows           // the agents' own browsers followed for the page each is on
	webtabs       *webtab.Tabs          // the desktop app's web tabs an agent can drive
	presence      *presence.Tracker     // who is here now, by their open connections
	placer        *placement.Placer     // the machine each session opens on
	load          *procload.Tracker     // every process and whose it is; nil when the daemon does not watch
	cleaner       *housekeeping.Orphans // of what agents left running here; nil when the daemon does not watch the processes
	leases        *leases.Manager       // the port leases and the shared runs' turns
	runs          *runs.Book            // the shared runs, as the leases and the hook read them
	holds         *inputhold.Store      // who holds each terminal's input
	single        *lock.Hold            // the daemon singleton, held while this daemon runs
	serving       *store.Serving        // the board's serve lock, so no other process migrates it under this daemon
	stop          chan struct{}         // closed by Close: the spool loop ends
	started       time.Time
	ln            net.Listener
	local         *rpc.Server
	net           *netDoors
	signin        signIn           // the owner's sign-in at the account server, while one is in progress
	dev           *devices.Manager // nil unless the network listener is on
	backs         portBacks        // the /port relays waiting for their runner's back-dial
	app           appShell         // the Mac app around this daemon, as its shell tells it
	channelMu     sync.Mutex       // one followChannel at a time
	upd           updates          // the master's Auto update
	looks         ownLooks         // what the master's own heartbeat looks up on this machine
	blocks        ownBlocks        // what stops agents on this machine, as nodes.changed last told it
	up            upWatch          // each lent machine's Up as nodes.changed last told it
	updates       updateHolds      // the machines an accepted Update shows as updating
	updateRows    updateRows       // the update actions this process began
	nodes         *nodes.Registry  // the runners linked to this master
	unplace       func()           // stops git reads going to a runner's project folders
	master        *mastership      // whether this master holds its writes, and must start again
	push          *push.Sender
	hub           *stream.Hub
	wg            sync.WaitGroup
	envOnce       sync.Once
	screenOnce    sync.Once
	screenControl *screen.Env
	envMade       *supervisor.Env
	mu            sync.Mutex
	conns         map[net.Conn]struct{}
	closing       bool
	closeOnce     sync.Once
}

// agentPanes is each agent's terminal pane process, from one listing of the host's panes; none when the host cannot list them.
func (d *Daemon) agentPanes() map[string]int {
	host := d.cfg.Terminal
	if host == nil {
		host = agenthost.Current(d.cfg.Home)
	}
	lister, ok := host.(term.PaneLister)
	if !ok {
		return nil
	}
	panes, ok := lister.ListPanes()
	if !ok {
		return nil
	}
	pid := map[string]int{}
	for _, p := range panes {
		pid[p.Handle] = p.PID
	}
	rows, err := d.db.Query("SELECT agent, terminal FROM agent_state WHERE COALESCE(terminal, '') != ''")
	if err != nil {
		return nil
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var agent, handle string
		if err := rows.Scan(&agent, &handle); err != nil {
			return nil
		}
		if pid[handle] != 0 {
			out[agent] = pid[handle]
		}
	}
	if rows.Err() != nil {
		return nil // as when the host cannot list: not known, and never a short list read as the whole
	}
	return out
}

// env is the telling layer the writes run on: its ports are set once the tick is wired, and until then a write is made and what it tells is
// left to the tick.
func (d *Daemon) env() *supervisor.Env {
	d.envOnce.Do(func() {
		d.envMade = &supervisor.Env{DB: d.db, Home: d.cfg.Home, Log: d.cfg.Log}
	})
	return d.envMade
}

// teller is what follows the task and chat writes: the supervisor Env once every port has its owner, since a
// missing port is a nil call. Nil tells nothing; the tick does it later.
func (d *Daemon) teller() taskwrites.Teller {
	if e := d.env(); e.Ports.Wired() {
		return e
	}
	return nil
}

// adminEnv is what the founder's configuration writes run on.
func (d *Daemon) adminEnv() *adminwrites.Env {
	env := &adminwrites.Env{DB: d.db, Home: d.cfg.Home, Logins: d.logins, GitHub: d.ghLogins, Changed: d.accountAdded,
		LocalLoggedOut: d.loginObservations.LoggedOut, NodesChanged: d.nodesChanged, Network: d.networkSetting(), Cancels: &d.cancels,
		ChannelSet: d.followChannel, StopForLogout: d.cfg.StopForLogout}
	if d.nodes != nil {
		env.Machine, env.NodeLoggedIn = d.nodes.Project, d.nodes.LoggedIn
		env.GitHubDrop = d.nodes.DropGitHub
		env.GitHubChanged = d.githubChanged
		logins := nodes.Logins{R: d.nodes}
		env.LogOutElsewhere, env.LoginsElsewhere, env.LogOutLeft = logins.LogOut, logins.Of, logins.LogOutLeft
		env.LogOutOn, env.CanLogOutOn = logins.LogOutOn, logins.CanLogOutOn
	}
	return env
}

// personLogsOut drops a removed person's GitHub connection here, and logs their AI accounts out of every machine and removes them, in
// the background, as a logout on another machine can take a minute; one a machine did not log out (offline, say) is tried again, less
// often each time, while the daemon runs.
func (d *Daemon) personLogsOut(person string) {
	if d.hub != nil {
		d.reportOwnGitHub()
	}
	d.disconnectRemovedGitHub(person)
	go func() {
		for wait := time.Minute; ; wait = min(2*wait, time.Hour) {
			err := d.adminEnv().LogOutAccountsOf(person)
			if err == nil {
				return
			}
			d.cfg.Log("people: not every account of %s was logged out, so it is tried again in %s: %v", person, wait, err)
			select {
			case <-d.stop:
				return
			case <-time.After(wait):
			}
		}
	}()
}

// proposalEnv is what proposal.decide runs on: the telling layer for the proposer, and the process table when the Env has an observer.
func (d *Daemon) proposalEnv() *proposalwrites.Env {
	env := d.env()
	rd := &reads.Env{DB: d.db, Home: d.cfg.Home}
	h := &proposalwrites.Env{DB: d.db, Home: d.cfg.Home, Say: env, Log: d.cfg.Log, ProposalView: rd.ProposalView,
		Settings: rd.SettingsSource(), ClusterSet: d.adminEnv().SettingsSet, AccountSet: d.adminEnv().AccountWrite,
		AccountChanged: d.accountRowChanged, SetNode: d.setNode, Gone: d.webtabs.Gone, Held: d.cfg.Held, Tools: d.cfg.Tools,
		Emit: func(topic, typ string, data map[string]any) error {
			_, err := d.hub.Append(stream.Entry{Topic: topic, Type: typ, Data: data})
			return err
		}}
	if d.tchan != nil {
		h.Runs = d.tchan
	}
	if d.nodes != nil {
		h.Disk = d.nodes.DiskOf
	}
	if t := d.teller(); t != nil {
		h.Turns = taskwrites.RunTurns{Home: d.cfg.Home, Tell: t}
	}
	if env.Observer != nil {
		h.Live = env.Observer.LiveSessions
	}
	return h
}

// loginMoved says account's web login moved (accountChanged), and has its person's seats follow it.
func (d *Daemon) loginMoved(account string, login weblogin.Login) {
	if login.State == weblogin.Done && login.Machine == "" {
		select {
		case d.looks.stale <- struct{}{}:
		default:
		}
	}
	d.endLoginAction(account, login)
	d.accountChanged(account, login)
	d.seatsFollow(account)
}

// endLoginAction closes the action a login of account is kept as when the login ended, with why it failed as the person reads it, before
// the accounts topic says the account changed so the row it sends holds how the login ended.
func (d *Daemon) endLoginAction(account string, login weblogin.Login) {
	var state, said string
	switch login.State {
	case weblogin.Done:
		state, said = actions.Done, "Logged in."
	case weblogin.Failed:
		state, said = actions.Failed, cmp.Or(login.Reason, "The login failed.")
	case weblogin.Cancelled:
		state, said = actions.Cancelled, "The login was cancelled."
	default:
		return
	}
	row, running, err := actions.RunningFor(d.db, actions.KindLogin, account)
	if id, named := row.Facts["login_id"].(string); named && id != login.ID {
		return // a late move of an earlier login: the one that runs now is not over
	}
	if err == nil && running {
		_, err = actions.End(d.db, row.ID, state, said, time.Now().Unix())
	}
	if err != nil {
		d.cfg.Log("  login: how the login of %s ended was not kept: %v", account, err)
	}
}

// accountChanged says an account changed (its web login moved) on the accounts topic, as accounts.list shows the account with the login in
// the state the move made, not the one it has by now. Announcements arrive in any order; one numbered before the last published for the
// account is dropped, so the topic never says an earlier state after a later one.
func (d *Daemon) accountChanged(name string, login weblogin.Login) {
	d.acctMu.Lock()
	defer d.acctMu.Unlock()
	if login.Seq <= d.acctSeq[name] {
		return
	}
	env := d.readsEnv()
	env.Login = func(string) *weblogin.Login { return &login }
	acct, ok := env.Account(name)
	if !ok {
		return
	}
	if err := d.hub.AccountChanged(acct); err != nil {
		d.cfg.Log("  stream: account.changed %s: %v", name, err)
		return
	}
	if d.acctSeq == nil {
		d.acctSeq = map[string]uint64{}
	}
	d.acctSeq[name] = login.Seq
}

// seatsFollow has the stored views of the seats of account's person follow it (Config.AccountChanged).
func (d *Daemon) seatsFollow(account string) {
	if d.cfg.AccountChanged != nil {
		d.cfg.AccountChanged(account)
	}
}

// newLogins is the daemon's web logins, logging each end to the daemon's log.
func newLogins(cfg Config) *weblogin.Manager { return &weblogin.Manager{Home: cfg.Home, Log: cfg.Log} }

// accountAdded says an account was added on the accounts topic, as accounts.list shows it: registered, not logged in.
func (d *Daemon) accountAdded(name string) {
	defer d.seatsFollow(name)
	d.accountRowChanged(name)
}

// accountRowChanged says on the accounts topic that account's row changed, as accounts.list shows it, with no login.
func (d *Daemon) accountRowChanged(name string) {
	env := d.readsEnv()
	env.Login = nil
	acct, ok := env.Account(name)
	if !ok {
		return
	}
	if err := d.hub.AccountChanged(acct); err != nil {
		d.cfg.Log("  stream: account.changed %s: %v", name, err)
	}
}

// phoneDevice is whether the paired device id is a phone, by the kind it said it is when it paired.
func (d *Daemon) phoneDevice(id string) bool {
	ds, err := d.dev.Devices()
	if err != nil {
		d.cfg.Log("  device %s: its kind could not be read: %v", id, err)
		return false
	}
	for _, dev := range ds {
		if dev.ID == id {
			return isPhone(dev.Kind)
		}
	}
	return false
}

// githubChanged sends people.changed: a person's GitHub login moved, a connection came or went, so github.list reads anew, or a
// person's presence moved (presence.Tracker), which people.list says.
func (d *Daemon) githubChanged() {
	if _, err := d.hub.Append(stream.Entry{Topic: "people", Type: "people.changed", Data: map[string]any{}}); err != nil {
		d.cfg.Log("  stream: people.changed: %v", err)
	}
}

// endGitHubAction closes the action person's GitHub login is kept as once the login ended, with why it failed as the person reads it.
func (d *Daemon) endGitHubAction(person string) {
	l := d.ghLogins.Of(person)
	if l == nil {
		return
	}
	var state, said string
	switch l.State {
	case ghlogin.Done:
		state, said = actions.Done, "GitHub is connected."
	case ghlogin.Failed:
		state, said = actions.Failed, cmp.Or(l.Reason, "The GitHub login failed.")
	case ghlogin.Cancelled:
		state, said = actions.Cancelled, "The GitHub login was cancelled."
	default:
		return
	}
	if l.State != ghlogin.Done {
		node := cmp.Or(l.Machine, d.ghLogins.Self)
		row, err := githubconn.Get(d.db, person, node)
		if err == nil && row.Attempt == l.ID {
			_, err = githubconn.Apply(d.db, person, node, githubconn.Event{Kind: githubconn.Cancel, Attempt: l.ID})
		}
		if err != nil {
			d.cfg.Log("  github: login state for %s was not kept: %v", person, err)
		}
	}
	row, running, err := actions.RunningFor(d.db, actions.KindGitHub, person)
	if err == nil && running {
		_, err = actions.End(d.db, row.ID, state, said, time.Now().Unix())
	}
	if err != nil {
		d.cfg.Log("  github: how the login of %s ended was not kept: %v", person, err)
	}
}

// githubConnected forgets the pushes GitHub refused for person's agents on machine ("" for this one): they can push there now.
func (d *Daemon) githubConnected(person, machine string) {
	if machine == "" {
		machine = joined.NodeIDOf(d.cfg.Home)
	}
	agents, err := dbpkg.GitHubRefusedOn(d.db, machine)
	if err != nil {
		d.cfg.Log("  github: refusals on %s not read: %v", machine, err)
		return
	}
	for _, agent := range agents {
		key, err := paths.AgentKeyIn(d.db, agent)
		if err != nil {
			continue
		}
		if owner, err := addr.OwnerOf(d.db, key); err == nil && owner == person {
			if err := dbpkg.ClearGitHubRefusal(d.db, agent); err != nil {
				d.cfg.Log("  github: refusal of %s not cleared: %v", agent, err)
			}
		}
	}
}

// nodesChanged sends nodes.changed: node.status reads anew.
func (d *Daemon) nodesChanged() {
	if _, err := d.hub.Append(stream.Entry{Topic: "nodes", Type: "nodes.changed", Data: map[string]any{}}); err != nil {
		d.cfg.Log("  stream: nodes.changed: %v", err)
	}
}

// screenEnv is the one Env of hl screen: the grants it keeps for an agent's turn are told its end (hooks.Recorder.TurnEnded).
func (d *Daemon) screenEnv() *screen.Env {
	d.screenOnce.Do(func() {
		d.screenControl = &screen.Env{DB: d.db, Home: d.cfg.Home, Helper: &d.helper, Captured: func(agent, app, title string) { d.screens.Captured(agent, app, title) }, Ask: d.askCapture,
			Emit: func(topic, typ string, data map[string]any) error {
				_, err := d.hub.Append(stream.Entry{Topic: topic, Type: typ, Data: data})
				return err
			},
			Held:  func(agent string) string { return d.screens.HolderOf(agent, screenpipe.Window) },
			Acted: func(agent, act string, box map[string]any) { d.screens.Acted(agent, act, box) }}
	})
	return d.screenControl
}

// askCapture raises an agent's ask to capture an app's window as a prompt and waits for a person's answer.
func (d *Daemon) askCapture(ctx context.Context, agent, key string, a screen.Ask) (screen.Answer, bool, error) {
	dec, answered, err := d.prompts.AskCapture(ctx, agent, key, prompts.Capture{Kind: a.Kind, Bundle: a.Bundle, Name: a.Name, Why: a.Why, Keep: a.Keep})
	return screen.Answer{Allow: dec.Allow, Note: dec.Note}, answered, err
}

// writeRegistrars are the packages that register methods once the hooks are wired, one per line in alphabetical order of the package: a port
// adds its line at its own place, so two ports do not edit the same spot and git merges them.
func (d *Daemon) writeRegistrars() []func(*rpc.Server) {
	return []func(*rpc.Server){
		func(s *rpc.Server) {
			access.Register(s, d.cfg.Home, func(topic, typ string, data map[string]any) error {
				_, err := d.hub.Append(stream.Entry{Topic: topic, Type: typ, Data: data})
				return err
			})
		},
		func(s *rpc.Server) {
			adminwrites.Register(s, d.adminEnv())
		},
		func(s *rpc.Server) {
			store := attachments.New(d.cfg.Home)
			store.Log = d.cfg.Log
			if d.tchan != nil {
				store.Drop = d.tchan.Drop
			}
			attachments.Register(s, store, func(topic, typ string, data map[string]any) error {
				_, err := d.hub.Append(stream.Entry{Topic: topic, Type: typ, Data: data})
				return err
			})
		},
		func(s *rpc.Server) {
			var runs chatwrites.Runner
			if d.tchan != nil {
				runs = d.tchan
			}
			chatwrites.Register(s, d.env(), d.teller(), runs, func(c *rpc.Conn, agent string) { d.screens.Spoke(agent, c.Caller.Key, screenpipe.HolderName(c)) }, d.prompts)
		},
		func(s *rpc.Server) { filerw.Register(s, d.files) },
		func(s *rpc.Server) { d.hooks.Register(s) },
		func(s *rpc.Server) { pausewrites.Register(s, nil, d.pauseChanged) },
		func(s *rpc.Server) { d.screenEnv().Register(s) },
		func(s *rpc.Server) { landok.Register(s, d.db, d.cfg.Home) },
		func(s *rpc.Server) { d.screens.Register(s) },
		func(s *rpc.Server) { d.webtabs.Register(s) },
		func(s *rpc.Server) {
			proposals := d.proposalEnv()
			proposalwrites.Register(s, proposals)
			office.Register(s, d.cfg.Home, proposals.AskToHang)
		},
		func(s *rpc.Server) { prompts.Register(s, d.prompts) },
		func(s *rpc.Server) {
			founder := &reads.Env{DB: d.db, Home: d.cfg.Home, LoginNeedFor: d.cfg.LoginNeedFor, OfflineDevices: d.offlineDevices}
			prefs.Register(s, d.cfg.Home, founder.Waiting)
			prefs.RegisterDismiss(s, func(person string) prefs.Warnings { return founder.For(person) })
			groups.Register(s)
		},
		func(s *rpc.Server) {
			if d.cfg.Session != nil {
				env := d.cfg.Session()
				env.Emit = d.operationEvent
				env.RestartExcludedTasks = func(person string) (map[int64]bool, error) {
					view := &reads.Env{DB: d.db, Home: d.cfg.Home, Person: person, LoginNeedFor: d.cfg.LoginNeedFor, OfflineDevices: d.offlineDevices}
					return view.OfflineHeldForRequests()
				}
				if env.CancelWorkspaceMove != nil {
					d.cancels.Add(actions.KindMove, env.CancelMoveAction)
				}
				if env.CancelTaskMove != nil {
					d.cancels.Add(actions.KindTaskMove, env.CancelMoveActionOf)
					d.cancels.Add(actions.KindAgentDeviceMove, env.CancelMoveActionOf)
				}
				typing := d.typing()
				env.InterruptTerminal, env.Term = typing.PressEsc, typing.Term // Term: tells a Chat session by it
				env.ReadChat, env.ChatsRefusal = d.readChat, d.chatsRefusal
				sessionrpc.Register(s, env)
			}
		},
		func(s *rpc.Server) {
			if d.holds != nil {
				sessionrpc.RegisterTyping(s, d.typing())
			}
		},
		func(s *rpc.Server) {
			taskwrites.Register(s, d.cfg.Home, d.teller(), chatwrites.DecideCard(d.env(), d.teller()), pages(func(agent string) bool { return d.screens.PageOpen(agent) }), d.cfg.BringFinish)
			taskwrites.RegisterLessons(s)
			taskwrites.RegisterAgentContext(s, d.cfg.Home)
			deskrpc.Register(s)
		},
		func(s *rpc.Server) { termchan.Register(s, d.tchan) },
		func(s *rpc.Server) { actioncancel.Register(s, d.db, &d.cancels) },
	}
}

// typing is the env of input.take and release and the session typing methods: who holds each terminal, and the host to type at.
func (d *Daemon) typing() *sessionrpc.Env {
	screens := team.ScreenFor(d.cfg.Home, d.db, claudecode.ScreenFor)
	t := term.New(&term.Machines{Local: agenthost.Dynamic(d.cfg.Home), Remote: d.nodes.Terminals()}, screens)
	if d.cfg.Terminal != nil {
		t = term.New(d.cfg.Terminal, screens)
	}
	t.Chat = chatterm.New(d.cfg.Home, t, d.cfg.ChatPort, func(h string) string { a, _ := dbpkg.AgentOfTerminal(d.db, h); return a }, nil)
	env := &sessionrpc.Env{DB: d.db, Home: d.cfg.Home, Holds: d.holds, Term: t, Marker: d.tchan.Marker,
		Wall: func(agent string) string { why, _ := d.env().WallReason(d.db, agent, nil); return why }}
	env.Transcript = func(agent string) string {
		row, err := dbpkg.GetAgentState(d.db, agent)
		if err != nil || row == nil {
			return ""
		}
		session := row.ResumeSession.String
		if session == "" {
			session, _ = dbpkg.LiveChatSession(d.db, agent)
		}
		return (&handoff.Env{Home: d.cfg.Home}).FindTranscript(session, row.Account.String)
	}
	if d.cfg.Turns != nil {
		t.Turns = d.cfg.Turns
		env.Turns = d.cfg.Turns
		env.Running = func(agent string) []sessionrpc.RunningJob {
			var out []sessionrpc.RunningJob
			for _, j := range d.cfg.Turns.Running(agent) {
				out = append(out, sessionrpc.RunningJob{ID: j.ID, Type: j.Type, Name: j.Name})
			}
			return out
		}
	}
	return env
}

// operationEvent sends an operation's progress to the operations topic.
func (d *Daemon) operationEvent(topic, typ string, data any, agent string) {
	if _, err := d.hub.Append(stream.Entry{Topic: topic, Type: typ, Data: data, Agent: agent}); err != nil {
		d.cfg.Log("  stream: %s: %v", typ, err)
	}
}

// readsEnv is the env of the reads every server serves, and of the status the daemon tells the status topic.
func (d *Daemon) readsEnv() reads.Env {
	renv := reads.Env{RelayPages: d.relayPagesAvailable, DB: d.db, Home: d.cfg.Home, Started: d.started, Sha: version.Sha, Schema: store.LatestVersion(), Delivery: d.cfg.Delivery,
		Context: d.cfg.Context, Claude: d.cfg.Claude, HealthClock: d.hclock, KeepAwake: d.cfg.KeepAwake, Headless: d.headless,
		Views: &d.views, Weeks: &d.weeks, LoginObservations: &d.loginObservations, Tools: d.cfg.Tools, LoginNeedFor: d.cfg.LoginNeedFor, OfflineDevices: d.offlineDevices}
	if d.settled != nil {
		renv.Settled = d.settled.State
	}
	if d.presence != nil {
		renv.Presence = d.presence.Here
	}
	if d.nodes != nil {
		renv.AgentAway = d.nodes.AwayWords
		renv.AgentAwaySince = d.agentAwaySince
		renv.Node = d.nodeFacts
		renv.NodeLoggedIn = d.nodes.LoggedIn
		renv.NodeNewest = d.newestVersion
		renv.NodeUnshared = d.unsharedOn
	}
	if d.nodes != nil && d.nodes.Copy != nil {
		renv.NodeCopy = d.nodes.CopyOf
	}
	if d.placer != nil {
		renv.NodeBlockers = d.blockersOn
		renv.AgentMachine = d.placer.Machine
	}
	if d.load != nil {
		renv.Resources = d.load.Resources
		renv.Load, renv.LoadSeries = d.load.View, d.load.Series
	}
	if d.logins != nil {
		renv.Login = d.logins.Of
	}
	if d.tchan != nil {
		renv.Installs = d.tchan.Installs
	}
	return renv
}

// newServer is a connection server on one transport, with the methods this daemon serves.
func (d *Daemon) newServer(transport string) *rpc.Server {
	s := rpc.NewServer(d.cfg.Auth, version.Sha, store.LatestVersion(), transport, d.cfg.Log)
	if transport == "local" {
		s.Register("daemon.login_path", rpc.Method{Handler: loginpath.Handler(func() { d.lookAgain(); d.statusChanged() })})
	}
	if transport == "local" && testAccountFault != nil {
		testAccountFault(s, d.cfg.Home)
		testLoginFolder(s, d.db)
	}
	s.DB = d.db
	s.Names = d.db
	s.Founder = func() string { return founderOf(d.cfg.Home) }
	s.SessionGate = d.sessionSeat
	s.Event = func(ts int64, agent, kind, payload string) error {
		_, err := dbpkg.AddEventJSON(d.db, ts, agent, "", kind, payload)
		return err
	}
	s.Tally = &d.tally
	s.Note = func(agent, kind string, argv []string, chain string) {
		_, _ = dbpkg.AddEvent(d.db, agent, kind, dbpkg.KV{K: "argv", V: argv}, dbpkg.KV{K: "chain", V: chain})
	}
	if d.hooks != nil {
		for _, register := range d.writeRegistrars() {
			register(s)
		}
	}
	if transport == "network" {
		s.Net = d.dev
		s.Wrap("hello", d.linkRunner)
	}
	if d.presence != nil {
		s.Wrap("hello", d.presence.Hello)
		d.presence.Register(s)
	}
	s.Register("node.handover", rpc.Method{Waits: true, Handler: d.handover}) // a runner's link, or another master's ask: refused elsewhere
	s.Register("node.took_over", rpc.Method{Handler: d.tookOver})
	s.Register("node.handover_failed", rpc.Method{Handler: d.handoverRefused})
	s.Register("node.sessions.stop", rpc.Method{Handler: d.stopSessions})
	d.registerRunning(s)
	s.Register("device.share_asks", rpc.Method{Handler: d.shareAsks, Read: true})
	s.Register("device.share_decide", rpc.Method{Handler: d.decideShare})
	s.Register("node.unshared_preview", rpc.Method{Handler: d.unsharedPreview, Read: true})
	s.Register("node.own_tasks_preview", rpc.Method{Handler: d.ownTasksPreview, Read: true})
	chatsEnv := d.chatsEnv()
	for _, name := range chats.Methods {
		s.Register(name, rpc.Method{Handler: chatsEnv.Handler(name), Read: true})
	}
	s.Register("work.committed", rpc.Method{Handler: d.workCommitted})
	s.Register("traffic.get", rpc.Method{Handler: traffic.Handler(d.db, time.Now), Read: true})
	s.Gate = &d.master.writes
	s.DeclareCapabilities(func() map[string]any {
		machines, err := reads.Machines(d.db)
		if err != nil {
			d.cfg.Log("hello: the machines could not be counted: %v", err)
		}
		return map[string]any{"master": map[string]any{"node": d.nodes.Self, "number": d.number()},
			"cluster": map[string]any{"name": settingsreg.ClusterName(d.db), "machines": machines}}
	})
	nodes.Register(s, func() *rpc.Server { return d.local }, d.nodes)
	devices.Register(s, d.dev, d.hub.Emit)
	d.app.register(s)
	d.people = &peoplewrites.Env{DB: d.db, Dev: d.dev, Kept: protected.New(d.cfg.Home), Invite: d.invitePerson,
		Leave: d.personLeaves, Log: d.cfg.Log, LogOut: d.personLogsOut}
	peoplewrites.Register(s, d.people)
	d.registerJoin(s)
	d.registerDeviceAsks(s)
	stream.Register(s, d.hub)
	s.DeclareCapabilities(func() map[string]any { return map[string]any{"patches": true} })
	reads.Register(s, d.readsEnv())
	s.Register("requests.seen_all", rpc.Method{Handler: d.seenEndedRequests})
	leases.Register(s, d.leases)
	runs.Register(s, d.runs, d.leases.View)
	schedules.Register(s, d.cfg.Home)
	s.Register("connection.addresses", rpc.Method{Handler: d.connectionAddresses, Read: true})
	s.SameNetworkOnly = d.sameNetworkOnly
	d.registerSignIn(s)
	stream.StampCursor(s, d.hub.Log)
	return s
}

func (d *Daemon) ingestSpool() {
	if _, err := d.hooks.Ingest(); err != nil {
		d.cfg.Log("  spool: %v", err)
	}
	if err := d.hooks.NoteFailedTurns(); err != nil {
		d.cfg.Log("  failed turns: %v", err)
	}
}

// spoolLoop reads the hook spool every SpoolEvery.
func (d *Daemon) spoolLoop() {
	defer d.wg.Done()
	t := time.NewTicker(hooks.SpoolEvery)
	defer t.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
			d.ingestSpool()
		}
	}
}

// listenUnix binds the socket, 0600, replacing a stale file but never one a live daemon answers on.
func listenUnix(file string) (net.Listener, error) {
	if c, err := net.DialTimeout("unix", file, time.Second); err == nil {
		c.Close()
		return nil, fmt.Errorf("a daemon already answers on %s", file)
	}
	os.Remove(file)
	return peer.ListenPrivate(file)
}

func (d *Daemon) track(c net.Conn) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closing {
		return false
	}
	d.conns[c] = struct{}{}
	d.wg.Add(1)
	return true
}

func (d *Daemon) untrack(c net.Conn) {
	d.mu.Lock()
	delete(d.conns, c)
	d.mu.Unlock()
	c.Close()
	d.wg.Done()
}

func (d *Daemon) acceptLocal(srv *rpc.Server) {
	defer d.wg.Done()
	for {
		c, err := d.ln.Accept()
		if err != nil {
			if !errors.Is(err, net.ErrClosed) {
				d.cfg.Log("accept: %v", err)
			}
			return
		}
		if !d.track(c) {
			c.Close()
			return
		}
		go func() {
			defer d.untrack(c)
			srv.Serve(rpc.NewLineTransport(c), peer.PID(c))
		}()
	}
}

// ServeFile serves one connection that already exists, a unix stream socket made by the caller (a socketpair):
// for a run where no socket can be bound. The caller on it is told apart as on the local socket.
func (d *Daemon) ServeFile(f *os.File) error {
	c, err := net.FileConn(f)
	f.Close()
	if err != nil {
		return err
	}
	if !d.track(c) {
		c.Close()
		return errors.New("daemon is closing")
	}
	go func() {
		defer d.untrack(c)
		d.local.Serve(rpc.NewLineTransport(&inherited{Conn: c}), peer.PID(c))
	}()
	return nil
}

// ServeNetFile serves one connection that already exists as a network connection: past TLS and the pinned
// fingerprint, so the gate and the device roles apply. It is how the contract's network fixtures reach a daemon where
// no socket can be bound.
func (d *Daemon) ServeNetFile(f *os.File) error {
	c, err := net.FileConn(f)
	f.Close()
	if err != nil {
		return err
	}
	if d.net == nil || !d.track(c) {
		c.Close()
		return errors.New("no network listener")
	}
	go func() {
		defer d.untrack(c)
		d.net.rs.ServeNet(rpc.NewLineTransport(&inherited{Conn: c}), "", "", func() { c.Close() }) // no door: any code redeems
	}()
	return nil
}

// inherited is a connection the parent opened before it was needed: the pre-hello limit starts at its first byte,
// not when the daemon began serving it, so a run that keeps spare connections for later fixtures does not lose them.
type inherited struct {
	net.Conn
	spoke bool
}

func (c *inherited) Read(b []byte) (int, error) {
	n, err := c.Conn.Read(b)
	c.spoke = c.spoke || n > 0
	return n, err
}

func (c *inherited) SetReadDeadline(t time.Time) error {
	if !c.spoke {
		return nil
	}
	return c.Conn.SetReadDeadline(t)
}

// Close stops listening, drops every connection, waits for their goroutines and gives up the lock and the database.
// It is safe to call twice: a second call waits for the first to finish.
func (d *Daemon) Close() { d.closeOnce.Do(d.close) }

func (d *Daemon) close() {
	d.stopPause()
	if d.logins != nil { // first, while the links its logins on other machines are cancelled over are still up
		d.logins.Close()
	}
	if d.ghLogins != nil {
		d.ghLogins.Close()
	}
	d.mu.Lock()
	if !d.closing && d.stop != nil {
		close(d.stop)
	}
	d.closing = true
	for c := range d.conns {
		c.Close()
	}
	d.mu.Unlock()
	if d.ln != nil {
		d.ln.Close()
		os.Remove(d.cfg.SocketFile)
	}
	if d.net != nil {
		d.net.close()
	}
	d.pages.stopAll()
	d.helper.Close()
	d.wg.Wait()
	if d.envMade != nil {
		d.envMade.Wait()
	}
	if d.cfg.BeforeClose != nil {
		d.cfg.BeforeClose()
	}
	if d.unplace != nil {
		d.unplace()
	}
	if d.db != nil {
		if err := d.traffic.Flush(d.db); err != nil {
			d.cfg.Log("the traffic counted could not be written: %v", err)
		}
		if d.lent != nil {
			d.lent()
		}
		d.db.Close()
	}
	d.stopCopy()
	d.serving.Release()
	if d.single != nil { // last: another daemon on this home may start its own copy only once this one's has stopped
		d.single.Release()
	}
}

// stopCopy stops the board's copy, after the board's own connections have closed (Litestream's handle on the file would drop their
// locks), with its last changes written.
func (d *Daemon) stopCopy() {
	if d.copier != nil {
		if err := d.copier.Stop(); err != nil {
			d.cfg.Log("  board copy: %v", err)
		}
		d.copier = nil
	}
	if err := d.stores.Stop(); err != nil {
		d.cfg.Log("  person store copies: %v", err)
	}
}

// agentAway is why agent's work waits on a machine (nodes.Registry.AwayWords), "" with no runners.
func (d *Daemon) agentAway(agent string) string {
	if d.nodes == nil {
		return ""
	}
	return d.nodes.AwayWords(agent)
}

func (d *Daemon) agentAwaySince(agent string) (string, int64) {
	if d.nodes == nil {
		return "", 0
	}
	machine, since := d.nodes.Away(agent)
	if machine == "" {
		return "", 0
	}
	if since.IsZero() {
		return machine, 0
	}
	return machine, since.Unix()
}

// paneRuns is what the terminal host says of the windows that run commands (watcher.Chat.Panes); nil when it cannot say.
func (d *Daemon) paneRuns() (map[string]term.PaneRun, func(handle string) bool) {
	if d.tchan == nil {
		return nil, nil
	}
	return d.tchan.RunsAnswered()
}

// runChanged tells the bytes attaches of a run's window that its run started or ended (watcher.Chat.RunChanged).
func (d *Daemon) runChanged(handle string) {
	if d.tchan != nil {
		d.tchan.RunChanged(handle)
	}
}

// paneTail is the last rows of a terminal as the host keeps them (watcher.Chat.Tail); nil when it cannot say.
func (d *Daemon) paneTail(handle string, rows int) []string {
	if d.tchan == nil {
		return nil
	}
	return d.tchan.Tail(handle, rows)
}

// nodeOfDevice is the node a device joined as; sql.ErrNoRows when it joined as none.
func (d *Daemon) nodeOfDevice(device string) (string, error) {
	var node string
	err := d.db.QueryRowContext(context.Background(), "SELECT id FROM nodes WHERE device = ?", device).Scan(&node)
	return node, err
}

// ensureOwner is the first start's owner.
func ensureOwner(db *sql.DB, ownerName func() string) error {
	_, err := actor.EnsureOwner(db, ownerName)
	return err
}

// keepOwnNode writes this machine's row in nodes at start, under its node id (made the first time).
func keepOwnNode(db *sql.DB, home string) error {
	id, err := dbpkg.NodeID(home, db)
	if err != nil {
		return fmt.Errorf("node id: %w", err)
	}
	return dbpkg.KeepOwnNode(db, id, time.Now().Unix())
}

// linkRunner is hello on the network door: a joined machine's device (one with a node) whose hello names runner.Client is that
// runner's link. Any other connection with its token (an app on that machine) is not.
func (d *Daemon) linkRunner(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		res, err := next(c, p)
		id, _ := c.Caller.Info["device"].(string)
		if err != nil || id == "" || d.dev == nil || p["client"] != runner.Client {
			return res, err
		}
		ds, derr := d.dev.Devices()
		if derr != nil {
			d.cfg.Log("  device %s: not linked as a runner: %v", id, derr)
			return res, nil
		}
		for _, dev := range ds {
			if dev.ID == id && dev.Node != "" {
				d.nodes.Link(dev.Node, c)
				if hello, ok := res.(map[string]any); ok {
					hello[runner.ForwardCancelCapability] = true
				}
			}
		}
		return res, nil
	}
}

// boardID is this board's own id (meta board_id), made the first time: the board's copy names it, so a board made anew is not copied
// on top of another's.
func boardID(db *sql.DB) (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	if err := dbpkg.SetMetaIfNone(db, "board_id", hex.EncodeToString(b)); err != nil {
		return "", err
	}
	var id string
	return id, db.QueryRow("SELECT value FROM meta WHERE name = 'board_id'").Scan(&id)
}
