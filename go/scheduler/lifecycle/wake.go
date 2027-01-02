package lifecycle

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/supervisor"
)

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// shlexQuote quotes s for a POSIX shell: as it is when every character is safe, else in single quotes.
func shlexQuote(s string) string {
	if s == "" {
		return "''"
	}
	if shellSafe.MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'"'"'`) + "'"
}

// RestartNotice is what a restarted agent opens with: a separator line the person at its terminal sees, with what changed (changed,
// in the launch's words: "model changed (opus-5-5 -> sonnet-5-5)") and who asked, then who restarted it and how, and the settings it was
// restarted to apply. A restart usually means something went wrong, so it is told to retry that.
func RestartNotice(by string, resumed bool, settings []string, changed string) string {
	who := addr.Ref(by)
	line := "---------- restarted"
	if changed != "" {
		line += ": " + changed + ","
	}
	line += " by " + who + " ----------"
	applying := ""
	if len(settings) > 0 {
		applying = " to apply changed settings: " + strings.Join(settings, ", ")
	}
	how := "fresh"
	if resumed {
		how = "resumed"
	}
	return fmt.Sprintf("%s\nRestarted by %s (%s)%s. If something was going wrong before this, retry it.", line, who, how, applying)
}

// WakePromptIn is what wake_prompt is given beyond the agent and whether it resumed.
type WakePromptIn struct {
	WasClosed      bool
	MovedTo        string
	Cold           bool
	MoveWhy        string // why it moved, as the sentence opens: "" is its account's usage limit
	ContextFull    bool   // the last session ended with its context full
	CompactAsked   bool   // the last session ended because someone asked to compact it
	Waiting        string // what was waiting for a resume, "" for none
	WaitingRequest int64  // request carried by Waiting, if any
	WallCut        bool   // a wall closed the session mid-work with its conversation kept (wallCutKey)
	RestartNote    string
	ToolNote       string // ToolMoveNotice, for a start on a new tool
}

func joinNonEmpty(parts ...string) string {
	var out []string
	for _, p := range parts {
		if p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, "\n\n")
}

// WakePrompt is what an agent is told when it comes back. A resume is started for a message and is handed that message, nothing else; a
// fresh start is handed it last, after where to find its context.
// One a person asked for, with nothing waiting, is handed nothing: the prompt file is empty, which the launch still takes (that is how a
// launch is known to be ours) and starts no turn from. A resumed session already holds everything it knew, so it is told where it is
// rather than what it did. One that was parked is given its handoff here; one started fresh gets it in its system prompt, and is told
// which. A session that has no record is told so.
func (m *Manager) WakePrompt(agent string, resumed bool, in WakePromptIn) (text string, err error) {
	defer catch(&err)
	var parts []string
	record := ""
	if in.RestartNote != "" && !resumed {
		parts = append(parts, in.RestartNote)
	}
	if in.ToolNote != "" && !resumed {
		parts = append(parts, in.ToolNote)
	}
	switch {
	case resumed && in.WallCut:
		where := "The limit has reset"
		return joinNonEmpty(in.RestartNote, where+"; your last turn stopped on its account's limit. Carry on where you stopped.", in.Waiting), nil
	case resumed:
		return joinNonEmpty(in.RestartNote, in.Waiting), nil
	case in.MovedTo != "":
		// A move is not a close. Its handoff was taken as its session ended, and the launch has already put it in this session's system prompt.
		why := in.MoveWhy
		if why == "" {
			why = "Your account was at or near its usage limit"
		}
		line := fmt.Sprintf("%s, so this session was started on %s.", why, in.MovedTo)
		parts = append(parts, line+" Your handoff is in your system prompt above; start from there.")
	case in.Cold:
		// The handoff is in the system prompt, and carries the transcript's path: nothing more is appended for it below.
		record = must(db.GetHandoff(m.Q, agent))
		parts = append(parts, "Your session was closed while idle and this is a fresh one. Your handoff is in your system prompt above; pick the task back up from it.")
	case in.WasClosed:
		// Taking the parked branch here would tell an agent that was never parked that its context was cleared.
		record = must(db.GetHandoff(m.Q, agent))
		if record != "" && in.ContextFull {
			parts = append(parts, "Your context was full, so this is a fresh session. Your handoff is in your system prompt above.")
		} else if record != "" && in.CompactAsked {
			parts = append(parts, "A compaction was asked for, so this is a fresh session. Your handoff is in your system prompt above.")
		} else if record != "" {
			parts = append(parts, "Your session could not be resumed, so this is a fresh one. Your handoff is in your system prompt above.")
		} else {
			parts = append(parts, "Your session could not be resumed, so this is a fresh one. There is no handoff.")
		}
	default:
		parts = append(parts, "You were parked; this is a fresh session and your context is empty. Your handoff record follows. If it names a request or task, carry on with it; if it says none, wait - the next item is typed to you when it comes.")
		record = must(db.GetHandoff(m.Q, agent))
		if record != "" {
			parts = append(parts, record)
		}
	}
	if record == "" {
		// Nothing carried the request or the transcript, so this says both, finding the path by the session's id when the status names none.
		session, path := m.Handoff.PreviousSession(m.Q, agent, m.Agents.CurrentAccount(m.Q, agent))
		if in.MovedTo == "" {
			parts = append(parts, m.Handoff.RequestLine(m.Q, agent))
		}
		if path != "" {
			parts = append(parts, fmt.Sprintf("Your previous session is %s, recorded at %s\nGrep it for what you need - do not read it whole, it is a JSONL transcript with every tool result in it, and reading it back would undo the point of parking you.", session, path))
		} else if in.MovedTo == "" {
			parts = append(parts, "Your previous session's transcript could not be found.")
		}
		if in.MovedTo == "" {
			parts = append(parts, m.whereToLook(agent))
		}
	}
	if note := m.movedNote(agent); note != "" {
		parts = append(parts, note)
	}
	if line := must(supervisor.DeliveredCurrentLine(m.Q, agent, in.WaitingRequest)); line != "" {
		parts = append(parts, line)
	}
	if in.Waiting != "" {
		parts = append(parts, "This is what woke you; take it first:\n\n"+in.Waiting)
	}
	return strings.Join(parts, "\n\n"), nil
}

// lookAtMax is how many of its open tasks a fresh session with no record is pointed at.
const lookAtMax = 10

// whereToLook is what a fresh session with no record runs to see where it was: each open task it acts on, then its inbox.
func (m *Manager) whereToLook(agent string) string {
	tasks := must(db.OpenTasksOf(m.Q, agent))
	var cmds []string
	for _, t := range tasks[:min(len(tasks), lookAtMax)] {
		cmds = append(cmds, fmt.Sprintf("`hl task show T%d`", t.ID))
	}
	if more := len(tasks) - lookAtMax; more > 0 {
		cmds = append(cmds, fmt.Sprintf("(%d more in `hl task list`)", more))
	}
	cmds = append(cmds, "`hl inbox`")
	return "Run " + strings.Join(cmds, ", ") + " to see where you were before carrying on."
}

