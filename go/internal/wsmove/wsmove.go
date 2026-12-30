// Package wsmove moves a project to another machine of the cluster (workspace.move): its agents' new turns are held, the move waits until
// none has a turn running and lets each session go, and puts the project's folders with their worktrees and uncommitted changes at the
// same paths there: a folder with a remote is cloned from it and only what the remote lacks is sent, any other is sent whole, and sets the workspace's machine, so its agents' next sessions start there from their handoffs. The old folders are
// removed once the workspace is on its new machine (Sweep).
package wsmove

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// Sessions are the session calls a move makes of the agents of the project it moves.
type Sessions struct {
	Alive func(agent string) bool
	// Idle is whether the session is at its prompt: no turn running and no dialog open.
	Idle func(agent string) bool
	// Blocker is what holds a session that is not idle, in words ("running its 2 subagents", "waiting for your answer to a permission
	// prompt"); "" or nil reads as a turn.
	Blocker func(agent string) string
	Close   func(agent string) (ok bool, said string)
	// Note asks the agent, at its prompt, for its handoff note, once, and is whether the move should wait for it: the ask is out and the
	// note not in (handoff Env.Hold, kind move), never for longer than the ask is waited on; nil asks none.
	Note func(agent string) bool
	// Wake starts a closed agent's session again (lifecycle WakeAgent); nil wakes none.
	Wake func(agent string) (ok bool, said string)
	// LetGo closes a closed agent's terminal on the machine its last session ran on (lifecycle.Manager.LetGo).
	LetGo func(agent string) (ok bool, said string)
	// Forget drops the conversation a closed agent would resume, once its project moved: its next session starts from its handoff
	// (lifecycle.Manager.ForgetConversation).
	Forget func(agent string)
}

// Mover moves projects. Self is this machine's node id, Here this machine.
type Mover struct {
	DB   *sql.DB
	Self string
	Here projectdir.Remote
	// PreserveCopies keeps claim refs before removing old folders on this machine.
	PreserveCopies func(folders []string) error
	// Machine is another machine of the cluster, or why it cannot be reached now; State whether it is up (nodes.Registry.State): one
	// down for nodes.OfflineAfter has a project moved off it without it; nil reads every other machine down, none of them long enough.
	Machine func(node string) (projectdir.Remote, error)
	State   func(node string) nodes.State
	// VersionWhy is why a machine takes no session for its Handline version (nodes.Registry.VersionWhy), "" when it does; nil is never.
	VersionWhy func(node string) string
	// AgentWait is why agent's next session cannot start on node (no login for any of its accounts there, its CLI missing: nodes.Registry.WaitFor),
	// "" when it can; nil asks nothing.
	AgentWait func(agent, node string) string
	// Reclaim takes back node's sessions of agents (their keys), why it was, giving each one's task in progress a comment that ends
	// with pushed's sentence for that task (nodes.Registry.ReclaimOf).
	Reclaim func(node, why string, agents []string, pushed func(task int64) string) error
	// Pushed, when set, is the remote branch holding a task's work on the remote at url and its head, "" for none, in place of a
	// clone of url read by gitrun.Pushed (a test's).
	Pushed func(url string, task int64) (branch, head string, err error)
	// Hold holds every new session and turn of workspace ws's agents (its key) with why until Unhold (placement.Placer.Hold).
	Hold    func(ws, why string)
	TryHold func(ws, why string) bool
	Unhold  func(ws string)
	// Sessions are the tick's session calls; false before the tick is built.
	Sessions func() (Sessions, bool)
	// Wait is how long a move waits for its agents' turns to end (0 is outcome.Limit); Poll how often it looks (0 is a second).
	Wait, Poll time.Duration
	Now        func() time.Time
	Log        func(format string, a ...any)

	// Board is where the moves under way report their stage and counts (movestate.Default in the daemon); nil keeps a board of its own.
	Board *movestate.Board
	once  sync.Once

	// live is, by workspace, the record of each move this process is running: an open record not named here has no mover, and the
	// sweep takes what it made on the target away.
	liveMu   sync.Mutex
	live     map[int64]int64
	reapedAt time.Time // when the machines were last asked to reap what moves left
	// countedAt is, by workspace, when the record last took a count of the stage the move is in: the record is written once a second at most.
	countedAt map[int64]time.Time
	// interrupts is, by workspace, how a move told Move now ends a turn (the call that told it), and stopped the agents whose turns it
	// ended and sessions it closed, which it starts again if it ends short of its commit.
	interrupts map[int64]func(agent string) error
	stopped    map[int64][]string
}

func (m *Mover) holdWorkspace(key, why string) bool {
	if m.TryHold != nil {
		return m.TryHold(key, why)
	}
	m.Hold(key, why)
	return true
}

// stoppedAt is " at <stage>" when err says the stage a move stopped at.
func stoppedAt(err error) string {
	var s *projectdir.StageError
	if errors.As(err, &s) {
		return " at " + s.Stage
	}
	return ""
}

