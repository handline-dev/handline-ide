// Package nodes is the master's side of its runners (docs/several-machines.md): the live link of each runner, which the runner
// dials and keeps open, the calls the master drives a runner with over it, and node.forward, by which a runner's agents reach the master.
package nodes

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/nodesessions"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/macask"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
)

// CallWait is how long the master waits for a runner's answer; ReadWait for a read the tick and the waits on a screen make many
// times over.
const (
	CallWait = 60 * time.Second
	ReadWait = 5 * time.Second
)

// Registry is the runners linked to this master now, by node id. Home is the master's; Launch builds a launch a runner's hl launch asks
// for (nil starts none).
type Registry struct {
	SessionPrepared func(agent string)
	afterBeatKeep   func(*rpc.Conn)
	roots           rootsCache // the folders of workspaces on runners, as Where reads them
	DB              *sql.DB
	Home            string
	Launch          LaunchFunc
	Log             func(format string, a ...any)
	// Door, when set, is this master's doors now (host:port each) and the fingerprint they present: every address another machine can
	// dial it at, which a runner keeps in place of the list it has.
	Door func() (addrs []string, fingerprint string)
	// RelayKeys, when set, is the cached list of owner-machine relay keys.
	RelayKeys func() []string
	// HoldMemory serializes the runner's memory exchange with maintenance on the master.
	HoldMemory func(agent string) (func(), error)
	// Turns, when set, holds the turn of each agent whose session is on a runner, as that runner's tracker tells it (node.turn); the
	// turns of a runner's agents are forgotten when its link ends.
	Turns *turns.Tracker
	// StopLocal, when set, ends agent's session on the master's own machine (agent as agent_state keeps it): false and why when it
	// does not stop. Unset, a session here cannot be taken back (StopUnshared).
	StopLocal func(agent string) (bool, string)
	// Idle is told when a runner reports an idle turn.
	Idle func(agent string)
	// Transcript, when set, stores the chat transcript rows a runner read from one of its sessions' transcripts (node.transcript).
	Transcript func(agent string, at int64, rows []transcript.Row)
	// Tokens, when set, counts the calls runner node read from one of its accounts' transcripts (node.tokens), as usage.Call in JSON.
	Tokens func(node, account string, calls json.RawMessage) error
	// MacAsk, when set, keeps a row of the macOS permission windows a runner's command raised (node.macos_ask).
	MacAsk func(node string, row macask.Row) error
	// Copy, when set, is the board's copy the owner's runners mirror (node.copy.pull).
	Copy *Copy
	// AccountFor, when set, is the board's account for a runner's account folder, "" for none (team.Accounts.OfMachine). A runner's
	// account folder is that account, its usage counted and its sessions chosen as it. Unset, a folder is the account of its name.
	AccountFor func(f team.MachineFolder) (string, error)
	// Reading, when set, is told each board account's reading a runner's heartbeat carries: the newest of every machine's stands.
	Reading func(account string, r runner.BeatReading, arrived time.Time)
	// LoginMoved, when set, is told each board account a runner's heartbeat names logged in there that its last one did not, or the reverse.
	LoginMoved func(account string)
	// Polled, when set, is whether the master's own poller reads the board account's usage: no runner is asked to read it too, but one
	// whose limits each machine keeps its own figures of (meterFolders).
	Polled func(account string) bool
	// AskedAt, when set, is when a person asked the board account's usage read now (usagepoll.AskRead), 0 for no ask: the runner that
	// reads it is told with its heartbeat's answer.
	AskedAt    func(account string) int64
	dropping   map[string]bool // node/person of each removed person's GitHub drop under way (dropRemoved)
	dropErrors map[string]string
	// GitHubChanged, when set, is told a runner's heartbeat named other GitHub connections than its last.
	GitHubChanged func()
	// GitHubConnected hears a new connection after its ordered report commits.
	GitHubConnected func(person, node string)
	GitHubDropLocal func(person string, through int64) error
	// CopiesChanged, when set, is told a runner that cannot be pulled from (PullReach) reported other commits than in its last heartbeat.
	CopiesChanged func()
	// HandoffClosed forgets cached branch brings for a task a runner was told is closed.
	HandoffClosed func(task int64)
	handoffExport sync.Mutex // one handoff bundle piece at a time while its temporary ref exists
	// PressAsked hears that node was asked to update for a press on another of its person's machines (CarryPress); nil for none.
	PressAsked func(node string)
	// TakeOverFailed hears that node did not take over as the main computer, at at and why, as its heartbeat says; nil for none.
	TakeOverFailed func(node, why string, at int64)
	// ShownPorts is the ports open in a web tab (webtab.Tabs.ShownPorts), told to each runner so its cleaner keeps those servers; nil
	// or not known tells nothing.
	ShownPorts func() ([]int, bool)
	// AppReported, when set, is told each update-capable app report as the registry keeps its runner's heartbeat, with mu held.
	AppReported func(node, version string, update *runner.AppUpdating)
	// Own, when set, is the master's own heartbeat, made when asked (Heard) and never among the runners' kept ones. It is asked with no
	// lock of the registry held.
	Own func() runner.Beat
	// OwnLoad, when set, is Own's load and sessions alone, which runs no program: placement asks it under its lock. nil reads Own.
	OwnLoad func() runner.Beat
	// Self is the master's own node id; Version the master's Handline version, which a runner's must be to take work ("" takes any).
	Self, Version string
	// Build, when set, is the master's own build, which a runner of its platform on another version is offered (node.build.read).
	Build *Build
	// UpdateWait is how long an Update waits for the heartbeat answer that hands it over (UpdateNode); 0 is DefaultUpdateWait.
	UpdateWait time.Duration
	// Placer, when set, says whether each session can open on its workspace's machine (package placement).
	Placer interface {
		Where(agent string) (node string, held hold.Reason)
		Held(agent string) hold.List
		Placed(agent string, ok bool)
		Next(agent string) string
	}
	// StartsOn, when set, is whether agent has an account it may start on that is logged in on node: the launch's own answer, which
	// placement and a wake read too. node is "" for this machine. With none, off is what keeps the one nearest to it from starting.
	StartsOn func(agent, node string) (ok bool, off team.AccountOff)
	// OwnLogins, when set, is whether each account may start on this machine by its login, as last looked at with Own.
	OwnLogins func() map[string]bool
	// CLIVersions, when set, is told the version of each vendor's CLI a runner reports at each heartbeat.
	CLIVersions func(node string, versions map[string]string)
	// CLIFactsChanged is called after a heartbeat changes CLI capability or model availability.
	CLIFactsChanged func(node string)
	// VendorOf, when set, is the vendor of agent's tool, whose login it starts on; nil takes each as the default one's.
	VendorOf func(agent string) string
	// ShareOf, when set, is what a machine shares in force (settingsreg.ShareOf); nil shares none.
	ShareOf func(node string) (Share, error)
	// Devices, when set, keeps each machine's CPU per minute (Measured).
	Devices *procload.Devices
	// Gate, when set, lets in or refuses what a runner's link writes into the board (refused while the master hands over), and counts
	// it while it runs, so the handover's drain waits for it as for the servers' writes.
	Gate       *rpc.WriteGate
	local      func() *rpc.Server // set once by Register, before any link (so read without the lock): where an agent's name is read as its key
	mu         sync.Mutex
	links      map[string]*rpc.Conn
	turnViews  map[string]runnerTurnView
	homes      map[*rpc.Conn]string   // each link's runner's home, once asked
	shared     map[*rpc.Conn]bool     // the links WatchShared has sent the shared items on
	sending    map[string]*sync.Mutex // by node: one send of files at a time, so the pieces of two never mix
	streams    map[string]*stream     // by id
	next       int
	beats      map[string]heard             // each runner's newest heartbeat since this master started
	busy       map[string]*procload.Hour    // each machine's busy share over the last hour (Measured)
	forwarding map[string]map[*forward]bool // by agent, the calls runners forwarded for it that are running (Fence)
	fenced     map[string]bool              // the agents Fence holds
	// FenceWait is how long Fence waits for forwarded calls to end; zero is fenceWait.
	FenceWait time.Duration
	opening   map[string]map[string]openClaim // by node, the agents whose session Open is opening there now, and the claim each opens under
	updates   map[string]bool                 // the nodes whose Update was asked (AskUpdate), until one runs the master's build
	appAsks   map[string]string               // the master's release each node's Update asked its app to install, until it runs it or its app is closed
	handed    map[string][]chan struct{}      // by node, the Updates waiting for a heartbeat answer to hand them over
	rescues   map[string][]Rescue             // the work of taken-back sessions each machine still holds, as its last heartbeat said (by node); under mu
	updMu     sync.Mutex                      // a heartbeat's update answer, or an Update's timeout, one at a time; taken before mu
	started   time.Time
	leftMu    sync.Mutex                       // one login left by a removed account is logged out at a time; taken before mu
	leftAt    map[string]time.Time             // by node, when the logins left there were last tried (logOutLeft)
	logins    map[string]bool                  // node + "/" + account folder, for each login Logins.Start began on a runner since this master started
	lost      map[string]time.Time             // by node, when its link last ended
	mute      map[string]time.Time             // by node, the heartbeat after which it left its terminals unanswered: read from the board until the next
	clock     atomic.Pointer[func() time.Time] // the time heartbeats are judged by (SetClock); unset is time.Now

	refOnce sync.Once
	refRE   *regexp.Regexp // a path under the attachments folder
}