// StartCause is what a start for waiting work is recorded as: the contract's word for work arriving for a closed agent.
const StartCause = "start"

// StartForWork gives an agent somewhere to run, because work is waiting for it. Counted against the same streak a failed wake is: a repo
// that will never check out would otherwise be retried every tick for ever. At verdict.MaxTries it stalls and says so.
func (m *Manager) StartForWork(agent string) (said string, err error) {
	defer catch(&err)
	check(db.HoldHead(m.Q, agent))
	row := must(db.GetAgentState(m.Q, agent))
	if m.ResumableWithoutTerminal(row) {
		// The caller wakes it, opening the terminal and resuming the session; starting it here would lose that.
		return addr.Ref(agent) + ": closed with a session to resume - a wake brings it back", nil
	}
	repo := m.Agents.RepoOf(agent)
	if repo == "" {
		w := "work"
		if asked := len(must(db.QueuedFor(m.Q, agent))); asked > 0 {
			w = fmt.Sprintf("%d request(s)", asked)
		}
		return fmt.Sprintf("%s: %s waiting and it has no terminal - give its workspace a folder, or start it by hand (t)", addr.Ref(agent), w), nil
	}
	why, passed := m.loadHeld(agent)
	defer passed()
	if why != "" {
		return fmt.Sprintf("%s: not started - %s", addr.Ref(agent), why), nil
	}
	if w := m.Launch.WorkspaceWait(m.Q, agent); w != nil && !must(db.PersonMovedUnstarted(m.Q, agent)) {
		return fmt.Sprintf("%s: not started - %s", addr.Ref(agent), DescribeWakeWait(w)), nil
	}
	// With no room `hl launch` would refuse in the new terminal, and the refusal would count against the agent though it is the accounts
	// that are full.
	if !m.Launch.ChooseAccount(m.Q, agent) {
		return fmt.Sprintf("%s: not started - %s", addr.Ref(agent), m.Launch.NoRoom(agent)), nil
	}
	// Each waiting message can ask for a start while the last one's session is still coming up: one start at a time, and a start that
	// lost the race finds the terminal the winner opened.
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		return addr.Ref(agent) + ": a start or wake is under way - not starting twice", nil
	}
	defer release()
	if why, err := m.settleBeforeAction(agent); err != nil || why != "" {
		return addr.Ref(agent) + ": " + why, err
	}
	if end := must(sessionstate.CurrentEnd(m.Q, agent)); end != nil && end.Step == "starting" && end.Next == "nothing" {
		return addr.Ref(agent) + ": " + m.stopStartingEnd(agent, *end), nil
	}
	if m.stillEnding(agent) {
		return addr.Ref(agent) + ": " + StillEndingWhy, nil
	}
	row = must(db.GetAgentState(m.Q, agent))
	if pane, _ := row.Session(); pane != "" || m.ResumableWithoutTerminal(row) {
		return addr.Ref(agent) + ": started already - not starting twice", nil
	}
	if row != nil && row.State == states.Stalled && row.StopTries >= verdict.MaxTries {
		return fmt.Sprintf("%s: not started again - %d attempts have failed", addr.Ref(agent), row.StopTries), nil
	}
	// Its own worktree, with its branch checked out (Desks). Without a pool: the worktree its row records while it is there, else
	// a spawn, which says why it cannot start.
	wt, gone := "", ""
	var started *claimStart
	if m.Desks != nil {
		recorded := ""
		if row != nil {
			recorded = m.Spawn.WorktreePath(row.Worktree.String)
		}
		if wt, gone, started = m.takeDesk(agent); wt == "" && gone == "" {
			wt = recorded
		}
	} else if row != nil {
		wt = m.Spawn.WorktreePath(row.Worktree.String)
	}
	// ok is StartIn/Spawn's own answer, not re-derived from the row: they confirm a session actually started now, so a terminal left
	// standing with nothing in it counts as the failed wake it is.
	var ok bool
	switch {
	case gone != "":
		said = gone
	case wt != "":
		cmd, cerr := m.Launch.CommandFor(agent, "", StartCause, "")
		check(cerr)
		ok, said, err = m.Spawn.StartIn(agent, wt, cmd)
	default:
		ok, said, err = m.Spawn.SpawnWith(agent, realpath(expandUser(repo)), SpawnOpts{Why: StartCause})
	}
	// A start that could not be tried (git cannot run, no descriptors) is no failed start of the agent's own: it is not counted.
	check(err)
	if !ok && hold.Waiting(said) {
		m.undoStart(started)
	}
	if !ok {
		said = m.waitIfHeld(agent, said)
	}
	first := strings.SplitN(said, "\n", 2)[0]
	if !ok && hold.Waiting(said) {
		m.Log("  %s: %s", agent, first)
		return fmt.Sprintf("%s: waits - %s", addr.Ref(agent), first), nil
	}
	if ok {
		ev := []db.KV{{K: "repo", V: repo}}
		if head := must(db.HeadOfQueue(m.Q, agent, 0)); head != nil {
			ev = append(ev, db.KV{K: "request_id", V: head.ID}) // the work that was waiting
		}
		must(db.AddEvent(m.Q, agent, "started_for_work", ev...))
		m.Log("  %s: started in %s - work was waiting for it", agent, repo)
		return fmt.Sprintf("%s: started for work waiting - %s", addr.Ref(agent), first), nil
	}
	m.Log("  %s: could not start for waiting work: %s", agent, first)
	if stopped, raised := m.stop(agent, sessionstate.Cause{Kind: verdict.StuckStart, What: StartStall, Why: first}); raised {
		m.Log("  %s: STALLED after %d failed starts", agent, stopped.StopTries)
		if m.OnStartStall != nil {
			m.OnStartStall(m.Q, agent, first)
		}
	}
	return fmt.Sprintf("%s: could not be started - %s", addr.Ref(agent), first), nil
}

func (m *Manager) writeWakePrompt(agent, text, suffix string) (string, error) {
	d := filepath.Join(m.Home, "wake")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(d, agent+"."+suffix)
	return p, os.WriteFile(p, []byte(addr.RenderFor(m.Q, agent, text)), 0o644)
}

// WakeOpts say why and how a session is brought back. Force is a human asking for the session: a closed agent is brought back with
// nothing waiting for it. Warm resumes the session whatever its prompt cache says. Cause is what the start is recorded as ("wake",
// "fresh close" or "move" when empty). RestartedBy names who asked for a restart: the session's first prompt says so. MovedTo names the
// account this wake starts the agent on when it is not the one the last session was on. Person is a start a person pressed, not a restart
// the daemon owes nor a tick's wake: a paused or walled account sends it to one with room at once.
type WakeOpts struct {
	Force, Warm bool
	Person      bool
	Cause       string
	RestartedBy string
	Quiet       bool // RestartOpts.Quiet
	Applying    []string
	MovedTo     string
}

