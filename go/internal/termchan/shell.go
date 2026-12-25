package termchan

import (
	"database/sql"
	"fmt"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

// shell.open starts a plain login shell in an agent's worktree as a window of the terminal host, and shell.close ends it. A shell is
// watched, typed at and resized through the terminal methods like any pane, but it is the person's: it has no agent, so no input holder
// and no terminal lock stand between them and it, and no size floor (the daemon never reads its screen).

// MaxShells is the most shells open beside one agent, and the most home shells.
const MaxShells = 8

// homeShell stamps a shell opened beside no agent, in the home folder of the daemon's machine: no agent's name or key can be it.
const homeShell = "~"

func (e *Env) shells() (term.Shells, bool) {
	b := e.Backend()
	if !b.Available() {
		return nil, false
	}
	s, ok := b.(term.Shells)
	return s, ok
}

// gone is whether the machine handle is on lists its panes without it: false when it cannot say.
func (e *Env) gone(handle string) bool {
	b := e.Backend()
	if !b.Available() {
		return false
	}
	list := (&term.Term{Backend: b}).TerminalsOf(handle)
	return list != nil && !list[handle]
}

// PaneRuns is what the host says of its command windows (term.Runs.PaneRuns); nil when it is not running or cannot say.
func (e *Env) PaneRuns() map[string]term.PaneRun {
	if b := e.Backend(); b.Available() {
		if r, ok := b.(term.Runs); ok {
			return r.PaneRuns()
		}
	}
	return nil
}

// RunsAnswered is PaneRuns with whether the machine a handle is on answered (term.RunsAnswerer); nil: every one did.
func (e *Env) RunsAnswered() (map[string]term.PaneRun, func(handle string) bool) {
	b := e.Backend()
	if !b.Available() {
		return nil, nil
	}
	if a, ok := b.(term.RunsAnswerer); ok {
		return a.PaneRunsAnswered()
	}
	return e.PaneRuns(), nil
}

// Tail is the last rows a run window shows of its command's output (term.Runs.RunOutput), with the files dropped on it masked (a runner
// masks its own); nil when the host cannot say.
func (e *Env) Tail(handle string, rows int) []string {
	r, ok := e.Backend().(term.Runs)
	if !ok {
		return nil
	}
	out := r.RunOutput(handle, rows)
	if _, _, remote := e.onRunner(handle); !remote && e.Drops != nil {
		out = e.Drops.Mask(handle, out)
	}
	return out
}

// shellOf is the agent a shell pane was opened beside, "" for any other pane.
func (e *Env) shellOf(handle string) string {
	if s, ok := e.shells(); ok {
		a, _ := s.PaneShell(handle)
		return a
	}
	return ""
}

// maxCommand is the longest command shell.open runs.
const maxCommand = 4000

// runOf reads the command and block of a shell.open: ok is false for a plain shell, and one without the other is bad_request.
func runOf(params map[string]any) (command string, block cmdruns.Block, ok bool, err error) {
	c, hasCommand := params["command"]
	b := params["block"]
	if !hasCommand && b == nil {
		return "", block, false, nil
	}
	command, isText := c.(string)
	if !isText || command == "" || len(command) > maxCommand {
		return "", block, false, rpc.BadParam("a block needs a command, text of 1 to "+strconv.Itoa(maxCommand)+" characters", "command")
	}
	text, _ := b.(string) // no block is "", which is no block; a proposal's runs only at the founder's approve
	if block, ok = cmdruns.ParseBlock(text); !ok || block.Owner == cmdruns.ByProposal {
		return "", block, false, rpc.BadParam(`block is "<message id>:<n>" or "r<reply item id>:<n>"`, "block")
	}
	return command, block, true, nil
}

func (e *Env) shellOpen(_ *rpc.Conn, params map[string]any) (any, error) {
	name, _ := params["agent"].(string)
	if v, given := params["agent"]; given && v != nil && name == "" {
		return nil, rpc.BadParam("agent is a name", "agent")
	}
	command, block, running, err := runOf(params)
	if err != nil {
		return nil, err
	}
	if name == "" {
		if running {
			return nil, rpc.Refused("a command runs beside an agent: name the agent", "state", "")
		}
		return e.openHomeShell()
	}
	if !has(paths.ListAgents(e.Home), name) {
		return nil, notFound("no such agent: "+name, "agent", name)
	}
	if running && block.Owner == cmdruns.ByReply {
		if mine, err := transcript.IsReply(e.DB, name, block.Message); err != nil {
			return nil, err
		} else if !mine {
			id := strconv.FormatInt(block.Message, 10)
			return nil, notFound("no reply "+id+" of "+addr.Ref(name), "item", id)
		}
	}
	cwd, err := worktreeOf(e.DB, name)
	if err != nil {
		return nil, err
	}
	var handle string
	if running {
		handle, err = e.StartRun(name, cwd, command, block, nil)
	} else {
		handle, err = e.openShell(name, cwd)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"agent": name, "terminal": handle, "cwd": cwd, "host": e.Backend().Name()}, nil
}

// openHomeShell is shell.open with no agent: a login shell in the home folder of the daemon's machine, stamped as nobody's agent's.
func (e *Env) openHomeShell() (any, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, rpc.Refused("no home folder to open a shell in: "+err.Error(), "state", "")
	}
	handle, err := e.openShell(homeShell, home)
	if err != nil {
		return nil, err
	}
	return map[string]any{"agent": nil, "terminal": handle, "cwd": home, "host": e.Backend().Name()}, nil
}

