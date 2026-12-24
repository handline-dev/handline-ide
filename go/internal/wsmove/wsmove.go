// Package wsmove moves a project to another machine of the cluster (workspace.move): its agents' new turns are held, the move waits until
// none has a turn running and lets each session go, and puts the project's folders with their worktrees and uncommitted changes at the
// same paths there: a folder with a remote is cloned from it and only what the remote lacks is sent, any other is sent whole, and sets the workspace's machine, so its agents' next sessions start there from their handoffs. The old folders are
// removed once the first of those sessions has started (Sweep).
package wsmove

import (
	"context"
	"database/sql"
	"encoding/json"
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
	"github.com/handline/handline/go/internal/outcome"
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
	Idle  func(agent string) bool
	Close func(agent string) (ok bool, said string)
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
	// Machine is another machine of the cluster, or why it cannot be reached now; State whether it is up (nodes.Registry.State): one
	// down for nodes.OfflineAfter has a project moved off it without it; nil reads every other machine down, none of them long enough.
	Machine func(node string) (projectdir.Remote, error)
	State   func(node string) nodes.State
	// VersionWhy is why a machine takes no session for its Handline version (nodes.Registry.VersionWhy), "" when it does; nil is never.
	VersionWhy func(node string) string
	// Reclaim takes back node's sessions of agents (their keys), why it was, giving each one's task in progress a comment that ends
	// with pushed's sentence for that task (nodes.Registry.ReclaimOf).
	Reclaim func(node, why string, agents []string, pushed func(task int64) string) error
	// Pushed, when set, is the remote branch holding a task's work on the remote at url and its head, "" for none, in place of a
	// clone of url read by gitrun.Pushed (a test's).
	Pushed func(url string, task int64) (branch, head string, err error)
	// Hold holds every new session and turn of workspace ws's agents (its key) with why until Unhold (placement.Placer.Hold).
	Hold   func(ws, why string)
	Unhold func(ws string)
	// Sessions are the tick's session calls; false before the tick is built.
	Sessions func() (Sessions, bool)
	// Wait is how long a move waits for its agents' turns to end (0 is outcome.Limit); Poll how often it looks (0 is a second).
	Wait, Poll time.Duration
	Now        func() time.Time
	Log        func(format string, a ...any)

	// Board is where the moves under way report their stage and counts (movestate.Default in the daemon); nil keeps a board of its own.
	Board *movestate.Board
	once  sync.Once
}

// movedPrefix starts the meta row a move keeps until its old folders are removed: workspace_moved:<workspace id>:<old machine>, its
// value the paths to remove there.
const movedPrefix = "workspace_moved:"

type moved struct {
	Paths []string `json:"paths"`
	// Keep are the folders inside Paths that were left out of the copy (ignored and over projectdir.IgnoredFolderLimit): they stay.
	Keep []string `json:"keep,omitempty"`
	At   int64    `json:"at"`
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
	from := w.Machine
	if from == "" {
		from = m.Self
	}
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
			return m.moveOffline(w, from, to, fromName, toName)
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
	if !m.begin(w.ID, to) {
		return "", rpc.Refused(w.Name+" is moving already.", "state", "")
	}
	defer m.end(w.ID)
	key := actor.Key(actor.Workspace, w.ID)
	m.Hold(key, fmt.Sprintf("%s is moving to %s", w.Name, toName))
	defer m.Unhold(key)
	m.log("wsmove: %s: moving from %s to %s", w.Name, fromName, toName)
	if err := m.letGo(w); err != nil {
		return "", err
	}
	if !m.board().Leave(w.ID) {
		return "", m.cancelled(w.Name)
	}
	man, err := projectdir.CarryWatched(src, dst, folders, m.watch(w.ID))
	if err != nil {
		m.log("wsmove: %s: the move failed: %v", w.Name, err)
		return "", rpc.Refused(fmt.Sprintf("The move to %s stopped%s, so %s stays on %s: %v", toName, stoppedAt(err), w.Name, fromName, err), "state", "")
	}
	// Only the folders are removed there, but the ignored folders left out of the copy: a worktree's git-ignored files were not carried.
	rec, _ := json.Marshal(moved{Paths: man.Folders, Keep: man.Kept(), At: m.now().Unix()})
	if err := m.commit(w.ID, to, movedPrefix+strconv.FormatInt(w.ID, 10)+":"+from, string(rec)); err != nil {
		_, _ = dst.Project("remove", map[string]any{"paths": man.Paths()}, projectdir.PieceWait)
		return "", err
	}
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
	return fmt.Sprintf("%s moved to %s: its agents' next sessions start there from their handoffs, and its folder on %s is removed once the first has started.",
		w.Name, toName, fromName), nil
}

// cancelled is the refusal of a move its asker cancelled while it waited: nothing was carried, so the project is where it was.
func (m *Mover) cancelled(name string) error {
	return rpc.Refused("The move of "+name+" was cancelled, so it stays where it was.", "state", "")
}

// Cancel ends the move of workspace ws (its key or name) while it waits for its agents' turns to end: the move answers refused, the
// workspace stays on its machine, and its agents are let start again. Refused once the move has begun to carry the project.
func (m *Mover) Cancel(ws string) error {
	w, err := m.workspaceOf(ws)
	if err != nil {
		return err
	}
	if _, moving := m.board().Get(w.ID); !moving {
		return rpc.Refused(w.Name+" is not moving.", "state", "")
	}
	if !m.board().Cancel(w.ID) {
		return rpc.Refused(w.Name+" is past waiting for its agents, so its move can no longer be cancelled.", "state", "")
	}
	return nil
}