// WakeAgent hands a cleared agent back its own handoff so it can carry on. The agent kept its account across the park, and the handoff is
// what it knows when it wakes. A closed agent has no terminal; a new one is opened for it in its worktree.
func (m *Manager) WakeAgent(agent string, o WakeOpts) (ok bool, said string, err error) {
	defer catch(&err)
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		// A human's key and a tick can both land here, and this one holds the terminal for as long as a session takes to appear.
		return false, TypingElsewhere + "; not waking twice", nil
	}
	defer release()
	if why, err := m.settleBeforeAction(agent); err != nil || why != "" {
		return false, why, err
	}
	ok, said = m.wakeAgent(agent, o)
	return ok, said, nil
}

// liveSessionsSettled reads the process table again after a pause while it misses.
func (m *Manager) liveSessionsSettled() (map[string]int, bool) {
	for _, pause := range TableRetryPauses {
		if s, ok := m.Observe.LiveSessions(); ok {
			return s, true
		}
		m.sleep(pause)
	}
	return m.Observe.LiveSessions()
}

func newHandoffID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *Manager) wakeAgent(agent string, o WakeOpts) (bool, string) {
	if m.stillEnding(agent) {
		return false, StillEndingWhy
	}
	end, why := m.prepareEndStart(agent)
	if why != "" {
		return false, why
	}
	if end != nil && end.Step != "starting" {
		return false, "its session is still ending"
	}
	if end != nil && end.Step == "starting" && end.Next == "nothing" {
		_, status := m.termSession(agent)
		unopened := status == "" && end.LaunchRev == 0
		said := m.stopStartingEnd(agent, *end)
		if !o.Person || !unopened || must(sessionstate.CurrentEnd(m.Q, agent)) != nil {
			return false, said
		}
		end = nil
	}
	handle := must(db.Terminal(m.Q, agent))
	row := must(db.GetAgentState(m.Q, agent))
	closed := row.Closed()
	// A closed session's pane was closed with it; the wake opens a new terminal in the worktree the agent kept.
	wt := ""
	if row != nil {
		wt = m.keptWorktree(row)
	}
	if !m.Term.Available() || !(handle != "" || (closed && wt != "")) {
		return false, "no terminal to wake"
	}
	switch {
	case closed:
		check(db.HoldHead(m.Q, agent))
		return m.wakeClosed(agent, row, wt, o, end)
	case must(db.GetHandoff(m.Q, agent)) == "":
		return false, "no handoff to resume from"
	}
	// Nothing is typed at a session that runs: a handoff closes it and the wake starts a new one from the record.
	return false, "its session is still running; a handoff closes it and the wake starts a new one"
}

// personHead is the person's message the agent would wake for, else nil: the head of its queue when it passes the pause (the founder's, or
// a task task.send_now let go), or else the founder's oldest message not yet shown to it (a say is never a head, so it is looked for on
// its own).
func (m *Manager) personHead(agent string) *db.Request {
	if head, err := m.Delivery.EffectiveHead(m.Q, agent); err == nil && head != nil && must(db.PassesPause(m.Q, head)) {
		return head
	}
	if rows, err := db.FounderPending(m.Q, agent); err == nil && len(rows) > 0 {
		return rows[0]
	}
	return nil
}

// continuesWork is whether a wake of the closed agent carries on a handoff, restart or move rather than starting new work, which the
// load hold is for: one still owed or waiting for its note, a close while a handoff's note wait counted, or the park a completed handoff left. The handoff
// record is not a sign of it: every close keeps one.
func (m *Manager) continuesWork(agent string, row *db.AgentState) bool {
	if row == nil {
		return false
	}
	if m.restartOwed(agent, row) != nil || m.moveOwed(agent, row) != nil {
		return true
	}
	if _, ok := must2(db.CloseOwedHandoff(m.Q, agent, m.now(), row.ClosedAt.Int64)); ok {
		return true
	}
	if row.State != states.Parked {
		return false
	}
	h := must(db.LatestHandoff(m.Q, agent))
	return h != nil && h.Step == "released" && h.Updated+db.NoteWaitStaleS >= row.ClosedAt.Int64
}

// takeDesk is agent's own worktree to start in (Desks.Take over its workspace's folder), and why there is none. "" with no why: it has
// no workspace folder, and starts where its row says.
type claimStart struct {
	task, claim, at int64
	moveSay         int64
}

func (m *Manager) undoStart(start *claimStart) {
	if start != nil {
		if start.moveSay != 0 {
			withdrawn, err := db.TakeBackSay(m.Q, start.moveSay)
			check(err)
			if !withdrawn {
				say := must(db.GetRequest(m.Q, start.moveSay))
				if say != nil && say.DeliveredAt.Valid {
					return
				}
			}
		}
		check(workrefs.Unstart(m.Q, start.task, start.claim, start.at))
	}
}

func (m *Manager) takeDesk(agent string) (desk, why string, start *claimStart) {
	task, held, err := db.CurrentTask(m.Q, agent)
	check(err)
	var claim int64
	if held && task != 0 {
		row, readErr := db.GetTask(m.Q, task)
		check(readErr)
		if row != nil && !row.Ended() {
			claim = row.Claim
		} else {
			held = false
		}
	}
	at := m.now()
	if held && task != 0 && must(workrefs.Unstarted(m.Q, task, claim)) {
		start = &claimStart{task: task, claim: claim, at: at}
	}
	repo := m.Agents.RepoOf(agent)
	if repo == "" {
		if held && task != 0 {
			check(workrefs.Start(m.Q, task, claim, agent, at))
		}
		return "", "", start
	}
	pin, owed := m.pinOwed(agent)
	var t worktreepool.Taken
	if owed { // a task that moved here starts at the commit its work was copied at, never at the default branch
		t, why, err = m.Desks.TakeAt(agent, expandUser(repo), worktreepool.PinAt{Ref: pin.Ref, SHA: pin.SHA, Keep: pin.Keep, Edits: pin.Edits, EditsRef: pin.EditsRef})
	} else {
		t, why, err = m.Desks.TakeFrom(agent, expandUser(repo), "") // its links are resolved on its machine
	}
	check(err)
	if hold.WaitingOnDevice(why) { // its project's machine cannot be reached: a wait, not a failed start
		return "", why, nil
	}
	if why != "" {
		why = fmt.Sprintf("%s: no worktree to start in - %s", addr.Ref(agent), why)
		must(db.AddEvent(m.Q, agent, db.NoWorktree, db.KV{K: "why", V: why}))
		m.refreshView(agent)
		return "", why, nil
	}
	if owed && t.Repo != "" {
		start = nil
		if must(workrefs.Unstarted(m.Q, pin.Task, pin.Claim)) {
			start = &claimStart{task: pin.Task, claim: pin.Claim, at: at}
			if note := m.taskMoveNote(pin, t.EditsFailed); note != "" {
				start.moveSay = must(db.AddRequest(m.Q, db.NewRequest{Requester: db.NoticeRequester, Target: agent, Kind: "say", Body: fmt.Sprintf("T%d: %s", pin.Task, note)}))
				_, err := db.MarkSendNow(m.Q, start.moveSay)
				check(err)
			}
		}
		m.notePinStart(agent, pin, t, at)
	} else if held && task != 0 {
		check(workrefs.Start(m.Q, task, claim, agent, at))
	}
	for _, s := range append(t.Said, takeBeside(m.Desks, m.Roster, agent, t.Branch)...) {
		m.Log("  %s: %s", agent, s)
	}
	return t.Path, "", start
}

