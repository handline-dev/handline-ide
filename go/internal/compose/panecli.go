package compose

import (
	"os/exec"
	"path/filepath"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

// paneCLI finds a vendor CLI in the pane even when its login's record directory is no longer listed. An unreadable process or multiple
// equally near CLIs is unknown, so a close never guesses which session it ends.
func (p *Parts) paneCLI(agentKey, handle string) (int, bool) {
	if p.LC == nil || p.LC.term == nil {
		return 0, false
	}
	if owner, known := p.LC.term.PaneAgent(handle); known && owner != "" && owner != agentKey {
		return 0, false
	}
	root := p.LC.term.PanePid(handle)
	if root <= 0 {
		return 0, false
	}
	parents := readParents()
	if parents == nil {
		return 0, false
	}
	if _, ok := parents[root]; !ok {
		return 0, false
	}
	commands := map[string]bool{}
	for _, tool := range agent.Tools() {
		commands[tool.Command] = true
		if path, err := exec.LookPath(tool.Command); err == nil {
			if resolved, err := filepath.EvalSymlinks(path); err == nil {
				commands[resolved] = true
			}
		}
	}
	return paneProcess(parents, root, commands, peer.Exe, lock.Alive)
}

func paneProcess(parents map[int]int, root int, commands map[string]bool, exe func(int) string, alive func(int) bool) (int, bool) {
	best, depth, unknownDepth := 0, 65, 65
	for pid := range parents {
		current, distance := pid, 0
		for current > 1 && current != root && distance < 64 {
			current, distance = parents[current], distance+1
		}
		if current != root || !alive(pid) {
			continue
		}
		path := exe(pid)
		if path == "" {
			unknownDepth = min(unknownDepth, distance)
			continue
		}
		if !commands[path] && !commands[filepath.Base(path)] {
			continue
		}
		if distance < depth {
			best, depth = pid, distance
		} else if distance == depth {
			best = 0
		}
	}
	if unknownDepth < 65 && unknownDepth <= depth || best == 0 && depth != 65 {
		return 0, false
	}
	return best, true
}

func (p *Parts) sessionOfRowDetail(agent string, row *db.AgentState, live map[string]bool, shared func(agent, wt string) bool) (sessionRec, string, lookup, string) {
	if row != nil {
		if _, _, onRunner := term.OnRunner(row.Terminal.String); onRunner {
			// Its session file and process are on the runner, not here: unknown, never none, so nothing ends or relaunches it on a
			// fact this machine does not have.
			return sessionRec{}, "", sessionUnknown, "session is on a runner"
		}
	}
	if row == nil {
		return sessionRec{}, "", sessionNone, "agent has no state row"
	}
	if row.Terminal.String == "" {
		return sessionRec{}, "", sessionNone, "no terminal is recorded"
	}
	if live != nil && !live[row.Terminal.String] && (p.LC == nil || p.LC.term == nil || p.LC.term.PanePid(row.Terminal.String) <= 0) {
		return sessionRec{}, "", sessionNone, "the recorded terminal is not live"
	}
	wt := worktreepaths.WorktreePath(row.Worktree.String)
	if wt == "" {
		return p.paneFallback(agent, row, sessionNone, "no worktree is recorded and the pane has no vendor CLI")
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
			return sessionRec{}, "", sessionUnknown, "the shared worktree's pane could not be read"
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
				return rec, acct, sessionFound, ""
			case sessionUnknown:
				result = sessionUnknown
			}
		}
	}
	return p.paneFallback(agent, row, result, "no session record matched the worktree and the pane has no vendor CLI")
}

// paneFallback keeps a CLI that outlived its login's record in the session reading; it never treats an unreadable process tree as empty.
func (p *Parts) paneFallback(agent string, row *db.AgentState, prior lookup, reason string) (sessionRec, string, lookup, string) {
	pid, known := p.paneCLI(agent, row.Terminal.String)
	if !known {
		return sessionRec{}, "", sessionUnknown, "the pane process tree could not be read"
	}
	if pid == 0 {
		return sessionRec{}, "", prior, reason
	}
	// A process in the pane proves a session exists, but not which conversation
	// it owns. The restart must use a session ID established independently.
	return sessionRec{Pid: pid, Status: "unknown"}, row.Account.String, sessionFound, ""
}