// Move moves workspace ws (its key or name) to machine to and answers what it did, or refuses with why; a refusal leaves the project
// where it was.
func (m *Mover) Move(ws, to string) (said string, err error) {
	w, err := m.workspaceOf(ws)
	if err != nil {
		return "", err
	}
	return m.move(w, to, start{})
}

func (m *Mover) move(w team.MovingWorkspace, to string, s start) (said string, err error) {
	from := w.Machine
	toName, err := m.nodeName(to)
	if err != nil {
		return "", err
	}
	fromName, _ := m.nodeName(from)
	if to == from {
		return "", rpc.Refused(fmt.Sprintf("%s is on %s already.", w.Name, toName), "state", "")
	}
	if st := m.state(from); !st.Up && m.State != nil {
		if st.Away(m.now()) {
			return m.moveOffline(w, from, to, fromName, toName, s)
		}
		return "", rpc.Refused(fromName+" went offline under a minute ago: move "+w.Name+" again in a minute, or when it is back.", "state", "")
	}
	if why := m.down(from, fromName); why != "" {
		return "", rpc.Refused(why+": move "+w.Name+" when it is back.", "state", "")
	}
	if err := m.cannotTake(to, toName, w.Name); err != nil {
		return "", err
	}
	src, err := m.machine(from)
	if err != nil {
		return "", rpc.Refused(fromName+" is offline: move "+w.Name+" when it is back.", "state", "")
	}
	dst, err := m.machine(to)
	if err != nil {
		return "", rpc.Refused(toName+" is offline: "+w.Name+" can move there when it is back.", "state", "")
	}
	folders, err := team.FoldersOf(w.Folder, w.AddedFolders)
	if err != nil {
		return "", err
	}
	if len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return !filepath.IsAbs(f) }) {
		return "", rpc.Refused(w.Name+" has no folder to move.", "state", "")
	}
	begun, err := m.begin(w.ID, from, to, s)
	if err != nil {
		return "", err
	}
	if !begun {
		return "", rpc.Refused(w.Name+" is moving already.", "state", "")
	}
	defer m.end(w.ID)
	defer func() { m.closeRecord(w.ID, err) }()
	if err := m.preflight(w, to, toName, src, dst, folders); err != nil {
		return "", err
	}
	key := actor.Key(actor.Workspace, w.ID)
	if !m.holdWorkspace(key, fmt.Sprintf("%s is moving to %s", w.Name, toName)) {
		return "", rpc.Refused(w.Name+" has an agent moving a task.", "state", "")
	}
	defer func() { // after Unhold: the agents this move stopped start again when it ends short of its commit
		if err != nil {
			m.wakeStopped(w.ID, w.Name)
		} else {
			m.forgetStopped(w.ID)
		}
	}()
	defer m.Unhold(key)
	m.log("wsmove: %s: moving from %s to %s", w.Name, fromName, toName)
	m.sweepFrom(to) // an old copy of another move still on the target holds paths this one needs
	if err := m.letGo(w); err != nil {
		return "", err
	}
	if m.board().Cancelled(w.ID) {
		return "", m.cancelled(w.Name)
	}
	man, err := projectdir.CarryWatched(src, dst, folders, m.watch(w.ID))
	if err != nil {
		if m.board().Cancelled(w.ID) {
			return "", m.cancelled(w.Name)
		}
		m.log("wsmove: %s: the move failed: %v", w.Name, err)
		return "", rpc.Refused(fmt.Sprintf("The move to %s stopped%s, so %s stays on %s: %v", toName, stoppedAt(err), w.Name, fromName, err), "state", "")
	}
	if !m.leave(w.ID) { // cancelled while it was put in place: what it made on the target goes
		_, _ = dst.Project("remove", map[string]any{"paths": man.Paths()}, projectdir.PieceWait)
		return "", m.cancelled(w.Name)
	}
	// The old copy is the folders and the worktrees outside them, but the ignored folders left out of the copy: they were not carried.
	said = fmt.Sprintf("%s moved to %s: its agents' next sessions start there from their handoffs, and its folder on %s is removed.",
		w.Name, toName, fromName)
	if err := m.commit(w.ID, to, man.Paths(), man.Kept(), said); err != nil {
		_, _ = dst.Project("remove", map[string]any{"paths": man.Paths()}, projectdir.PieceWait)
		return "", err
	}
	m.forgetStopped(w.ID) // committed: nothing it stopped is woken on the old machine
	if s, ok := m.Sessions(); ok {
		agents, err := m.agentsOf(w.ID)
		if err != nil {
			return "", err
		}
		for _, a := range agents {
			s.Forget(a)
		}
	}
	m.log("wsmove: %s: moved to %s", w.Name, toName)
	return said, nil
}

// cancelled is the refusal of a move its asker cancelled: what it made on the target is taken away, so the project is where it was.
func (m *Mover) cancelled(name string) error {
	return rpc.Refused("The move of "+name+" was cancelled, so it stays where it was.", "state", "")
}