// pinOwed is the pin agent's current task owes its start: the commit the claim before it left off at, when this claim has not been
// started at it yet (workrefs.PinOwed).
func (m *Manager) pinOwed(agent string) (workrefs.Pin, bool) {
	task, held, err := db.CurrentTask(m.Q, agent)
	check(err)
	if !held || task == 0 {
		return workrefs.Pin{}, false
	}
	pin, owed, err := workrefs.PinOwed(m.Q, task)
	if errors.Is(err, sql.ErrNoRows) { // the task closed meanwhile
		return workrefs.Pin{}, false
	}
	check(err)
	return pin, owed
}

// notePinStart records that the claim started at its pin, so a later start does not reset it again. A runner reports after opening.
func (m *Manager) notePinStart(agent string, pin workrefs.Pin, t worktreepool.Taken, at int64) {
	check(workrefs.StartPinned(m.Q, pin, at, t.Node, agent, t.Repo))
}

// recordUnlessKept takes the handoff record of session unless agent has one; gapped opens the log line for a record with gaps.
func (m *Manager) recordUnlessKept(agent, session, gapped string) {
	if must(db.GetHandoff(m.Q, agent)) != "" {
		return
	}
	if gaps := must(m.Handoff.Record(m.Q, agent, session)); len(gaps) > 0 {
		m.Log("  %s: %s (could not read %s)", agent, gapped, strings.Join(gaps, ", "))
	}
}

// freshFrom takes the handoff record of the closed session and lets go of its id, so the wake starts a new session with the record.
func (m *Manager) freshFrom(agent, session string) {
	if gaps := must(m.Handoff.Record(m.Q, agent, session)); len(gaps) > 0 {
		m.Log("  %s: handoff with gaps (could not read %s)", agent, strings.Join(gaps, ", "))
	}
	check(sessionstate.ForgetConversation(m.Q, agent))
}

// startTerms is how a wake of a closed agent goes, once a restart owed to it is counted in.
type startTerms struct {
	fresh, force, warm, quiet bool
	cause, restartedBy        string
}

// owedStart finishes the restart that closed the agent with this wake, as it was asked: same conversation unless it was fresh, same
// requester. A person's own force is not made to wait; wait says why any other is.
func (m *Manager) owedStart(agent string, row *db.AgentState, o WakeOpts) (terms startTerms, wait string) {
	terms = startTerms{force: o.Force, warm: o.Warm, quiet: o.Quiet, cause: o.Cause, restartedBy: o.RestartedBy}
	owed := m.restartOwed(agent, row)
	if owed == nil {
		return terms, ""
	}
	var left int64
	if !o.Force {
		var err error
		left, err = m.RestartRetryWait(agent, row, m.now())
		check(err)
	}
	if left != 0 {
		return terms, "its restart failed; trying again shortly"
	}
	terms.fresh, _ = owed["fresh"].(bool)
	by, _ := owed["by"].(string)
	cause, _ := owed["cause"].(string)
	cold, _ := owed["cold_by_policy"].(bool)
	quiet, _ := owed["quiet"].(bool)
	terms.quiet = terms.quiet || quiet
	terms.force, terms.warm = true, !terms.fresh && (!cold || !m.cacheExpiredAt(agent, row.ResumeSession.String, m.now()))
	if terms.restartedBy == "" {
		terms.restartedBy = by
	}
	if terms.cause == "" {
		terms.cause = cause
	}
	return terms, ""
}

// wakeClosed brings a closed agent back: its shell is put back into the session, resuming the same one first (which is what makes
// closing cheap) and a fresh start the fallback, not the plan. Three steps: fresh or resume (freshOrResume), then the account it lands
// on (wakeAccount), then the launch.
func (m *Manager) wakeClosed(agent string, row *db.AgentState, wt string, o WakeOpts, end *sessionstate.End) (bool, string) {
	// The load holds the daemon's own wakes; one a person asked for, a restart, or one that continues work already begun goes.
	// Only these go past the machine's CPU limit at the launch too: an agent's forced wake the limit refuses there waits.
	goesPast := o.Person || m.continuesWork(agent, row)
	var why string
	var passed func()
	if goesPast {
		passed = m.passLoad(agent)
	} else {
		why, passed = m.loadHeld(agent)
	}
	defer passed()
	if why != "" && !o.Force {
		return false, why
	}
	owed, wait := m.owedStart(agent, row, o)
	if wait != "" {
		return false, wait
	}
	restartFresh, force, warm, cause, restartedBy := owed.fresh, owed.force, owed.warm, owed.cause, owed.restartedBy
	o.Quiet = owed.quiet
	// Before anything is typed: an agent row that will not read is this agent's config error, which the callers stall by name.
	if err := m.Agents.ReadConfig(agent); err != nil {
		panic(&ConfigError{err})
	}
	// A handoff that asked for the agent's note and was closed before it went on goes on here, however late the wake: this wake is its
	// new session, given the record with the note in it. It is taken at once, so the note wait ends now and nothing reads it as still
	// writing while the wake waits.
	note := m.owedNote(agent, row, o)
	if note.owes {
		force = true
		row = m.takeHandoffOwed(agent, row)
	}
	// A closed agent is brought back for a message. With none, there is nothing to tell it and no reason to spend a session on it; the
	// message that arrives is what wakes it. A move is the exception: the agent was mid-work and its handoff is what it is started with.
	if o.MovedTo == "" && !force && !m.waitingFor(agent) {
		return false, NothingWaiting
	}
	if w := m.Launch.WorkspaceWait(m.Q, agent); w != nil && !must(db.PersonMovedUnstarted(m.Q, agent)) {
		return false, m.Launch.DescribeWakeWait(w) // before any move: no account frees a workspace's own cap
	}
	if w := m.runnerWait(agent); w != "" {
		return false, w // before any move or desk: the conversation is on that runner
	}
	if w := m.deviceWait(agent); w != "" {
		return false, w // before anything is chosen, held or written: no account or desk changes what its machine can take
	}
	s := m.freshOrResume(agent, row, o, restartFresh, warm, note)
	if cause == "" {
		cause = s.Cause
	}
	row, session := m.takeFresh(agent, row, s)
	at, wait := m.wakeAccount(agent, row, session, s, o)
	if wait != "" {
		return false, wait
	}
	// Asked before the desk, so a wait leaves the task unstarted.
	if why := m.resumeSignedOut(agent, at.session, at.to, s.Why); why != "" {
		return false, why
	}
	var started *claimStart
	if m.Desks != nil {
		desk, why, took := m.takeDesk(agent)
		started = took
		if hold.WaitingOnDevice(why) {
			m.wakeDropped(agent, why)
			return false, why
		}
		if why != "" {
			return false, why
		}
		if desk != "" {
			wt = desk
		}
		// The repository is there now: a task whose branch has not reached this machine waits, its start given back, and the wake that
		// brings the branch (its fetch ends in ActNow) starts it.
		// A person's wake or restart goes on, the task left out of its prompt.
		if w := m.Delivery.BranchWait(m.Q, agent); w != "" && !o.Person && restartedBy == "" {
			m.undoStart(started)
			m.wakeDropped(agent, w)
			return false, w
		}
	}
	cold := at.to == "" && s.Why == freshTooBig
	if cold && cause == "" {
		cause = CacheExpiredCause
	}
	c := closed2{force, s.Warm, cause, restartedBy, at.to, at.move, cold, o.Applying, started, o.Quiet, end}
	return m.launchClosed(agent, row, wt, at.session, c)
}

