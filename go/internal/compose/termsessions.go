package compose

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/peerinbox"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/kit/proctree"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// A running Claude Code session leaves <config dir>/sessions/<pid>.json (its working directory, session id and peer protocol). A terminal
// agent's session is the one of those whose directory is the agent's worktree, whose process is there and whose terminal is still listed:
// the process table is not read, and a file left by a session that died is not taken for one that runs.

// sessionRec is what a session file says: the process, the session, and what the session reports of itself (idle, busy, waiting with
// what it waits for, or at a shell).
type sessionRec struct {
	Pid        int
	SessionID  string
	Status     string
	WaitingFor string
	UpdatedAt  int64 // the record's own clock, in ms
}

// lookup is what looking for a session says. Unknown is not none: a file that cannot be read or parsed under a live pid may be the session
// being looked for, and taking it for no session would have a live agent recorded closed.
type lookup int

const (
	sessionNone lookup = iota
	sessionFound
	sessionUnknown
)

// terminalSessions is the terminal agents with a session running, agent to the session's pid.
func (p *Parts) terminalSessions() map[string]int {
	out := map[string]int{}
	if p.LC == nil {
		return out
	}
	live := p.LC.term.LocalTerminals()
	rows, err := db.AllAgentStates(p.db)
	if err != nil {
		return out // rows that cannot be read show no session, as each agent's own read did
	}
	w := worktreesOf(rows)
	byAgent := make(map[string]*db.AgentState, len(rows))
	for _, r := range rows {
		byAgent[r.Agent] = r
	}
	for _, agent := range paths.ListAgents(p.home) {
		if rec, _, found := p.sessionOfRow(agent, byAgent[agent], live, w.shared); found == sessionFound {
			out[agent] = rec.Pid
		}
	}
	return out
}

// terminalSession is the running session of a terminal agent and the account whose config directory holds its file (the account it
// spends, whatever its row says). live is this machine's terminals at least (a runner's session is never looked up here), nil when it
// could not say.
func (p *Parts) terminalSession(agent string, live map[string]bool) (sessionRec, string, lookup) {
	row, err := db.GetAgentState(p.db, agent)
	if err != nil {
		row = nil
	}
	return p.sessionOfRow(agent, row, live, p.worktreeShared)
}

// sessionOfRow is terminalSession given the agent's row (nil when it has none or cannot be read) and whether another agent's row records
// a worktree as its own too.
func (p *Parts) sessionOfRow(agent string, row *db.AgentState, live map[string]bool, shared func(agent, wt string) bool) (sessionRec, string, lookup) {
	if row != nil {
		if _, _, onRunner := term.OnRunner(row.Terminal.String); onRunner {
			// Its session file and process are on the runner, not here: unknown, never none, so nothing ends or relaunches it on a
			// fact this machine does not have.
			return sessionRec{}, "", sessionUnknown
		}
	}
	if row == nil || row.Terminal.String == "" || (live != nil && !live[row.Terminal.String]) {
		return sessionRec{}, "", sessionNone
	}
	wt := worktreepaths.WorktreePath(row.Worktree.String)
	if wt == "" {
		return sessionRec{}, "", sessionNone
	}
	accts := paths.ListAccounts(p.home)
	if row.Account.String != "" { // the recorded account first: a session found there is the expected one
		accts = append([]string{row.Account.String}, accts...)
	}
	result := sessionNone
	var mine func(pid int) bool
	if shared(agent, wt) {
		// Another agent works here too: a session counts only when it is told to be this agent's own.
		var known bool
		if mine, known = p.inPane(row.Terminal.String); !known {
			return sessionRec{}, "", sessionUnknown
		}
	}
	for _, acct := range accts {
		dirs, err := recordDirs(p.home, acct)
		if err != nil && len(dirs) > 0 { // an account with no config directory at all holds no session
			result = sessionUnknown // a directory that cannot be named may hold the session
		}
		for _, records := range dirs {
			switch rec, found := sessionIn(records, wt, mine); found {
			case sessionFound:
				return rec, acct, sessionFound
			case sessionUnknown:
				result = sessionUnknown
			}
		}
	}
	return sessionRec{}, "", result
}

// recordDirs is the session record folders of acct's config directories, one that a later login links to the one before listed once.
func recordDirs(home, acct string) ([]string, error) {
	configs, err := team.SessionConfigDirs(home, acct)
	var dirs, real []string
	for _, config := range configs {
		dir := filepath.Join(config, team.SessionRecordsDir(team.AccountVendor(home, acct)))
		if r := resolvedDir(dir); !slices.Contains(real, r) {
			dirs, real = append(dirs, dir), append(real, r)
		}
	}
	return dirs, err
}

// sessionPid is the pid of a terminal agent's running session, 0 when none is found.
func (p *Parts) sessionPid(agent string) int {
	if rec, _, found := p.terminalSession(agent, nil); found == sessionFound {
		return rec.Pid
	}
	return 0
}