type runnerTurnView struct {
	node string
	link *rpc.Conn
	view turns.View
}

// stream is one stream a runner sends on its link (Stream).
type stream struct {
	c     *rpc.Conn
	on    func(map[string]any)
	ended func()
}

// SetClock sets the time heartbeats are judged by; a test may set it while the registry is serving.
func (r *Registry) SetClock(f func() time.Time) { r.clock.Store(&f) }

// Now is the time heartbeats are judged by.
func (r *Registry) Now() time.Time {
	if f := r.clock.Load(); f != nil {
		return (*f)()
	}
	return time.Now()
}

func New(db *sql.DB, home string) *Registry {
	return &Registry{DB: db, Home: home, links: map[string]*rpc.Conn{}, homes: map[*rpc.Conn]string{}, shared: map[*rpc.Conn]bool{}, sending: map[string]*sync.Mutex{}, streams: map[string]*stream{},
		beats: map[string]heard{}, busy: map[string]*procload.Hour{}, mute: map[string]time.Time{}, lost: map[string]time.Time{}, updates: map[string]bool{}, appAsks: map[string]string{}, handed: map[string][]chan struct{}{}, opening: map[string]map[string]openClaim{}, forwarding: map[string]map[*forward]bool{}, fenced: map[string]bool{}, started: time.Now(), logins: map[string]bool{}, leftAt: map[string]time.Time{}}
}