// resumeSignedOut is the wait of a resume whose account is signed out: it keeps its account, with nowhere else to go, and waits for the
// sign-in instead of launching into it.
func (m *Manager) resumeSignedOut(agent, session, movingTo, why string) string {
	if movingTo != "" || session == "" || why == freshTooBig {
		return ""
	}
	const resuming = true
	return m.Launch.SignedOut(agent, m.Launch.AccountFor(m.Q, agent, resuming))
}

// waitedOn is the account a wake found cannot take the agent now, for Place to leave out: its own reading of a wall or a pause may differ
// from the pick's.
func waitedOn(w *WakeWait) map[string]string {
	if w.Account == "" {
		return nil
	}
	return map[string]string{w.Account: DescribeWakeWait(w)}
}

// moveElsewhere moves a closed agent off the account its session is tied to, and the wake that follows starts on `to`, fresh from the
// handoff the close took: the prompt cache is per account, so the session would be read cold there. why is what the log says the agent was stuck on. moved is
// false when the handoff could not be read whole: it is the fallback should the resume fail, so the agent stays and the wake goes on
// waiting.
func (m *Manager) moveElsewhere(agent, session, to, why string) (kept string, moved bool) {
	m.holdSlot(agent, to)
	hid := newHandoffID()
	deadline := m.now() + states.HandoffDeadlineS
	var missing []string
	if must(db.GetHandoff(m.Q, agent)) == "" {
		missing = must(m.Handoff.Record(m.Q, agent, ""))
	}
	if len(missing) > 0 {
		gap := "could not read " + strings.Join(missing, ", ")
		check(db.FinishedHandoff(m.Q, hid, agent, session, "pinned", deadline, "degraded", clip300(gap)))
		m.stop(agent, sessionstate.Cause{Kind: verdict.StuckHandoff, What: HandoffStall, Why: gap})
		m.Log("  %s: handoff degraded (%s); keeping the resume id", agent, gap)
		must(db.AddEvent(m.Q, agent, usage.HoldDroppedKind, db.KV{K: "why", V: gap}))
		return "", false
	}
	check(db.FinishedHandoff(m.Q, hid, agent, session, "pinned", deadline, "done", ""))
	check(sessionstate.Ended(m.Q, agent, "", "its handoff was released"))
	m.Log("  %s: %s - starting fresh from its handoff on %s", agent, why, to)
	return "", true
}

// holdSlot counts agent on acct from now, under the placement lock, so a pick made meanwhile sees it there.
func (m *Manager) holdSlot(agent, acct string) {
	defer m.Launch.Placing()()
	check(holdOn(m.Q, agent, acct, db.KV{K: "source", V: "move"}))
}

// recordMove writes a move this wake makes, once the launch on `to` has happened: a wake that gives up before it has moved nobody.
// more carries resumed: whether that launch resumed the session, so the conversation went along.
func (m *Manager) recordMove(agent, from, to, trigger, reason string, more ...db.KV) {
	m.movedAccount(agent, from, to, trigger, reason, more...)
	m.Agents.MeasureBegin(m.Q, agent, to)
}

// movedAccount writes the one moved_account event of a move, its reason the sentence a person reads (moveReason).
func (m *Manager) movedAccount(agent, from, to, trigger, reason string, more ...db.KV) {
	kv := append([]db.KV{{K: "from", V: from}, {K: "to", V: to}, {K: "trigger", V: trigger}, {K: "reason", V: reason}}, more...)
	must(db.AddEvent(m.Q, agent, "moved_account", kv...))
}

// resumedSince is whether a wake launched after the wake event lastWake resumed the agent's session.
func (m *Manager) resumedSince(agent string, lastWake int64) bool {
	id, p, ok := must3(db.LastEvent(m.Q, agent, "wake"))
	if !ok || id <= lastWake {
		return false
	}
	s, _ := p["resumed_session"].(string)
	return s != ""
}

// moveFailed is the chat's line for a move that will not happen; it is not tried again.
func (m *Manager) moveFailed(agent, to, why string) {
	_, _ = db.AddEvent(m.Q, agent, db.MoveFailedKind, db.KV{K: "to", V: to}, db.KV{K: "reason", V: why})
	m.refreshView(agent)
	m.Log("  %s: the move to %s did not happen - %s", agent, to, why)
}

// ResumeMaxContext is the most context a resume the prompt cache cannot serve is worth: its turns read it all again, which costs less than
// a fresh start finding its way from the handoff only below it (states.ResumeMaxContext says how it was measured). Past it, a fresh start.
const ResumeMaxContext = states.ResumeMaxContext

// carried is the session a wake past the cache, or a move, resumes: "" when its context is past ResumeMaxContext (handoff.StartsFresh).
func (m *Manager) carried(agent, session string) string {
	if used, ok := m.Handoff.ContextUsed(m.Q, agent, session); handoff.StartsFresh(used, ok) {
		return ""
	}
	return session
}

func clip300(s string) string {
	if r := []rune(s); len(r) > 300 {
		return string(r[:300])
	}
	return s
}