// worktreeShared is whether another agent's row records wt as its worktree too.
func (p *Parts) worktreeShared(agent, wt string) bool {
	rows, err := db.AllAgentStates(p.db)
	if err != nil {
		return true // cannot tell: ownership is then required
	}
	return worktreesOf(rows).shared(agent, wt)
}

// rowWorktrees is each agent row's worktree, its symlinks resolved once for all the lookups of one pass.
type rowWorktrees []struct{ agent, dir string }

func worktreesOf(rows []*db.AgentState) rowWorktrees {
	out := make(rowWorktrees, 0, len(rows))
	for _, r := range rows {
		if wt := worktreepaths.WorktreePath(r.Worktree.String); wt != "" {
			out = append(out, struct{ agent, dir string }{r.Agent, resolvedDir(wt)})
		}
	}
	return out
}

// shared is whether a row other than agent's records wt.
func (w rowWorktrees) shared(agent, wt string) bool {
	dir := resolvedDir(wt)
	for _, r := range w {
		if r.agent != agent && r.dir == dir {
			return true
		}
	}
	return false
}

// inPane is whether a process runs inside the terminal handle; known false when the host cannot name the pane's process or the process
// table cannot be read.
func (p *Parts) inPane(handle string) (mine func(pid int) bool, known bool) {
	mine = within(p.panePid(handle))
	return mine, mine != nil
}

// sessionIn is the running session whose working directory is wt and, given mine, whose process is the agent's own; of several the newest
// by updatedAt. In a worktree agents share, mine keeps one agent from taking another's session for its own (and resuming it). A directory
// that cannot be listed, or a file under a live pid that cannot be read or parsed, makes the answer unknown unless a session is found
// beside it.
func sessionIn(dir, wt string, mine func(pid int) bool) (sessionRec, lookup) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return sessionRec{}, sessionNone
	}
	if err != nil {
		return sessionRec{}, sessionUnknown
	}
	best, unknown := sessionRec{}, false
	var bestAt int64
	for _, e := range entries {
		name := e.Name()
		pid, err := strconv.Atoi(strings.TrimSuffix(name, ".json"))
		if !strings.HasSuffix(name, ".json") || err != nil || pid <= 0 || !lock.Alive(pid) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, name))
		var rec struct {
			Cwd        string `json:"cwd"`
			SessionID  string `json:"sessionId"`
			Status     string `json:"status"`
			WaitingFor string `json:"waitingFor"`
			UpdatedAt  int64  `json:"updatedAt"`
		}
		if err != nil || json.Unmarshal(b, &rec) != nil {
			unknown = true // a half-written file, or one that cannot be read: this may be the session
			continue
		}
		if !sameDir(rec.Cwd, wt) || mine != nil && !mine(pid) {
			continue
		}
		if best.Pid == 0 || rec.UpdatedAt > bestAt {
			best, bestAt = sessionRec{Pid: pid, SessionID: rec.SessionID, Status: rec.Status, WaitingFor: rec.WaitingFor, UpdatedAt: rec.UpdatedAt}, rec.UpdatedAt
		}
	}
	switch {
	case best.Pid != 0:
		return best, sessionFound
	case unknown:
		return sessionRec{}, sessionUnknown
	}
	return sessionRec{}, sessionNone
}

// runningSessions is every session running on this machine under an account of home, whoever started it; an error when a record under a
// live pid cannot be read, as that session is then not known.
func runningSessions(home string) ([]housekeeping.Running, error) {
	var out []housekeeping.Running
	var dirs []string
	for _, acct := range paths.ListAccounts(home) {
		of, err := recordDirs(home, acct)
		if err != nil {
			return nil, err
		}
		dirs = append(dirs, of...)
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		for _, e := range entries {
			pid, err := strconv.Atoi(strings.TrimSuffix(e.Name(), ".json"))
			if err != nil || pid <= 0 || !lock.Alive(pid) {
				continue
			}
			var rec struct {
				Cwd       string `json:"cwd"`
				SessionID string `json:"sessionId"`
			}
			b, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err == nil {
				err = json.Unmarshal(b, &rec)
			}
			if err != nil {
				return nil, err
			}
			out = append(out, housekeeping.Running{Cwd: rec.Cwd, SessionID: rec.SessionID})
		}
	}
	return out, nil
}