// StartRun runs command for block in a window beside agent, in cwd, and records the run: shell.open's, and a run proposal's at the
// founder's approve, with the secrets it names (secretsPrelude). A rerun closes the block's last window; a proposal's block runs once.
func (e *Env) StartRun(agent, cwd, command string, block cmdruns.Block, secretFiles map[string]string) (string, error) {
	// one start at a time: two approves of one proposal from two connections find the first one's row, not both an empty table
	e.runStart.Lock()
	defer e.runStart.Unlock()
	host, err := e.shellHost()
	if err != nil {
		return "", err
	}
	ended := e.PaneRuns()
	prev, err := cmdruns.OfBlocks(e.DB, block)
	if err != nil {
		return "", err
	}
	for _, r := range prev {
		if r.Block != block.String() {
			continue
		}
		if block.Owner == cmdruns.ByProposal {
			return "", rpc.Refused(fmt.Sprintf("the command of proposal %08x was started already: it runs once", block.Message), "state", "")
		}
		// a rerun closes the window its block had, if that window is still the run's (pane ids start over with a tmux server)
		if h, ok := e.Backend().(term.Host); ok && ended[r.Terminal].Tag == r.Tag() {
			if r.State == "running" { // ended first: a settle between the close and the new run would tell the agent it was stopped
				if err := cmdruns.Replaced(e.DB, r, ended[r.Terminal], cmdruns.Now(), cmdruns.Telling(e.Tail)); err != nil {
					return "", err
				}
			}
			h.CloseTerminal(r.Terminal, true)
			e.closedWindow(r.Terminal)
		}
	}
	if err := e.underShellLimit(host, agent, cwd, ended); err != nil {
		return "", err
	}
	handle, _, err := e.createRun(e.DB, host, agent, cwd, command, block, secretFiles)
	return handle, err
}

// secretsPrelude is the sh lines that put each secret in the command's environment, read from its file (name to path) by the window's
// shell, which no session's sandbox confines: the value is on no command line. NAME_FILE is that file's path, for a command that takes a
// key as a path. A file it cannot read (a window opened on another computer) ends the run before the command, saying which.
func secretsPrelude(files map[string]string) string {
	var b strings.Builder
	for _, name := range slices.Sorted(maps.Keys(files)) {
		path := "'" + strings.ReplaceAll(files[name], "'", `'\''`) + "'"
		fmt.Fprintf(&b, "%s=\"$(cat -- %s && printf x)\" || { echo 'secret %s cannot be read where this window runs' >&2; exit 1; }; export %s=\"${%s%%x}\" %s_FILE=%s\n",
			name, path, name, name, name, name, path)
	}
	return b.String()
}

// RunBeside readies a person's `!` message's window beside agent, in its worktree: the worktree, the host and the shells limit are read
// here, before the transaction that writes the message, so the store's write lock waits only on the window's creation (open). open runs
// command for block, a block no run had, and records the run in q; undo closes the window when that transaction does not commit. No
// runStart: nothing else can start a block of a message not yet written.
func (e *Env) RunBeside(agent string) (open func(q db.Q, command string, block cmdruns.Block) (string, func(), error), err error) {
	cwd, err := worktreeOf(e.DB, agent)
	if err != nil {
		return nil, err
	}
	host, err := e.shellHost()
	if err != nil {
		return nil, err
	}
	if err := e.underShellLimit(host, agent, cwd, nil); err != nil {
		return nil, err
	}
	return func(q db.Q, command string, block cmdruns.Block) (string, func(), error) {
		return e.createRun(q, host, agent, cwd, command, block, nil)
	}, nil
}