type closed2 struct {
	force, warm        bool
	cause, restartedBy string
	movedTo            string    // the account it starts on when not its own
	move               *wakeMove // the move this wake made: its moved_account is written at the launch
	cold               bool      // too_big_to_read: a fresh start, the record taken from the session on the row
	applying           []string
	started            *claimStart
	quiet              bool
	end                *sessionstate.End
}

// moveWhy is WakePromptIn.MoveWhy: the reason of the move this wake made, "" for none or the usage limit.
func (c closed2) moveWhy() string {
	if c.move == nil {
		return ""
	}
	return c.move.why
}

// wakeCause is what a wake nobody gave a cause records its start as: a move, else what ended the last session - a context-full
// handoff, a fresh close - else "wake".
func (m *Manager) wakeCause(agent string, row *db.AgentState, movedTo string) string {
	if movedTo != "" {
		return "move"
	}
	at := func(kind string) int64 { // the latest event of kind, if it is at or after the close; else -1
		at, ok := must2(db.LastEventTS(m.Q, agent, kind))
		if !ok || at < row.ClosedAt.Int64 {
			return -1
		}
		return at
	}
	var parkedFor any
	if at("park") >= 0 {
		_, p, _ := must3(db.LastEvent(m.Q, agent, "park"))
		parkedFor = p["kind"]
	}
	switch fresh := at("fresh_close"); {
	case fresh >= 0:
		return "fresh close"
	case parkedFor == "context":
		return "context_full"
	case parkedFor == states.CompactAskedKind:
		return states.CompactAskedKind
	case parkedFor == states.FreshTaskKind:
		return states.FreshTaskKind
	}
	return "wake"
}