// Link keeps c as node's link, in place of any before it, until c ends, which ends every stream on it.
func (r *Registry) Link(node string, c *rpc.Conn) {
	r.mu.Lock()
	r.links[node] = c
	var cleared []string
	for agent, view := range r.turnViews {
		if view.node == node {
			delete(r.turnViews, agent)
			if r.Turns != nil {
				r.Turns.SetViewQuiet(agent, turns.View{})
				cleared = append(cleared, agent)
			}
		}
	}
	h := r.beats[node]
	h.at = r.Now() // its hello is heard from it; its version and schema step are what its next heartbeat says
	h.beat.Version, h.beat.Schema = "", 0
	r.beats[node] = h
	r.mu.Unlock()
	for _, agent := range cleared {
		r.Turns.Refresh(agent)
	}
	c.OnNotice(func(method string, p map[string]any) {
		if method == rpc.CancelCallNotice {
			id, _ := p["id"].(string)
			c.CancelCall(id)
			return
		}
		id, _ := p["stream"].(string)
		r.mu.Lock()
		s := r.streams[id]
		r.mu.Unlock()
		if method == "runner.output" && s != nil && s.c == c {
			s.on(p)
		}
	})
	c.OnClose(func() {
		r.mu.Lock()
		gone := r.links[node] == c
		var clearedTurns []string
		if gone {
			delete(r.links, node)
			for agent, view := range r.turnViews {
				if view.node == node {
					delete(r.turnViews, agent)
					if r.Turns != nil {
						r.Turns.SetViewQuiet(agent, turns.View{})
						clearedTurns = append(clearedTurns, agent)
					}
				}
			}
			r.lost[node] = r.Now()
			if r.Copy != nil {
				r.Copy.set(node, nil) // its copy goes on only while it pulls
			}
		}
		delete(r.homes, c)
		delete(r.shared, c)
		var ended []func()
		for id, s := range r.streams {
			if s.c == c {
				delete(r.streams, id)
				ended = append(ended, s.ended)
			}
		}
		r.mu.Unlock()
		for _, agent := range clearedTurns {
			r.Turns.Refresh(agent)
		}
		for _, f := range ended {
			f()
		}
		if gone {
			r.log("nodes: the link of %s ended (%s): %s", node, c.Door, c.EndWhy())
			agents, err := r.agentsOn(node)
			if err != nil && r.Log != nil {
				r.Log("nodes: read the sessions of %s that closed: %v", node, err)
			}
			for _, a := range agents {
				r.forgetIfUnlinked(node, a)
			}
		}
	})
}

// CurrentTurn returns only a view sent on the runner's current link.
func (r *Registry) CurrentTurn(node, agent string) (turns.View, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	view, ok := r.turnViews[agent]
	if !ok || view.node != node || view.link == nil || r.links[node] != view.link {
		return turns.View{}, false
	}
	view.view.Background = append([]turns.Job(nil), view.view.Background...)
	if view.view.Doing != nil {
		doing := *view.view.Doing
		view.view.Doing = &doing
	}
	return view.view, true
}

// Prepared clears the view and fences the tracker before the new process can start.
func (r *Registry) Prepared(agent, launch string) {
	r.mu.Lock()
	delete(r.turnViews, agent)
	if r.Turns != nil {
		r.Turns.Prepared(agent, launch)
	}
	r.mu.Unlock()
	if r.SessionPrepared != nil {
		r.SessionPrepared(agent)
	}
}

// keepTurn answers whether the link is current and whether the view was accepted.
func (r *Registry) keepTurn(node, agent string, link *rpc.Conn, view turns.View, tagged bool) (bool, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.links[node] != link || link == nil {
		return false, false
	}
	if r.Turns != nil {
		if !r.Turns.AcceptViewQuiet(agent, view, tagged) {
			return true, false
		}
		view = r.Turns.ViewOf(agent)
	}
	if r.turnViews == nil {
		r.turnViews = make(map[string]runnerTurnView)
	}
	view.Background = append([]turns.Job(nil), view.Background...)
	if view.Doing != nil {
		doing := *view.Doing
		view.Doing = &doing
	}
	r.turnViews[agent] = runnerTurnView{node: node, link: link, view: view}
	return true, true
}

// IsLinked is whether the master holds a link to node now: a heartbeat alone is not one.
func (r *Registry) IsLinked(node string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.links[node]
	return ok
}