// SettleRuns ends the runs whose windows are done, as the watcher's pass does: a person's message then carries a command that just ended.
func (e *Env) SettleRuns() error {
	return cmdruns.Settle(e.DB, e.RunsAnswered, cmdruns.Now(), cmdruns.Telling(e.Tail))
}

// createRun opens the run's window and writes its row in q; a row that cannot be written closes the window.
func (e *Env) createRun(q db.Q, host term.Shells, agent, cwd, command string, block cmdruns.Block, secretFiles map[string]string) (string, func(), error) {
	runner, can := host.(term.Runs)
	if !can {
		return "", nil, rpc.Refused("the terminal host ("+e.Backend().Name()+") cannot run a command", "unsupported", "")
	}
	started := cmdruns.Now()
	const keepDone = true
	handle, why := runner.CreateRun(cwd, agent+"-run", agent, cmdruns.Run{Block: block.String(), Started: started}.Tag(), secretsPrelude(secretFiles), command, keepDone)
	if handle == "" {
		return "", nil, rpc.Refused("no shell was opened: "+why, "state", "")
	}
	undo := func() {
		if h, ok := host.(term.Host); ok { // a window with no row is no run: nothing would settle it
			h.CloseTerminal(handle, true)
		}
	}
	if _, err := cmdruns.StartWith(q, block, handle, agent, command, started, secretFiles); err != nil {
		undo()
		return "", nil, err
	}
	return handle, undo, nil
}

// worktreeOf is the worktree agent's windows open in, a folder on the machine it is on (gitrun.On), or why there is none.
func worktreeOf(q db.Q, agent string) (string, error) {
	var recorded sql.NullString
	if err := q.QueryRow("SELECT worktree FROM agent_state WHERE agent = ?", agent).Scan(&recorded); err != nil && err != sql.ErrNoRows {
		return "", err
	}
	cwd := worktreepaths.RecordedPath(recorded.String)
	if cwd == "" {
		return "", notFound(addr.Ref(agent)+" has no worktree to open a shell in", "worktree", agent)
	}
	m, err := gitrun.On(cwd)
	if err != nil {
		return "", rpc.Refused("no shell was opened: "+err.Error(), "state", "")
	}
	if m == nil {
		m = gitrun.Local{}
	}
	dir, err := m.IsDir(cwd)
	if err != nil {
		return "", rpc.Refused("no shell was opened: "+err.Error(), "state", "")
	}
	if !dir {
		return "", notFound(addr.Ref(agent)+" has no worktree to open a shell in", "worktree", agent)
	}
	return cwd, nil
}

// openShell opens a plain shell beside agent in cwd.
func (e *Env) openShell(agent, cwd string) (string, error) {
	host, err := e.shellHost()
	if err != nil {
		return "", err
	}
	if err := e.underShellLimit(host, agent, cwd, nil); err != nil {
		return "", err
	}
	title := agent + "-sh"
	if agent == homeShell {
		title = "shell"
	}
	handle, why := host.CreateShell(cwd, title, agent)
	if handle == "" {
		return "", rpc.Refused("no shell was opened: "+why, "state", "")
	}
	return handle, nil
}

// shellHost is the host's shells, or why it opens none.
func (e *Env) shellHost() (term.Shells, error) {
	host, ok := e.shells()
	if !ok {
		return nil, rpc.Refused("the terminal host ("+e.Backend().Name()+") cannot open a shell", "unsupported", "")
	}
	return host, nil
}

// windowsAt is the shell and command windows of the machine cwd is on (term.WindowsReader); a host of one machine's, from ended when the
// caller read them already.
func (e *Env) windowsAt(host term.Shells, cwd string, ended map[string]term.PaneRun) (term.Windows, error) {
	if at, ok := e.Backend().(term.WindowsReader); ok {
		return at.WindowsAt(cwd)
	}
	if ended == nil {
		ended = e.PaneRuns()
	}
	w := term.Windows{Shells: map[string]string{}, Runs: ended}
	for h := range e.Backend().ListTerminals() {
		if a, _ := host.PaneShell(h); a != "" {
			w.Shells[h] = a
		}
	}
	return w, nil
}