func sameDir(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	ra, errA := filepath.EvalSymlinks(a)
	rb, errB := filepath.EvalSymlinks(b)
	if errA != nil || errB != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// resolvedDir is dir with its symlinks resolved, or only cleaned when it cannot be: equal for two dirs sameDir takes for one.
func resolvedDir(dir string) string {
	if r, err := filepath.EvalSymlinks(dir); err == nil {
		return r
	}
	return filepath.Clean(dir)
}

// termRun is lifecycle.TermSessions over the session files: what a handoff reads of a terminal agent, and the message it tells one by.
type termRun struct{ p *Parts }

var _ lifecycle.TermSessions = termRun{}

func (t termRun) Session(agent string) (int, string) {
	switch rec, _, found := t.p.terminalSession(agent, t.p.LC.term.LocalTerminals()); {
	case found == sessionNone:
		return 0, ""
	case found == sessionUnknown:
		return 0, "unknown"
	case rec.Status == "":
		return rec.Pid, "unknown"
	default:
		return rec.Pid, rec.Status
	}
}

func (termRun) PidGone(pid int) bool { return !lock.Alive(pid) }

// PidStart is the process's start time, in unix seconds, from the kernel; 0 when it cannot be read.
func (termRun) PidStart(pid int) int64 {
	t, ok := peer.Started(pid)
	if !ok {
		return 0
	}
	return t.Unix()
}

// PaneHolds walks the parents of pid up to the pane's process.
func (t termRun) PaneHolds(handle string, pid int) (bool, bool) {
	panePid := t.p.LC.term.PanePid(handle)
	if panePid <= 0 {
		return false, false
	}
	parent := parents(pid, panePid)
	if parent == nil {
		return false, false
	}
	if _, running := parent[pid]; !running {
		return false, false
	}
	return under(parent, pid, panePid), true
}

// procs is the process table a tick holds (holdProcs): read once, and read again when a process asked about is not in it.
var procs struct {
	sync.Mutex
	holds int
	table map[int]int
	at    time.Time
}

// procsHeldFor is how long a hold keeps one table: a tick that waits long reads it again.
const procsHeldFor = 3 * time.Second

// holdProcs keeps the process table parents reads until release.
func holdProcs() (release func()) {
	procs.Lock()
	procs.holds++
	procs.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			procs.Lock()
			if procs.holds--; procs.holds == 0 {
				procs.table = nil
			}
			procs.Unlock()
		})
	}
}

// parents is the process table, pid to its parent's pid, listing each of pids when they run; nil when ps cannot be read.
func parents(pids ...int) map[int]int {
	procs.Lock()
	if t := procs.table; t != nil && time.Since(procs.at) < procsHeldFor && lists(t, pids) {
		procs.Unlock()
		return t
	}
	procs.Unlock()
	t := readParents()
	if t != nil {
		procs.Lock()
		if procs.holds > 0 {
			procs.table, procs.at = t, time.Now()
		}
		procs.Unlock()
	}
	return t
}

// within is whether a process runs under root, as the process table says (read again for a process it does not list yet); nil when root
// is no process or the table cannot be read.
func within(root int) func(pid int) bool {
	if root <= 0 {
		return nil
	}
	parent := parents(root)
	if parent == nil {
		return nil
	}
	return func(pid int) bool {
		if _, ok := parent[pid]; !ok {
			if t := parents(pid, root); t != nil {
				parent = t
			}
		}
		return under(parent, pid, root)
	}
}

func lists(t map[int]int, pids []int) bool {
	for _, pid := range pids {
		if _, ok := t[pid]; !ok {
			return false
		}
	}
	return true
}

func readParents() map[int]int { return proctree.Parents() }

// under is whether pid is root or one of its descendants.
func under(parent map[int]int, pid, root int) bool { return proctree.Under(parent, pid, root) }

// runnerIdleSettleS is how long a runner's row must have said IDLE before a move of its session takes it for idle.
const runnerIdleSettleS = 60

// State is agentState for a move of the session: a session on a runner is unreadable here (its file is on the runner), so its reading is
// Unknown, which is never idle. What the runner's hooks last recorded of its turn (the row's IDLE, kept for a minute: a turn that began
// a moment ago may not have reached the board yet) says it is idle, and its screen, read over the link as any handle's is, says whether
// work runs behind the prompt. A screen that cannot be read leaves it Unknown, so a move never ends a session whose screen it did not see.
func (t termRun) State(agent string) verdict.State {
	st := t.p.agentState(agent)
	if st != verdict.Unknown || t.p.LC == nil || t.p.LC.term == nil {
		return st
	}
	row, err := db.GetAgentState(t.p.db, agent)
	if err != nil || row == nil || row.State != states.Idle || time.Now().Unix()-row.Updated < runnerIdleSettleS {
		return st
	}
	if _, _, onRunner := term.OnRunner(row.Terminal.String); !onRunner {
		return st
	}
	running, known := t.p.LC.term.BackgroundWork(row.Terminal.String)
	switch {
	case !known:
		return st
	case running != "":
		return verdict.IdleWithBackground
	}
	return verdict.Idle
}

func (t termRun) Tell(agent, _, text string) error {
	sess, err := findSession(t.p.home, t.p.db, agent, t.p.panePid)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute) // the agent's lock is held
	defer cancel()
	if res := peerinbox.New().Deliver(ctx, sess, text, peerFrom(t.p.db)(agent, supervisor.DaemonOp), ""); res.Kind != peerinbox.Delivered {
		return errors.New(res.Why)
	}
	return nil
}