// launchClosed relaunches a closed agent: a launch command typed at the shell its last session left, or run in a new terminal.
func (m *Manager) launchClosed(agent string, row *db.AgentState, wt, session string, c closed2) (bool, string) {
	closed := true
	why0 := c.cause
	if why0 == "" {
		why0 = m.wakeCause(agent, row, c.movedTo)
	}
	base, err := m.Launch.CommandFor(agent, c.movedTo, why0, c.restartedBy)
	check(err)

	// Resuming the session is what makes closing cheap, so it is tried first - but a resume can be the very thing that fails: an id whose
	// transcript was pruned, or a worktree moved out from under it, gives a launch that refuses every time it is retried. A fresh start in
	// the same worktree loses the context and keeps the agent, which is the better of the two ends this can have. The wake prompt travels
	// as the session's own first prompt, in a file the launch reads and deletes: typed at the terminal instead, it lands in a bare shell
	// whenever the session dies first, and the shell runs it line by line.
	resumed, foreign, taken := false, false, false
	var why string

	// runningElsewhere is (foreign, why, found). Unreadable is not "none": typing over a session that might be there reaches it as a
	// prompt, so it is refused the same way and for the same reason it is not blamed on the agent's own streak.
	runningElsewhere := func() (bool, string, bool) {
		sessions, ok := m.liveSessionsSettled()
		if !ok {
			return true, Unconfirmed, true
		}
		if sessions[agent] != 0 {
			return !taken, "a session it did not start is running", true
		}
		// The table lists none. Its one failure that matters is a live session missing from it, so the screen is asked too: a launch line
		// typed at a drawn session is a prompt to it.
		if h := must(db.Terminal(m.Q, agent)); h != "" && m.Delivery.SessionStillDrawn(h) {
			return true, StillDrawn, true
		}
		return false, "", false
	}

	// Past the cache's life a resume reads the whole transcript again, worth it up to ResumeMaxContext; past that a fresh start costs the
	// handoff, and the record stays on the row for the launch to inject.
	cold := c.cold
	// took is a record a wake took for this session and handed to no session yet, kept across the ticks a wake waits through.
	tookFor, _ := must2(db.Meta(m.Q, coldTookKey(agent)))
	took := cold && session != "" && tookFor == session
	if cold && must(db.GetHandoff(m.Q, agent)) == "" {
		// The close that would have taken it failed, and the snapshot no longer names the session; the id on the row still does.
		gaps := must(m.Handoff.Record(m.Q, agent, session))
		took = true
		check(db.SetMeta(m.Q, coldTookKey(agent), session))
		if len(gaps) > 0 {
			w := "could not read " + strings.Join(gaps, ", ")
			// "handoff" must stay out of the activity kinds: this is Handline's own bookkeeping about a failed take, not the agent doing
			// anything, and counting it would read a dead cache warm.
			must(db.AddEvent(m.Q, agent, "handoff", db.KV{K: "degraded", V: true}, db.KV{K: "session", V: nilIfEmpty(session)}, db.KV{K: "why", V: w}))
			m.Log("  %s: cold wake handoff degraded (%s)", agent, w)
		}
	}
	// A fresh start goes where there is room. With none, `hl launch` would refuse and the refusal would count against the agent's wake
	// attempts, though it is the accounts that are full.
	// The slot is held from the choice, under the one placement lock. A move moveElsewhere made holds it already.
	slot, noRoom := func() (string, string) {
		defer m.Launch.Placing()()
		if c.movedTo == "" && (cold || session == "") && !m.Launch.ChooseAccount(m.Q, agent) {
			return "", m.Launch.NoRoom(agent)
		}
		slot := c.movedTo
		if slot == "" {
			if slot = m.Launch.AccountFor(m.Q, agent, session != "" && !cold); slot == "" {
				return "", m.Launch.NoRoom(agent) // a resume with nowhere to go (its workspace's accounts rule)
			}
		}
		if c.move != nil && c.move.trigger == "pinned" {
			return slot, "" // held by moveElsewhere
		}
		check(holdOn(m.Q, agent, slot))
		return slot, ""
	}()
	if slot == "" {
		return false, noRoom
	}
	attempts := []bool{false}
	if session != "" && !cold {
		attempts = []bool{true, false}
	}
	var waiting struct {
		text    string
		request int64
		launch  *db.WakeLaunch
		given   bool // the attempt has not yet been taken by a session
	}
	// A message no session took is owed again however the wake ends, so the next tick wakes for it and a later session is told it.
	defer func() {
		if waiting.given {
			if err := m.returnWakeLaunch(agent, waiting.launch.ID); err != nil {
				m.Log("  %s: the waiting message was not given back: %v", agent, err)
			}
		}
	}()
	ok, paneGone := false, false
	for i := 0; i < len(attempts); i++ {
		resume := attempts[i]
		handle := must(db.Terminal(m.Q, agent))
		// A launch on a runner is never seen in this machine's process table, so one that did start can read as one that did not. Its
		// session drawn in the agent's own recorded pane there is the agent's own: nothing else is started in that pane.
		if _, _, onRunner := term.OnRunner(handle); onRunner && c.move == nil && c.movedTo == "" && c.restartedBy == "" && m.Delivery.SessionStillDrawn(handle) {
			m.Log("  %s: its session is already running on the runner; no second launch", agent)
			check(sessionstate.Up(m.Q, agent))
			ok, waiting.given = true, false
			break
		}
		// Checked fresh before every send, not only after one fails: the closed branch has no lock on the world outside Handline, and a session
		// can come up here between the first attempt's check and the second's, or before either has run at all. taken still holds the
		// previous attempt's own verdict here: a session already live now is that attempt's own come up late, not foreign, if that attempt's
		// launch took the prompt file.
		if f, w, found := runningElsewhere(); found {
			if f {
				foreign, why = true, w
			} else {
				waiting.given = false // the last attempt's own session, up late, has it
			}
			break
		}
		// A session that took the last attempt's prompt and died never answered it: given back, this attempt is handed it again.
		if waiting.given {
			waiting.given = false
			check(m.returnWakeLaunch(agent, waiting.launch.ID))
			waiting.launch = nil
		}
		// A fresh start is handed it too: told the ordinary way, it would wait behind a first turn spent on the handoff.
		selection := must(m.Delivery.SelectWake(m.Q, agent))
		got := selection != nil
		// A task the agent holds has landed in the session that closed: nothing is left to type, and the resume is what brings the agent
		// back to it. Giving up on it left the wake reserved, silent and the same on every tick.
		if resume && !got && !c.force && !m.waitingFor(agent) {
			why = "what was waiting for it is gone; nothing to resume it for"
			m.wakeDropped(agent, why)
			return false, why
		}
		if !resume && len(attempts) > 1 {
			// The resume did not take, so this start is fresh.
			m.recordUnlessKept(agent, session, "handoff with gaps")
		}
		var moved *wakeMoveRecord
		if c.move != nil {
			moved = &wakeMoveRecord{From: c.move.from, To: c.movedTo, Trigger: c.move.trigger, Reason: c.move.reason}
		}
		launch, withdrawn, err := m.beginWakeLaunch(agent, c.end, selection, moved)
		check(err)
		if withdrawn {
			i--
			continue
		}
		if launch == nil {
			m.wakeDropped(agent, "the session end changed before the start")
			return false, "the session end changed before the start"
		}
		waiting.launch, waiting.given = launch, true
		waiting.request = launch.Request
		waiting.text = ""
		if selection != nil {
			waiting.text = must(m.Delivery.WakeText(m.Q, agent, selection))
		}
		restartNote := ""
		if c.restartedBy != "" && !c.quiet {
			changed := ""
			if m.WhatChanged != nil {
				changed = m.WhatChanged(agent)
			}
			restartNote = RestartNotice(c.restartedBy, resume, c.applying, changed)
		}
		text, err := m.WakePrompt(agent, resume, WakePromptIn{WasClosed: closed, MovedTo: c.movedTo, MoveWhy: c.moveWhy(), Cold: cold, ContextFull: why0 == "context_full", CompactAsked: why0 == states.CompactAskedKind, Waiting: waiting.text, WaitingRequest: waiting.request,
			WallCut:     m.wallCut(agent, must(db.GetAgentState(m.Q, agent))),
			RestartNote: restartNote, ToolNote: m.toolNote(agent, c.restartedBy)})
		check(err)
		pf, err := m.writeReservedWakePrompt(*launch, text)
		check(err)
		cmd := base + " --prompt-file " + shlexQuote(pf)
		if resume {
			cmd += " -- --resume " + session
		}
		var launched bool
		launched, why = m.launchInPane(agent, handle, wt, cmd, func() bool { return m.tookPrompt(agent, pf) })
		if launched {
			resumed, ok, waiting.given = resume, true, false
			break
		}
		m.Log("  %s: wake attempt (%s) did not take: %s", agent, ifTrue(resume, "resume")+ifTrue(!resume, "fresh"), textsafe.Cut(why, 160))
		_, statErr := os.Stat(pf)
		taken = os.IsNotExist(statErr)
		_ = os.Remove(pf)
		if waiting.given && !taken { // given back before the next attempt, which marks it again; a session up late is told it the usual way
			waiting.given = false
			check(m.returnWakeLaunch(agent, waiting.launch.ID))
			waiting.launch = nil
		}
		if hold.Waiting(why) { // no terminal opened: the next try resumes as this one would have
			m.undoStart(c.started)
			break
		}
		// A session held at the folder-trust screen writes no session file, so its launch never reads as started, and the failed wake told
		// nobody. Only that screen is read here: a shell's leftover numbered lines can read as another dialog.
		if h := must(db.Terminal(m.Q, agent)); h != "" && m.Term.TrustPromptShowing(h) {
			if taken {
				waiting.given = false // the attempt remains reserved until the startup screen is passed
			}
			_, w := m.raiseTrustPrompt(agent, m.Term.TrustPromptFolder(h), wt)
			return false, w
		}
		// A resume of a long transcript can come up after the wait: a session inside the pane this launch used is this launch's own,
		// and a fresh start over it would make a second one.
		if late, pid := m.ownLateSession(agent); late {
			m.Log("  %s: the %s launch's session (pid %d) came up after the wait; no second launch", agent, ifTrue(resume, "resume")+ifTrue(!resume, "fresh"), pid)
			resumed, ok, waiting.given = resume, true, false
			break
		}
		// A session owns the terminal now, and the next attempt's command would be typed into it as a prompt. It is this launch's own,
		// come up late, only if the launch took the prompt.
		if f, w, found := runningElsewhere(); found {
			if f {
				foreign, why = true, w
			} else {
				waiting.given = false // the last attempt's own session, up late, has it
			}
			break
		}
		// A launch on a runner that did not take is asked about again: a runner that cannot start the agent now is waited for; a pane or
		// tmux server gone there is forgotten, and the attempt runs again in a new terminal.
		if !taken {
			if w := m.runnerWait(agent); w != "" {
				m.wakeDropped(agent, w) // its slot hold goes with it
				return false, w
			}
			if !paneGone && m.dropGonePane(agent, wt, why) {
				paneGone = true
				i--
				continue
			}
		}
	}
	if !ok {
		current := must(sessionstate.CurrentEnd(m.Q, agent))
		if c.end != nil && (current == nil || current.ID != c.end.ID || current.Rev != c.end.Rev) || c.end == nil && current != nil {
			m.wakeDropped(agent, "the session end changed during the start")
			return false, "the session end changed during the start"
		}
	}
	if !ok && !foreign {
		why = m.waitIfHeld(agent, why)
	}
	if !ok && hold.Waiting(why) { // it waits, and no failure is counted
		m.wakeDropped(agent, why)
		return false, why
	}
	if !ok {
		// A session only drawn on the screen may be listed by no process table ever, so no sweep ends it: it counts as a failed wake.
		return false, m.wakeFailed(agent, session, why, took, foreign && why != StillDrawn)
	}
	// A relaunch is where claude shows its folder-trust screen - on a moved agent the new account has never trusted this folder - and the
	// wake prompt waits behind it. Until it is past, the agent is not woken.
	handle := must(db.Terminal(m.Q, agent))
	cleared, w := true, ""
	if handle != "" {
		cleared, w = m.startupScreens(agent, handle)
	}
	if !cleared {
		waiting.given = false // the prompt is reserved until the startup screen is passed
		return false, w
	}
	if waiting.launch == nil {
		check(sessionstate.Up(m.Q, agent))
		end := must(sessionstate.CurrentEnd(m.Q, agent))
		var matched *sessionstate.End
		current := must(db.GetAgentState(m.Q, agent))
		if end != nil && end.Next != "nothing" && current != nil && (end.NextAccount == "" || end.NextAccount == current.Account.String) && (end.NextModel == "" || end.Applied != "") {
			matched = end
		}
		st := m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
		if must(sessionstate.CompleteEndStart(m.Q, agent, matched, m.now(), func(q db.Q, end sessionstate.End) error {
			return m.keepMoveAfterStart(q, end, slot)
		}, st.SessionID)) {
			m.endStoppedStart(agent, st)
			return false, "the start was stopped"
		}
		return true, "its session is already open"
	}
	identity, _, resumes, launchedAccount, found, newest, err := db.WakePrepared(m.Q, agent, waiting.launch.ID)
	check(err)
	if !found || !newest {
		waiting.given = false
		return false, "the start is still being settled"
	}
	startedSession := must(db.SessionForLaunch(m.Q, agent, identity, resumes))
	if launchedAccount == "" {
		return false, "the start is still being settled"
	}
	slot = launchedAccount
	finished, stop := must2(m.finishWakeLaunch(agent, waiting.launch.ID, startedSession, resumes, slot))
	if !finished {
		return false, "the start was already settled"
	}
	if stop {
		st := m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
		if ok, why := m.endStoppedStart(agent, st); !ok {
			return false, "the start was stopped; " + why
		}
		return false, "the start was stopped"
	}
	how := ""
	switch {
	case resumed:
		how = " (session resumed)"
	case cold:
		how = " (fresh - its prompt cache had expired and its context is too big to read again)"
	}
	m.Log("  %s: relaunched with its wake prompt%s", agent, how)
	return true, "relaunched with the wake prompt"
}