// underShellLimit refuses a window past MaxShells beside agent on the machine cwd is on; a window kept for a finished command is not a
// shell in use. ended is the host's command windows when the caller read them already, nil to read them here.
func (e *Env) underShellLimit(host term.Shells, agent, cwd string, ended map[string]term.PaneRun) error {
	w, err := e.windowsAt(host, cwd, ended)
	if err != nil {
		return rpc.Refused("no shell was opened: "+err.Error(), "state", "")
	}
	open := 0
	for h, a := range w.Shells {
		if a == agent && !w.Runs[h].Dead {
			open++
		}
	}
	if open >= MaxShells {
		who := addr.Ref(agent) + " has"
		if agent == homeShell {
			who = "the home folder has"
		}
		return rpc.Refused(who+" "+strconv.Itoa(open)+" shells open; close one first", "state", "")
	}
	return nil
}

func (e *Env) shellClose(_ *rpc.Conn, params map[string]any) (any, error) {
	handle, _ := params["terminal"].(string)
	if handle == "" {
		return nil, rpc.BadParam("terminal is a handle", "terminal")
	}
	// A shell whose window is gone (it exited, or its run's command ended) is closed already; one its machine cannot list is not known gone.
	gone := map[string]any{"accepted": true, "said": "shell " + handle + " was already closed"}
	agent := e.shellOf(handle)
	if agent == "" {
		if e.gone(handle) {
			e.closedWindow(handle)
			return gone, nil
		}
		return nil, notFound("no shell "+handle, "terminal", handle)
	}
	h, ok := e.Backend().(term.Host)
	if !ok {
		return nil, rpc.Refused("the terminal host cannot close a shell", "unsupported", "")
	}
	if stop, _ := params["stop"].(bool); !stop {
		live, err := e.liveProposalRun(handle)
		if err != nil {
			return nil, err
		}
		if live {
			return map[string]any{"accepted": true, "said": "shell " + handle + " kept running: its run ends only by stop"}, nil
		}
	}
	if ok, why := h.CloseTerminal(handle, true); !ok {
		if e.gone(handle) { // it ended between the look and the close
			e.closedWindow(handle)
			return gone, nil
		}
		return nil, rpc.Refused("shell "+handle+" was not closed: "+why, "state", "")
	}
	e.closedWindow(handle)
	if agent == homeShell {
		return map[string]any{"accepted": true, "said": "shell " + handle + " closed"}, nil
	}
	return map[string]any{"accepted": true, "said": addr.Ref(agent) + ": shell " + handle + " closed"}, nil
}

// CloseRun closes run r's window, if the window is still that run's (pane ids start over with a tmux server): proposal.stop.
func (e *Env) CloseRun(r cmdruns.Run) error {
	handle := r.Terminal
	h, ok := e.Backend().(term.Host)
	if !ok {
		return rpc.Refused("the terminal host cannot close a window", "unsupported", "")
	}
	runs, answered := e.RunsAnswered()
	win, listed := runs[handle]
	if runs != nil && !listed && (answered == nil || answered(handle)) { // its window is gone: the run ends at the next look
		return nil
	}
	if win.Tag != r.Tag() {
		return rpc.Refused("window "+handle+" is no longer this command's", "state", "")
	}
	if err := cmdruns.KeepOutput(e.DB, r, e.Tail(handle, cmdruns.OutputRows), cmdruns.Now()); err != nil {
		return err
	}
	if ok, why := h.CloseTerminal(handle, true); !ok {
		return rpc.Refused("window "+handle+" was not closed: "+why, "state", "")
	}
	e.closedWindow(handle)
	return nil
}

// shellInput types raw bytes at a shell.
func (e *Env) shellInput(handle string, raw []byte) (any, error) {
	h := e.host()
	if !h.Backend.Available() || !h.ServesBytes() {
		return nil, rpc.Refused("the terminal host ("+h.Backend.Name()+") cannot send raw bytes", "unsupported", "")
	}
	if ok, why := h.SendBytes(handle, raw); !ok {
		return nil, rpc.Refused("nothing sent - "+why, "state", "")
	}
	return map[string]any{"accepted": true, "said": strconv.Itoa(len(raw)) + " bytes sent"}, nil
}

// shellResize sizes a shell to what its viewer draws.
func (e *Env) shellResize(handle string, cols, rows int) (any, error) {
	h := e.host()
	if ok, why := h.Resize(handle, cols, rows); !ok {
		return nil, rpc.Refused("the terminal host cannot resize it: "+why, "unsupported", "")
	}
	e.resized(handle, e.Hub.OpenAll(handle), cols, rows)
	return map[string]any{"accepted": true, "said": "terminal is " + strconv.Itoa(cols) + " by " + strconv.Itoa(rows)}, nil
}