// watch reports a Carry's steps on ws's move: the folders cloned, then the bytes sent, then the worktrees made.
func (m *Mover) watch(ws int64) *projectdir.Watch {
	var total, worktrees, clones int64
	return &projectdir.Watch{
		Cloning: func(n int) { m.stage(ws, movestate.Clone); m.board().Count(ws, 0, int64(n)); clones = int64(n) },
		Cloned:  func(done int) { m.board().Count(ws, int64(done), clones) },
		Packing: func() { m.stage(ws, movestate.Send) },
		Copying: func(n int64) { total = n; m.board().Count(ws, 0, n) },
		Carried: func(done int64) { m.board().Count(ws, done, total) },
		Placing: func(n int) {
			worktrees = int64(n)
			m.stage(ws, movestate.Place)
			m.board().Count(ws, 0, worktrees)
		},
		Placed: func(done int) { m.board().Count(ws, int64(done), worktrees) },
	}
}

// commit sets workspace ws's machine to to and keeps what its old machine is to remove, as one.
func (m *Mover) commit(ws int64, to, name, rec string) error {
	tx, err := m.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // after Commit it does nothing
	if err := team.SetWorkspaceMachine(tx, ws, to); err != nil {
		return err
	}
	if err := db.SetMeta(tx, name, rec); err != nil {
		return err
	}
	return tx.Commit()
}

// letGo waits until no agent of w has a turn running, closing each session at its prompt and letting each agent go from the machine
// its last session ran on; past the wait it refuses, naming those still in a turn.
func (m *Mover) letGo(w team.MovingWorkspace) error {
	agents, err := m.agentsOf(w.ID)
	if err != nil {
		return err
	}
	wait, poll := m.Wait, m.Poll
	if wait == 0 {
		wait = outcome.Limit
	}
	if poll == 0 {
		poll = time.Second
	}
	deadline := m.now().Add(wait)
	all := int64(len(agents))
	for {
		if m.board().Cancelled(w.ID) {
			return m.cancelled(w.Name)
		}
		s, ok := m.Sessions()
		if !ok {
			return rpc.Refused("the daemon is still starting: move "+w.Name+" again in a moment.", "state", "")
		}
		var busy []string
		for _, a := range agents {
			if s.Alive(a) {
				if !s.Idle(a) {
					busy = append(busy, a)
					continue
				}
				if ok, said := s.Close(a); !ok {
					m.log("wsmove: %s: %s not closed yet: %s", w.Name, a, said)
					busy = append(busy, a)
					continue
				}
			}
			if ok, said := s.LetGo(a); !ok {
				m.log("wsmove: %s: %s not let go yet: %s", w.Name, a, said)
				busy = append(busy, a)
			}
		}
		names := make([]string, len(busy))
		for i, a := range busy {
			names[i] = m.agentName(a)
		}
		m.board().Waiting(w.ID, all-int64(len(busy)), all, names)
		if len(busy) == 0 {
			return nil
		}
		if m.board().Cancelled(w.ID) {
			return m.cancelled(w.Name)
		}
		if !m.now().Before(deadline) {
			return rpc.Refused(fmt.Sprintf("%s still in a turn after %s, so %s did not move; move it again once that ends.",
				strings.Join(names, ", "), minutes(wait), w.Name), "state", "")
		}
		agents = busy
		time.Sleep(poll)
	}
}

// Sweep removes the folders each move left on its old machine once a session of the project has started on its machine now; an old
// machine offline is tried again at the next sweep. A project deleted, or back on that machine, keeps them.
func (m *Mover) Sweep() error {
	names, err := db.MetaNames(m.DB, movedPrefix)
	if err != nil {
		return err
	}
	for _, name := range names {
		idText, from, _ := strings.Cut(strings.TrimPrefix(name, movedPrefix), ":")
		id, _ := strconv.ParseInt(idText, 10, 64)
		machine, found, err := team.WorkspaceMachine(m.DB, id)
		if err == nil && (!found || machine == from) {
			if err := db.ClearMeta(m.DB, name); err != nil {
				return err
			}
			continue
		}
		if err != nil {
			return err
		}
		started, err := team.SessionOpenOn(m.DB, id, machine)
		if err != nil {
			return err
		}
		if !started {
			continue
		}
		value, _, err := db.Meta(m.DB, name)
		if err != nil {
			return err
		}
		var rec moved
		if err := json.Unmarshal([]byte(value), &rec); err != nil || len(rec.Paths) == 0 {
			m.log("wsmove: %s holds no paths: %q", name, value)
			if err := db.ClearMeta(m.DB, name); err != nil {
				return err
			}
			continue
		}
		on, err := m.machine(from)
		if err != nil {
			continue
		}
		if _, err := on.Project("remove", map[string]any{"paths": rec.Paths, "keep": rec.Keep}, projectdir.PieceWait); err != nil {
			m.log("wsmove: the old folders on %s not removed yet: %v", from, err)
			continue
		}
		m.log("wsmove: removed %s on %s", strings.Join(rec.Paths, ", "), from)
		if err := db.ClearMeta(m.DB, name); err != nil {
			return err
		}
	}
	return nil
}

func (m *Mover) board() *movestate.Board {
	m.once.Do(func() {
		if m.Board == nil {
			m.Board = &movestate.Board{}
		}
	})
	return m.Board
}

// begin starts ws's move in its first stage; false when one is under way.
func (m *Mover) begin(ws int64, to string) bool { return m.board().Begin(ws, to, m.now()) }

func (m *Mover) end(ws int64) { m.board().End(ws) }

func (m *Mover) stage(ws int64, stage string) { m.board().Stage(ws, stage, m.now()) }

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