// Cancel ends the move of workspace ws (its key or name), at whatever stage it is in: the move stops at its next step or piece, gives
// both machines up (the target takes away what it made), answers refused, and the workspace stays on its machine, its agents let start again.
// Refused once the move has committed.
func (m *Mover) Cancel(ws string) error {
	w, err := m.workspaceOf(ws)
	if err != nil {
		return err
	}
	if _, moving := m.board().Get(w.ID); !moving {
		return rpc.Refused(w.Name+" is not moving.", "state", "")
	}
	if !m.board().Cancel(w.ID) {
		return rpc.Refused("The move of "+w.Name+" is done, so it can no longer be cancelled.", "state", "")
	}
	return nil
}

// watch reports a Carry's steps on ws's move: the folders cloned, then the bytes sent, then the worktrees made.
func (m *Mover) watch(ws int64) *projectdir.Watch {
	var total, worktrees, clones int64
	return &projectdir.Watch{
		Cancelled: func() bool { return m.board().Cancelled(ws) },
		Made:      func(paths []string) { m.made(ws, paths) },
		Cloning:   func(n int) { m.stage(ws, movestate.Clone); m.count(ws, 0, int64(n)); clones = int64(n) },
		Cloned:    func(done int) { m.count(ws, int64(done), clones) },
		Packing:   func() { m.stage(ws, movestate.Send) },
		Copying:   func(n int64) { total = n; m.count(ws, 0, n) },
		Carried:   func(done int64) { m.count(ws, done, total) },
		Placing: func(n int) {
			worktrees = int64(n)
			m.stage(ws, movestate.Place)
			m.count(ws, 0, worktrees)
		},
		Placed: func(done int) { m.count(ws, int64(done), worktrees) },
	}
}

func (m *Mover) board() *movestate.Board {
	m.once.Do(func() {
		if m.Board == nil {
			m.Board = &movestate.Board{}
		}
	})
	return m.Board
}

// machine is node as a move reaches it: this machine, or another over its link.
func (m *Mover) machine(node string) (projectdir.Remote, error) {
	if node == m.Self {
		return m.Here, nil
	}
	return m.Machine(node)
}

// down is why node cannot take part in a move now, said of it by name: set to Off, or offline. This machine is never offline.
func (m *Mover) down(node, name string) string {
	if on, found, err := team.NodeOn(m.DB, node); err == nil && found && !on {
		return name + " is set to Off"
	}
	if !m.state(node).Up {
		return name + " is offline"
	}
	return ""
}

// cannotTake refuses a move of workspace ws to node, called name: it is down, or on a Handline version ws's agents would wait for.
func (m *Mover) cannotTake(node, name, ws string) error {
	if why := m.down(node, name); why != "" {
		return rpc.Refused(why+": "+ws+" can move there when it is back.", "state", "")
	}
	if m.VersionWhy == nil {
		return nil
	}
	if why := m.VersionWhy(node); why != "" {
		return rpc.Refused(name+strings.TrimPrefix(why, "it")+".", "state", "")
	}
	return nil
}

// state is node's State; this machine is always up, and another is down when there is no State to ask.
func (m *Mover) state(node string) nodes.State {
	if node == m.Self {
		return nodes.State{Up: true}
	}
	if m.State == nil {
		return nodes.State{Why: nodes.DownOffline}
	}
	return m.State(node)
}

func (m *Mover) nodeName(node string) (string, error) {
	if _, found, err := team.NodeOn(m.DB, node); err != nil {
		return node, err
	} else if !found {
		nf := rpc.NotFoundError("no machine " + node)
		nf.Data = map[string]any{"what": "machine", "name": node}
		return node, nf
	}
	name, err := db.NodeName(m.DB, node, sysres.MachineName())
	if name == "" {
		name = node
	}
	return name, err
}

func (m *Mover) workspaceOf(ws string) (team.MovingWorkspace, error) {
	w, found, err := team.WorkspaceToMove(m.DB, ws)
	if err == nil && !found {
		nf := rpc.NotFoundError("no workspace " + ws)
		nf.Data = map[string]any{"what": "workspace", "name": ws}
		return w, nf
	}
	return w, err
}

func (m *Mover) agentsOf(ws int64) ([]string, error) { return team.AgentsOfWorkspace(m.DB, ws) }

// agentName is the name of agent (its key), the key itself when it cannot be read.
func (m *Mover) agentName(agent string) string {
	if _, name, err := paths.AgentNamed(m.DB, agent); err == nil && name != "" {
		return name
	}
	return agent
}

// minutes is d as people say it: "10 minutes", "1 minute", "30 seconds" under one.
func minutes(d time.Duration) string {
	switch n := int(d / time.Minute); {
	case n == 1:
		return "1 minute"
	case n > 1:
		return strconv.Itoa(n) + " minutes"
	}
	return strconv.Itoa(int(d/time.Second)) + " seconds"
}

func (m *Mover) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

func (m *Mover) log(format string, a ...any) {
	if m.Log != nil {
		m.Log(format, a...)
	}
}