// wakeDropped records a wake that gave up after its account was reserved, and with the event lets the reservation go (usage.activeSQL),
// so the account does not count the agent as running until a Stop that will not come.
func (m *Manager) wakeDropped(agent, why string) {
	must(db.AddEvent(m.Q, agent, "wake_dropped", db.KV{K: "why", V: why}))
	m.Log("  %s: wake dropped: %s", agent, why)
}

func coldTookKey(agent string) string { return "cold_took:" + agent }

// wakeFailed records a wake that started nothing and returns what to say. foreign: a session it did not start is running, which is no
// failed wake to count toward STALLED.
func (m *Manager) wakeFailed(agent, session, why string, took, foreign bool) string {
	if took {
		// A record no session was handed would be typed at whichever live session the next wake finds, as if it had been parked.
		check(db.ClearHandoff(m.Q, agent))
		check(db.SetMeta(m.Q, coldTookKey(agent), ""))
	}
	// The closed mark and resume_session are the whole way back. A wake that started nothing leaves both alone: the next attempt -
	// work arriving, or the next restart - has nothing else to use.
	must(db.AddEvent(m.Q, agent, "wake_failed", db.KV{K: "resume_session", V: nilIfEmpty(session)}, db.KV{K: "why", V: why}))
	if foreign {
		// The agent is running, so this is no failed wake to count toward STALLED; the sweep sees the session and clears the closed mark.
		m.Log("  %s: %s; typed nothing more", agent, why)
		return why
	}
	m.Log("  %s: %s; still closed", agent, why)
	// Work arriving retries the wake every tick, so a launch that will never work is a loop that never ends and never says so.
	// Launches that started nothing are not the wall - that was turned away above - and not a resume that can be dropped, which the
	// fallback above already did. Stalled, it waits for a human, or for the sweep to see a session after all.
	if stopped, raised := m.stop(agent, sessionstate.Cause{Kind: verdict.StuckWake, What: WakeStall, Why: why}); raised {
		m.Log("  %s: STALLED after %d failed wakes", agent, stopped.StopTries)
	}
	return why
}

func ifTrue(b bool, s string) string {
	if b {
		return s
	}
	return ""
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// tookPrompt is WaitForSession for a wake's launch, and the closed mark goes the moment a session has taken the prompt: what follows
// holds the terminal until the session's first turn is over (up to two minutes), and a session that is running must not read as closed
// meanwhile.
func (m *Manager) tookPrompt(agent, promptFile string) bool {
	return m.Delivery.WaitForSession(agent, WakeSessionTimeoutS, promptFile)
}

// ownLateSession is whether the agent's live session runs inside its recorded pane.
func (m *Manager) ownLateSession(agent string) (bool, int) {
	handle := must(db.Terminal(m.Q, agent))
	if handle == "" || m.TermRun == nil {
		return false, 0
	}
	sessions, ok := m.Observe.LiveSessions()
	if !ok || sessions[agent] == 0 {
		return false, 0
	}
	holds, known := m.TermRun.PaneHolds(handle, sessions[agent])
	return known && holds, sessions[agent]
}

// launchInPane runs the launch command for agent: typed into the shell its last session left, or - a closed session's pane is closed
// with it - in a new terminal in its worktree. started says whether a typed launch took.
func (m *Manager) launchInPane(agent, handle, wt, cmd string, started func() bool) (bool, string) {
	// Restarting the shell ends what runs in it, so a pane not opened for this agent (a pane id reused by a restarted tmux server) is left
	// alone and a new terminal opened.
	if p, ok := m.Term.(interface{ PaneAgent(string) (string, bool) }); ok && handle != "" {
		if owner, known := p.PaneAgent(handle); known && owner != agent {
			handle = ""
		}
	}
	if handle != "" {
		m.Spawn.Trust(agent, wt)
		preparedBefore := must(db.LatestPrepared(m.Q, agent))
		// Relaunch asks started right after the line is typed.
		return m.Term.Relaunch(handle, cmd, func() bool { check(NoteLaunch(m.Q, m.OnLaunch, agent, preparedBefore)); return started() })
	}
	ok, why, err := m.Spawn.StartIn(agent, wt, cmd)
	check(err)
	if ok && !started() {
		return false, "the launch command was run but no session took its prompt"
	}
	if ok {
		if nh := must(db.Terminal(m.Q, agent)); nh != "" {
			m.Term.WaitDrawn(nh)
		}
	}
	return ok, why
}