// Linked is the nodes linked now.
func (r *Registry) Linked() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.links))
	for node := range r.links {
		out = append(out, node)
	}
	return out
}

// sessionAgents is the agents of node_sessions rows, as the master opened them; query and args pick the rows. An error is no answer:
// a short list read after one would pass for the whole.
func (r *Registry) sessionAgents(query sqltext.SQL, args ...any) ([]string, error) {
	rs, err := r.DB.QueryContext(context.Background(), string(query), args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var a string
		if err := rs.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	if err := rs.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

// agentsOn is the agents whose sessions are on node.
func (r *Registry) agentsOn(node string) ([]string, error) {
	return r.sessionAgents("SELECT agent FROM node_sessions WHERE node = ?", node)
}

// SessionsOn is the agents whose sessions are on node: each as the master opened it, mapped to its key.
func (r *Registry) SessionsOn(node string) (map[string]string, error) {
	rs, err := r.DB.Query("SELECT agent FROM node_sessions WHERE node = ?", node)
	if err != nil {
		return nil, err
	}
	var on []string
	for rs.Next() {
		var a string
		if err := rs.Scan(&a); err != nil {
			rs.Close()
			return nil, err
		}
		on = append(on, a)
	}
	if err := errors.Join(rs.Err(), rs.Close()); err != nil {
		return nil, err
	}
	out := make(map[string]string, len(on))
	for _, a := range on {
		key := a
		if r.local != nil {
			key = r.local().AgentCaller(a).Key
		}
		out[a] = key
	}
	return out, nil
}

// Elsewhere is whether agent's session is on a runner. agent is its key; node_sessions keeps the agent as the master opened it, read
// as a key the way the master's server reads it. An error means it is not known: never read it as false.
func (r *Registry) Elsewhere(agent string) (bool, error) {
	on, err := r.sessionAgents("SELECT agent FROM node_sessions")
	if err != nil {
		return false, err
	}
	for _, a := range on {
		if a == agent || r.local != nil && r.local().AgentCaller(a).Key == agent {
			return true, nil
		}
	}
	return false, nil
}

// onNode is nil when agent's session is on node, the refusal otherwise. A session Open is opening there counts: its command runs and
// calls in before Open has written node_sessions.
func (r *Registry) onNode(agent, node string) error {
	r.mu.Lock()
	opening, opens := r.opening[node][agent]
	r.mu.Unlock()
	if opens { // only while the task is still the one it opens for, here: a task moved since leaves it to the session row, which is gone
		held, err := r.claimHolds(opening, node)
		if err != nil {
			return err
		}
		if held {
			return nil
		}
	}
	var on string
	if err := r.DB.QueryRow("SELECT node FROM node_sessions WHERE agent = ?", agent).Scan(&on); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if on != node {
		return rpc.Refused(addr.Ref(agent)+" has no session on this runner", "not_on_node", "")
	}
	return nil
}

// SessionOpening reports whether the runner has been asked to open an agent's terminal.
func (r *Registry) SessionOpening(agent string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, opening := range r.opening {
		if _, ok := opening[agent]; ok {
			return true
		}
	}
	return false
}

// Stream calls method on node with params and a new stream id, which the runner's runner.output notices for it name: each goes to on,
// on the link's loop and in order, from before the answer comes; ended runs once if the link ends first. stop ends the stream and
// tells the runner (runner.detach).
func (r *Registry) Stream(node, method string, params map[string]any, on func(map[string]any), ended func()) (reply map[string]any, id string, stop func(), err error) {
	r.mu.Lock()
	c := r.links[node]
	r.next++
	id = fmt.Sprintf("s%d", r.next)
	if c != nil {
		r.streams[id] = &stream{c: c, on: on, ended: ended}
	}
	r.mu.Unlock()
	if c == nil {
		return nil, "", nil, fmt.Errorf("node %s is not linked to this main computer", node)
	}
	stop = func() {
		r.mu.Lock()
		_, open := r.streams[id]
		delete(r.streams, id)
		r.mu.Unlock()
		if open {
			go c.Call("runner.detach", map[string]any{"stream": id}, CallWait)
		}
	}
	p := map[string]any{"stream": id}
	for k, v := range params {
		p[k] = v
	}
	reply, err = c.Call(method, p, CallWait)
	if err != nil {
		stop()
		return nil, "", nil, err
	}
	return reply, id, stop, nil
}

// Call calls method on node over its link.
func (r *Registry) Call(node, method string, params map[string]any) (map[string]any, error) {
	return r.callWithin(node, method, params, CallWait)
}

// CallWithin bounds an optional operation to the caller's remaining time.
func (r *Registry) CallWithin(node, method string, params map[string]any, wait time.Duration) (map[string]any, error) {
	if wait <= 0 {
		return nil, errors.New("the operation timed out")
	}
	return r.callWithin(node, method, params, wait)
}

// Quick is Call with ReadWait, for a read made every tick.
func (r *Registry) Quick(node, method string, params map[string]any) (map[string]any, error) {
	return r.callWithin(node, method, params, ReadWait)
}

func (r *Registry) callWithin(node, method string, params map[string]any, wait time.Duration) (map[string]any, error) {
	run, err := r.Runner(node)
	if err != nil {
		return nil, err
	}
	return run.c.Call(method, params, wait)
}

// NodeOf is the node whose link c is; "" for any other connection.
func (r *Registry) NodeOf(c *rpc.Conn) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for node, l := range r.links {
		if l == c {
			return node
		}
	}
	return ""
}

// Direct says whether node's link reaches this master over a direct door, not the relay.
func (r *Registry) Direct(node string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	l := r.links[node]
	return l != nil && l.Door != rpc.RelayDoor
}

// Relayed says whether node's link reaches this master over the relay; false with no link.
func (r *Registry) Relayed(node string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	l := r.links[node]
	return l != nil && l.Door == rpc.RelayDoor
}

// Runner is the master's hand on node: the calls that drive it. An error when node has no link now.
func (r *Registry) Runner(node string) (*Runner, error) {
	r.mu.Lock()
	c := r.links[node]
	r.mu.Unlock()
	if c == nil {
		return nil, fmt.Errorf("node %s is not linked to this main computer", node)
	}
	return &Runner{reg: r, node: node, c: c}, nil
}

// LinkOf stands for node's link: nil with none, else a value that differs for each link it has, so a changed value is a reconnect.
func (r *Registry) LinkOf(node string) any {
	r.mu.Lock()
	defer r.mu.Unlock()
	if c := r.links[node]; c != nil {
		return c
	}
	return nil
}

// What keeps a runner's commits from being copied here (PullWait), besides the marks of its network (runner.MarkCellular, MarkLowData).
const (
	PullOffline = "offline"
	PullRelay   = "relay"
)

// PullWait is what keeps node's commits from being copied here now, "" for nothing: it is offline, its link is the relay, or the limit
// on cellular data holds it (Held).
func (r *Registry) PullWait(node string) string {
	switch b, held := r.Held(node); {
	case r.LinkOf(node) == nil:
		return PullOffline
	case !r.Direct(node):
		return PullRelay
	case held:
		return b.Mark()
	}
	return ""
}

// PullReach is PullWait in a sentence's words, "" for nothing.
func (r *Registry) PullReach(node string) string {
	switch r.PullWait(node) {
	case PullOffline:
		return "it is offline"
	case PullRelay:
		return "it is reached over the relay"
	case runner.MarkLowData:
		return "it is in Low Data Mode"
	case runner.MarkCellular:
		return "it is on cellular data"
	}
	return ""
}

// Runner drives one runner over its link.
type Runner struct {
	reg  *Registry
	node string
	c    *rpc.Conn
}

// Open opens a terminal on the runner in folder, typing command at its shell, as agent's session, and keeps that the session is there.
func (r *Runner) Open(agent, folder, command string) (string, error) {
	if why := r.reg.Takes(r.node); !why.None() {
		return "", rpc.Refused(fmt.Sprintf("%s takes no new session: %s", r.reg.NodeName(r.node), why.Cause), "node", "")
	}
	claim, err := r.reg.claimOf(agent)
	if err != nil {
		return "", err
	}
	if held, err := r.reg.claimHolds(claim, r.node); err != nil || !held { // moved already: no terminal is opened for it
		if err != nil {
			return "", err
		}
		return "", rpc.Refused(fmt.Sprintf("%s moved to %s", addr.Ref(agent), r.reg.movedTo(claim)), "task_moved", "")
	}
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	session := hex.EncodeToString(random[:])
	if err := nodesessions.SetClaim(r.reg.DB, session, r.node, agent, claim.task, claim.claim); err != nil {
		return "", err
	}
	r.reg.mu.Lock()
	if r.reg.opening[r.node] == nil {
		r.reg.opening[r.node] = map[string]openClaim{}
	}
	r.reg.opening[r.node][agent] = claim // a heartbeat meanwhile names it before node_sessions does: it is not stopped
	r.reg.mu.Unlock()
	defer func() {
		r.reg.mu.Lock()
		delete(r.reg.opening[r.node], agent)
		r.reg.mu.Unlock()
	}()
	got, err := r.c.Call("runner.terminal.open", map[string]any{"agent": agent, "session": session, "folder": folder, "command": runner.LaunchForShell(command)}, CallWait)
	if err != nil {
		if clearErr := nodesessions.OpenEnded(r.reg.DB, agent, session, claim.task); clearErr != nil {
			return "", errors.Join(err, clearErr)
		}
		return "", err
	}
	handle, _ := got["handle"].(string)
	if handle == "" {
		return "", errors.Join(errors.New("the runner opened no terminal"), nodesessions.OpenEnded(r.reg.DB, agent, session, claim.task))
	}
	stop := func() { _, _ = r.c.Call("runner.stop", map[string]any{"agent": agent, "handle": handle}, CallWait) } // not kept, so not left open
	kept, err := r.reg.keepSession(agent, r.node, handle, session, claim)
	if err != nil {
		stop()
		return "", err
	}
	if !kept { // the task moved while this terminal opened: it is closed, and the row of its new machine is never touched
		stop()
		return "", rpc.Refused(fmt.Sprintf("%s moved to %s while its terminal opened here", addr.Ref(agent), r.reg.movedTo(claim)), "task_moved", "")
	}
	return handle, nil
}

// Keys types keys into the terminal, then Enter when enter.
func (r *Runner) Keys(handle, keys string, enter bool) error {
	const bracketedPaste = false
	return r.keys(handle, keys, enter, bracketedPaste)
}

func (r *Runner) keys(handle, keys string, enter, paste bool) error {
	if !paste {
		keys = runner.LaunchForShell(keys)
	}
	args := map[string]any{"handle": handle, "keys": keys, "enter": enter}
	if paste {
		args["paste"] = true
	}
	_, err := r.c.Call("runner.keys", args, CallWait)
	return err
}

// Screen is the bottom rows of the terminal's screen, with their SGR codes when styled.
func (r *Runner) Screen(handle string, rows int, styled bool) ([]string, error) {
	got, err := r.c.Call("runner.screen", map[string]any{"handle": handle, "rows": rows, "styled": styled}, ReadWait)
	if err != nil {
		return nil, err
	}
	var out []string
	list, _ := got["rows"].([]any)
	for _, v := range list {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out, nil
}

// Stop closes agent's session on the runner and forgets it.
func (r *Runner) Stop(agent string) error {
	var handle string
	if err := r.reg.DB.QueryRow("SELECT handle FROM node_sessions WHERE agent = ? AND node = ?", agent, r.node).Scan(&handle); err != nil {
		return fmt.Errorf("%s has no session on node %s: %w", agent, r.node, err)
	}
	var gone *rpc.Error
	if _, err := r.c.Call("runner.stop", map[string]any{"agent": agent, "handle": handle}, CallWait); err != nil &&
		!(errors.As(err, &gone) && gone.Code == "not_found") { // a session the runner no longer has is stopped
		return err
	}
	if _, err := r.reg.DB.Exec("DELETE FROM node_sessions WHERE agent = ? AND node = ?", agent, r.node); err != nil {
		return err
	}
	r.reg.forget(agent) // the runner's later word on it is refused (not_on_node): its last view would stay
	return nil
}

// forget drops what the runner's tracker last said of agent's turn.
func (r *Registry) forget(agent string) {
	if r.Turns != nil && r.local != nil {
		key := r.local().AgentCaller(agent).Key
		r.mu.Lock()
		delete(r.turnViews, key)
		r.Turns.SetViewQuiet(key, turns.View{})
		r.mu.Unlock()
		r.Turns.Refresh(key)
	}
}

func (r *Registry) forgetIfUnlinked(node, agent string) {
	if r.Turns == nil || r.local == nil {
		return
	}
	key := r.local().AgentCaller(agent).Key
	r.mu.Lock()
	if _, linked := r.links[node]; linked {
		r.mu.Unlock()
		return
	}
	if view, ok := r.turnViews[key]; ok && view.node != node {
		r.mu.Unlock()
		return
	}
	delete(r.turnViews, key)
	r.Turns.SetViewQuiet(key, turns.View{})
	r.mu.Unlock()
	r.Turns.Refresh(key)
}

// Terminals is the runners' terminals as term.Machines drives them, by node and the runner's own handle.
func (r *Registry) Terminals() term.Remote { return remote{r} }

type remote struct{ r *Registry }

// Nodes is the runners holding a session the master has not taken back, and every runner linked now, which may hold a person's shell or
// command window beside an agent.
func (m remote) Nodes() []string {
	seen := map[string]bool{}
	rs, err := m.r.DB.Query("SELECT DISTINCT node FROM node_sessions")
	if err == nil {
		for rs.Next() {
			var n string
			if rs.Scan(&n) == nil {
				seen[n] = true
			}
		}
		err = errors.Join(rs.Err(), rs.Close())
	}
	if err != nil {
		m.r.log("nodes: the runners holding sessions could not be read: %v", err)
	}
	m.r.mu.Lock()
	for node := range m.r.links {
		seen[node] = true
	}
	m.r.mu.Unlock()
	out := make([]string, 0, len(seen))
	for node := range seen {
		out = append(out, node)
	}
	return out
}

func (m remote) Open(node, agent, cwd, command string) (string, error) {
	run, err := m.r.Runner(node)
	if err != nil {
		return "", err
	}
	if command, err = m.r.forRunner(node, command); err != nil {
		return "", err
	}
	return run.Open(agent, cwd, command)
}

func (m remote) Keys(node, handle, keys string, enter bool) error {
	const bracketedPaste = false
	return m.keys(node, handle, keys, enter, bracketedPaste)
}

func (m remote) Paste(node, handle, text string) error {
	const pressEnter, bracketedPaste = true, true
	return m.keys(node, handle, text, pressEnter, bracketedPaste)
}

func (m remote) keys(node, handle, keys string, enter, paste bool) error {
	run, err := m.r.Runner(node)
	if err != nil {
		return err
	}
	if keys, err = m.r.forRunner(node, keys); err != nil {
		return err
	}
	return run.keys(handle, keys, enter, paste)
}

func (m remote) Screen(node, handle string, rows int) ([]string, error) {
	run, err := m.r.Runner(node)
	if err != nil {
		return nil, err
	}
	return run.Screen(handle, rows, false)
}

func (m remote) ScreenANSI(node, handle string, rows int) ([]string, error) {
	run, err := m.r.Runner(node)
	if err != nil {
		return nil, err
	}
	return run.Screen(handle, rows, true)
}

func (m remote) SendBytes(node, handle string, data []byte) error {
	_, err := m.r.Call(node, "runner.input", map[string]any{"handle": handle, "data": base64.StdEncoding.EncodeToString(data)})
	return err
}

func (m remote) Size(node, handle string) (int, int, error) {
	run, err := m.r.Runner(node)
	if err != nil {
		return 0, 0, err
	}
	got, err := run.c.Call("runner.size", map[string]any{"handle": handle}, ReadWait)
	if err != nil {
		return 0, 0, err
	}
	cols, ok1 := rpc.AsInt(got["cols"])
	rows, ok2 := rpc.AsInt(got["rows"])
	if !ok1 || !ok2 {
		return 0, 0, errors.New("the runner gave no size")
	}
	return int(cols), int(rows), nil
}

func (m remote) Resize(node, handle string, cols, rows int) error {
	_, err := m.r.Call(node, "runner.resize", map[string]any{"handle": handle, "cols": cols, "rows": rows})
	return err
}

// Close stops the session the master opened at handle, or closes a person's shell or command window there.
func (m remote) Close(node, handle string) error {
	run, err := m.r.Runner(node)
	if err != nil {
		return err
	}
	var agent string
	err = m.r.DB.QueryRowContext(context.Background(), "SELECT agent FROM node_sessions WHERE node = ? AND handle = ?", node, handle).Scan(&agent)
	if errors.Is(err, sql.ErrNoRows) {
		_, err = run.c.Call("runner.window.close", map[string]any{"handle": handle}, CallWait)
		return err
	}
	if err != nil {
		return fmt.Errorf("no session %s on node %s: %w", handle, node, err)
	}
	return run.Stop(agent)
}

func (m remote) Respawn(node, handle string) error {
	run, err := m.r.Runner(node)
	if err != nil {
		return err
	}
	return run.Respawn(handle)
}

// Terminals is node's terminals as it lists them; for a runner not linked now, or linked but offline (a sleeping Mac's link stays up
// with nothing answering), the sessions the master opened there, without waiting on it: they are taken as running however long it is
// away, as a closed lid or a dropped network is not a session's end.
func (m remote) Terminals(node string) ([]string, error) {
	run, err := m.r.Runner(node)
	if err != nil || !m.r.State(node).Up {
		return m.r.held(node)
	}
	return m.r.terminals(node, run.Terminals)
}

// RunnerTerminals asks only the runner. A held session is no evidence of what windows its host has.
func (r *Registry) RunnerTerminals(node string) ([]string, error) {
	if !r.State(node).Up {
		return nil, errors.New("the terminal runner is offline")
	}
	run, err := r.Runner(node)
	if err != nil {
		return nil, err
	}
	return run.Terminals()
}

// terminals is what ask says of node's terminals. Once it goes unanswered (a lid just closed, a stuck handler) they are the sessions the
// board holds until node's next heartbeat, so the callers in between do not each wait out ReadWait again.
func (r *Registry) terminals(node string, ask func() ([]string, error)) ([]string, error) {
	r.mu.Lock()
	at := r.beats[node].at
	muted, ok := r.mute[node]
	r.mu.Unlock()
	if ok && muted.Equal(at) {
		return r.held(node)
	}
	hs, err := ask()
	if err == nil {
		return hs, nil
	}
	r.mu.Lock()
	r.mute[node] = at
	r.mu.Unlock()
	r.log("nodes: %s did not list its terminals, so they read from the board until its next heartbeat: %v", node, err)
	return r.held(node)
}

// held is the handles of the sessions the master opened on node.
func (r *Registry) held(node string) ([]string, error) {
	rs, err := r.DB.Query("SELECT handle FROM node_sessions WHERE node = ?", node)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	out := []string{}
	for rs.Next() {
		var h string
		if err := rs.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rs.Err()
}

// Respawn ends what runs in the terminal and leaves a fresh shell there, which the runner records as the session in its place.
func (r *Runner) Respawn(handle string) error {
	_, err := r.c.Call("runner.respawn", map[string]any{"handle": handle}, CallWait)
	return err
}

// Terminals is the handles of the terminals the runner's host has open.
func (r *Runner) Terminals() ([]string, error) {
	got, err := r.c.Call("runner.terminals", nil, ReadWait)
	if err != nil {
		return nil, err
	}
	list, ok := got["handles"].([]any)
	if !ok {
		return nil, errors.New("the runner listed no handles")
	}
	out := []string{}
	for _, v := range list {
		if s, _ := v.(string); s != "" {
			out = append(out, s)
		}
	}
	return out, nil
}

// enter lets a runner's write into the board through the gate; leave ends it once written. A refusal leaves nothing to end.
func (r *Registry) enter() (leave func(), err error) {
	if r.Gate == nil {
		return func() {}, nil
	}
	if err := r.Gate.Enter(); err != nil {
		return nil, err
	}
	return r.Gate.Leave, nil
}

// notForwarded are what a runner may not forward: its own handshake, the methods of the link itself, and a subscription, whose
// events have no connection to go to.
func notForwarded(method string) bool {
	return method == "hello" || strings.HasPrefix(method, "node.") || method == "subscribe" || method == "unsubscribe" || strings.HasPrefix(method, "runner.")
}

// Register adds node.forward to the network server: a runner's call for one of its agents, run on local as that agent (beside the
// link's loop, which must stay free to read the runner's answers), only when the connection is a runner's link and the agent's session
// is on that runner.
// local is the master's local server, asked at the call: on that server itself node.forward is refused, as no connection there is a link.
func Register(s *rpc.Server, local func() *rpc.Server, r *Registry) {
	r.local = local
	s.Register("node.forward", rpc.Method{Waits: true, Cancelable: true, Handler: r.forwardCall})
	s.Register("node.heartbeat", rpc.Method{Handler: r.heartbeat})
	s.Register("node.launch", rpc.Method{Waits: true, Handler: r.launch})
	s.Register("node.copy.pull", rpc.Method{Handler: r.copyPull})
	s.Register("node.work.mirror", rpc.Method{Handler: r.workMirror})
	s.Register("node.copy.stores", rpc.Method{Handler: r.copyStores})
	s.Register("data.status", rpc.Method{Handler: r.dataStatus, Read: true})
	s.Register("node.build.read", rpc.Method{Handler: r.buildRead})
	s.Register("node.agent_files", rpc.Method{Waits: true, Handler: r.agentFiles})
	s.Register("node.agent_upload", rpc.Method{Waits: true, Handler: r.agentUpload})
	s.Register("node.turn", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		node := r.NodeOf(c.Root())
		if node == "" {
			return nil, rpc.Refused("node.turn is a runner's own call, on its link", "node", "")
		}
		agent, _ := p["agent"].(string)
		b, err := json.Marshal(p["view"])
		var v turns.View
		if agent == "" || err != nil || json.Unmarshal(b, &v) != nil {
			return nil, rpc.BadRequestError("agent is a string and view the runner's turn", "view", rpc.InvalidParams)
		}
		if err := r.onNode(agent, node); err != nil {
			return nil, err
		}
		key := local().AgentCaller(agent).Key
		viewFields, _ := p["view"].(map[string]any)
		_, tagged := viewFields["launch"]
		current, accepted := r.keepTurn(node, key, c.Root(), v, tagged)
		if !current {
			return nil, rpc.Refused("the runner link was replaced", "not_on_node", "")
		}
		if !accepted {
			return map[string]any{}, nil
		}
		if r.Turns != nil { // by the agent's key, as its hooks reach this tracker
			r.Turns.Refresh(key)
		}
		kept, still := r.CurrentTurn(node, key)
		if still && kept.State == turns.Idle && r.Idle != nil {
			r.Idle(key)
		}
		return map[string]any{}, nil
	}})
	s.Register("node.tokens", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		node := r.NodeOf(c.Root())
		if node == "" {
			return nil, rpc.Refused("node.tokens is a runner's own call, on its link", "node", "")
		}
		leave, err := r.enter()
		if err != nil {
			return nil, err
		}
		defer leave()
		folder, _ := p["account"].(string)
		calls, err := json.Marshal(p["calls"])
		if folder == "" || err != nil {
			return nil, rpc.BadRequestError("account is a string and calls the calls read", "calls", rpc.InvalidParams)
		}
		account, named := r.accountHere(node, folder)
		if !named {
			return nil, rpc.Refused("node "+node+"'s heartbeat names no account folder "+folder+" yet: send its calls after the next", "account", "")
		}
		if account != "" && r.Tokens != nil { // an account that is no board account's is counted nowhere here
			if err := r.Tokens(node, account, calls); err != nil {
				return nil, err
			}
		}
		return map[string]any{}, nil
	}})
	s.Register("node.macos_ask", rpc.Method{Handler: r.macosAsk})
	s.Register("node.transcript", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		node := r.NodeOf(c.Root())
		if node == "" {
			return nil, rpc.Refused("node.transcript is a runner's own call, on its link", "node", "")
		}
		leave, err := r.enter()
		if err != nil {
			return nil, err
		}
		defer leave()
		agent, _ := p["agent"].(string)
		at, _ := rpc.AsInt(p["at"])
		b, err := json.Marshal(p["rows"])
		var rows []transcript.Row
		if agent == "" || err != nil || json.Unmarshal(b, &rows) != nil {
			return nil, rpc.BadRequestError("agent is a string and rows the transcript rows", "rows", rpc.InvalidParams)
		}
		if err := r.onNode(agent, node); err != nil {
			return nil, err
		}
		if r.Transcript != nil && len(rows) > 0 {
			r.Transcript(local().AgentCaller(agent).Key, at, rows)
		}
		return map[string]any{}, nil
	}})
}
