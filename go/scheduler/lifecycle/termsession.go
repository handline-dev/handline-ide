package lifecycle

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/taskboard/supervisor"
)

// TermSessions is a terminal agent's session as the session file it leaves reports it. It is all a handoff reads of a terminal agent:
// nothing is typed, and the screen is read only by IdleWithBackground.
type TermSessions interface {
	// Session is the running session's pid and what it reports of itself: "idle", "busy", "waiting", or "unknown" for a process that runs
	// and whose file cannot be read. status "" means no session runs. pid is 0 when the file that names it cannot be read.
	Session(agent string) (pid int, status string)
	// PidGone is whether no process of pid runs.
	PidGone(pid int) bool
	// PidStart is when the process of pid started, in unix seconds; 0 when it cannot be read. A pid that runs with another start time is
	// not the process that was meant: the number was reused.
	PidStart(pid int) int64
	// PaneHolds is whether pid runs inside the tmux pane handle (a descendant of the pane's process). known is false when either could not be
	// read, which is no answer.
	PaneHolds(handle string, pid int) (holds, known bool)
	// Tell delivers text to the running session as a message; an error is not delivered.
	Tell(agent, op, text string) error
	// State is the one reading of what the agent's session is doing: its turn, its file and its screen's background work.
	State(agent string) verdict.State
}

// sessionAlive, sessionBusy and tellSession are what a move asks of the agent's terminal session.
func (m *Manager) sessionAlive(agent string) bool {
	_, status := m.termSession(agent)
	return status != ""
}

// agentState is the one reading of the agent's session; Closed with no terminal host.
func (m *Manager) agentState(agent string) verdict.State {
	if m.TermRun == nil {
		return verdict.Closed
	}
	return m.TermRun.State(agent)
}

// sessionBusy: a session that is not plainly idle is busy, a permission prompt, an unreadable file and background work included.
func (m *Manager) sessionBusy(agent string) bool { return m.agentState(agent).Engaged() }

// turnRunning is sessionBusy except for a turn that has ended with only background work running.
func (m *Manager) turnRunning(agent string) bool {
	st := m.agentState(agent)
	return st.Engaged() && !st.PastTurn()
}

// wallBusy is sessionBusy for a move at a usage wall: a turn that has ended with only background work running, work nothing it owes waits on,
// is not busy. The move stops that work and the next session is told what it stopped.
func (m *Manager) wallBusy(agent string) bool {
	st := m.agentState(agent)
	return st.Engaged() && (!st.PastTurn() || !must(m.Delivery.BgOwesNothing(m.Q, agent)))
}

func (m *Manager) termSession(agent string) (int, string) {
	pid, status, _ := m.termSessionDetail(agent)
	return pid, status
}

func (m *Manager) termSessionDetail(agent string) (int, string, string) {
	if m.TermRun == nil {
		return 0, "", "session reader is unavailable"
	}
	if detail, ok := m.TermRun.(interface {
		SessionWithReason(string) (int, string, string)
	}); ok {
		return detail.SessionWithReason(agent)
	}
	pid, status := m.TermRun.Session(agent)
	return pid, status, "session reader reported none"
}

func (m *Manager) tellSession(agent, op, text string) error {
	if m.TermRun == nil {
		return errors.New("no session to tell")
	}
	return m.TermRun.Tell(agent, op, text)
}

// endSession is the one way a session is ended: its terminal is closed with it, and the next start opens a new one in the same worktree.
// Whether it may end is the caller's (endHeld for a close). The end is proved by the session's pid, which the terminal's close alone does
// not show, and on a runner, whose processes are not seen from here, by the runner's word that it closed the terminal. A session still
// running after EndWaitS is reported and never relaunched over. The terminal is gone by then, so the row no longer names it;
// SettleOrphanedClose records the close once the pid is gone. resume is the session the next start resumes, "" for none; restart is the
// restart this end is for, nil for none, kept until the session is gone.
func (m *Manager) endSession(agent, resume string, st SessionStatus, restart *owedRestart, cutOff ...string) (bool, string) {
	fail := func(why string, pid int) (bool, string) {
		var pv any
		if pid != 0 {
			pv = pid
		}
		must(db.AddEvent(m.Q, agent, "close_failed", db.KV{K: "why", V: why}, db.KV{K: "pid", V: pv}))
		return false, why
	}
	follows := ""
	if restart != nil {
		follows = "; it is started again once that session ends"
	}
	if m.stillEnding(agent) {
		if restart != nil {
			m.askClosingEnd(agent, st, restart)
		}
		return false, "its last session is still running past its closed terminal" + follows
	}
	pid, status, reason := m.termSessionDetail(agent)
	handle := must(db.Terminal(m.Q, agent))
	_, _, onRunner := term.OnRunner(handle)
	switch {
	case handle == "" || !m.Term.Available():
		return false, "no terminal to close"
	case status == "":
		m.noteNoSession(agent, reason)
		return false, "no session process; nothing to close"
	case pid == 0 && !onRunner:
		return fail("its session file cannot be read, so the end could not be proved; not closing", 0)
	}
	// Read before the close: once the pane is gone nothing says where the pid ran. A session outside this pane is not the one the close
	// ends; the pane's own session goes with it.
	stray := false
	if pid != 0 {
		holds, known := m.TermRun.PaneHolds(handle, pid)
		stray = known && !holds
	}
	end := m.askClosingEnd(agent, st, restart)
	if end == nil || end.Step != "ending" {
		return fail("its session end changed before the terminal closed", pid)
	}
	proofPID, proofStart := int64(0), int64(0)
	if pid != 0 && !stray {
		proofPID, proofStart = int64(pid), m.TermRun.PidStart(pid)
	}
	session := st.SessionID
	if session == "" {
		session = end.SessionID
	}
	text := ""
	if len(cutOff) != 0 {
		text = cutOff[0]
	}
	end = must(sessionstate.KeepEndProcess(m.Q, *end, proofPID, proofStart, m.now()+OrphanGiveUpS, session, handle, resume, text))
	if end == nil {
		return fail("its session end changed before the terminal closed", pid)
	}
	if ok, why := m.Term.CloseTerminal(handle); !ok {
		m.releaseClosingEnd(*end)
		return fail("its terminal would not close: "+why, pid)
	}
	// The handle points at nothing now, whether or not the session ends with it.
	wt := ""
	if row := must(db.GetAgentState(m.Q, agent)); row != nil {
		wt = row.Worktree.String
	}
	check(sessionstate.Terminal(m.Q, agent, "", wt))
	must(db.AddEvent(m.Q, agent, "terminal_closed", db.KV{K: "handle", V: handle}))
	if stray {
		why := fmt.Sprintf("a second session of this agent (pid %d) runs outside its closed terminal %s; end it by hand, or it will be taken for this agent's own", pid, handle)
		must(db.AddEvent(m.Q, agent, "needs_you", db.KV{K: "reason", V: why}, db.KV{K: "pid", V: pid}))
		m.Log("  %s: %s", agent, why)
		if !m.finishClosedEnd(*end, st) {
			return fail("its session end changed after the terminal closed", pid)
		}
		return true, addr.Ref(agent) + ": terminal closed; a second session is still running"
	}
	gone := pid == 0 || m.TermRun.PidGone(pid)
	for waited := 0; !gone && waited < supervisor.EndWaitS; waited += supervisor.EndPollS {
		m.sleep(supervisor.EndPollS * time.Second)
		gone = m.TermRun.PidGone(pid)
	}
	if !gone {
		return fail(fmt.Sprintf("its terminal was closed but the session is still running (pid %d) after %ds; not marked closed", pid, supervisor.EndWaitS)+follows, pid)
	}
	if !m.finishClosedEnd(*end, st) {
		return fail("its session end changed after the terminal closed", pid)
	}
	return true, addr.Ref(agent) + ": session ended, terminal closed"
}

// askClosingEnd keeps the next action before a terminal can be closed.
func (m *Manager) askClosingEnd(agent string, st SessionStatus, restart *owedRestart) *sessionstate.End {
	current := must(sessionstate.CurrentEnd(m.Q, agent))
	if current != nil && restart == nil {
		return current
	}
	requested := sessionstate.End{Agent: agent, ID: newHandoffID(), Step: "ending", StepAt: m.now(), Deadline: m.now() + states.HandoffDeadlineS, Why: "idle", AskedBy: "daemon", Next: "nothing", SessionID: st.SessionID, Terminal: must(db.Terminal(m.Q, agent))}
	if restart != nil {
		requested.Why, requested.Start, requested.Next = "restart", string(must(json.Marshal(restart))), "resume"
		if restart.Fresh {
			requested.Next = "fresh"
		}
		if actor.IsPerson(restart.By) {
			requested.AskedBy = restart.By
		}
	}
	end, _, err := sessionstate.AskEnd(m.Q, requested, sessionstate.EndNow)
	check(err)
	return end
}

func (m *Manager) releaseClosingEnd(proof sessionstate.End) {
	current := must(sessionstate.CurrentEnd(m.Q, proof.Agent))
	if current == nil || current.ID != proof.ID || current.PID != proof.PID || current.PIDStart != proof.PIDStart {
		return
	}
	unchanged := current.Rev == proof.Rev
	end := must(sessionstate.ReleaseEndProcess(m.Q, *current))
	if end != nil && unchanged && !end.RecordGap.Valid && end.LaunchRev == 0 {
		_, err := sessionstate.DeleteEnd(m.Q, *end)
		check(err)
	}
}

func (m *Manager) noteNoSession(agent, reason string) {
	if m.Log != nil {
		m.Log("  %s: no session process: %s", agent, reason)
	}
}

// owedRestart is the restart a session is ended for: the payload of its restart_owed event.
type owedRestart struct {
	By       string   `json:"by"`
	Fresh    bool     `json:"fresh"`
	Cause    string   `json:"cause"`
	Applying []string `json:"applying"`
	// ColdByPolicy starts it as any cold wake does once its prompt cache has expired.
	ColdByPolicy bool `json:"cold_by_policy"`
	Quiet        bool `json:"quiet"`
}

func (m *Manager) oweRestart(agent string, r *owedRestart) {
	start := string(must(json.Marshal(r)))
	next := "resume"
	if r.Fresh {
		next = "fresh"
	}
	by := r.By
	if !actor.IsPerson(by) {
		by = "daemon"
	}
	requested := sessionstate.End{Agent: agent, ID: newHandoffID(), Step: "starting", StepAt: m.now(), Why: "restart", AskedBy: by, Next: next, Start: start}
	_, _, err := sessionstate.AskEnd(m.Q, requested, sessionstate.EndNow)
	check(err)
	must(db.AddEvent(m.Q, agent, RestartOwedKind, db.KV{K: "by", V: r.By}, db.KV{K: "fresh", V: r.Fresh}, db.KV{K: "cause", V: r.Cause},
		db.KV{K: "applying", V: r.Applying}, db.KV{K: "cold_by_policy", V: r.ColdByPolicy}, db.KV{K: "quiet", V: r.Quiet}))
}

// stillEnding is whether the agent's last session has not ended though its terminal is closed: nothing is started over it.
func (m *Manager) stillEnding(agent string) bool {
	end := must(sessionstate.CurrentEnd(m.Q, agent))
	return end != nil && end.PID != 0
}

// StillEnding is stillEnding, for the callers outside.
func (m *Manager) StillEnding(agent string) (yes bool, err error) {
	defer catch(&err)
	return m.stillEnding(agent), nil
}

// SessionGone reports whether no local session process or unfinished close remains.
func (m *Manager) SessionGone(agent string) (gone bool, err error) {
	defer catch(&err)
	if m.stillEnding(agent) {
		return false, nil
	}
	pid, _ := m.termSession(agent)
	return pid == 0 || m.TermRun != nil && m.TermRun.PidGone(pid), nil
}

// OrphanGiveUpS is how long a session that outlived its pane is waited for: past it the agent is reported as needing a person, and the
// session is still never started over.
const OrphanGiveUpS = 6 * 3600

// orphanEnded is whether the session that outlived its pane is over: its pid is gone, or a process of that number started at another time
// (the number was reused).
func (m *Manager) orphanEnded(end sessionstate.End) bool {
	pid := int(end.PID)
	if m.TermRun.PidGone(pid) {
		return true
	}
	now := m.TermRun.PidStart(pid)
	return end.PIDStart != 0 && now != 0 && now != end.PIDStart
}

// SettleOrphanedClose records the close of a terminal session that outlived its pane once its pid is gone, with the session that close kept
// to resume and the restart owed with it, so the wake that follows goes on as it would have. True when it recorded the close. The pid is
// read from the database each tick: a restart loses nothing. A session still there after OrphanGiveUpS is reported once as needing a
// person, and left alone.
func (m *Manager) SettleOrphanedClose(agent string) bool {
	if m.TermRun == nil || !m.stillEnding(agent) {
		return false
	}
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		return false // the close itself still waits for it
	}
	defer release()
	if why, err := m.settleBeforeAction(agent); err != nil || why != "" {
		check(err)
		return false
	}
	end := must(sessionstate.CurrentEnd(m.Q, agent)) // the close may have just recorded its own end
	if end == nil || end.PID == 0 {
		return false
	}
	pid := int(end.PID)
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil {
		return false
	}
	if row.Terminal.String != "" && row.Terminal.String == end.Terminal {
		if holds, known := m.TermRun.PaneHolds(end.Terminal, pid); known && holds && !m.orphanEnded(*end) {
			m.releaseClosingEnd(*end) // the daemon stopped before it closed the terminal
			return false
		}
	}
	if !m.orphanEnded(*end) {
		if end.Deadline != 0 && m.now() >= end.Deadline {
			why := fmt.Sprintf("its session (pid %d) has run %dh past its closed terminal; end it by hand, then the agent can be started", pid, (m.now()-end.Deadline+OrphanGiveUpS)/3600)
			told, err := sessionstate.TellEndProcess(m.Q, *end, func(q db.Q) error {
				_, err := db.AddEvent(q, agent, "needs_you", db.KV{K: "reason", V: why}, db.KV{K: "pid", V: pid})
				return err
			})
			check(err)
			if told != nil {
				m.Log("  %s: %s", agent, why)
			}
		}
		return false
	}
	st := m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))
	if !m.finishClosedEnd(*end, st) {
		return false
	}
	m.Log("  %s: the session that outlived its terminal has ended (pid %d)", agent, pid)
	return true
}

// afterFreshClose is what a close with no resume id leaves behind: nothing to resume, the record owed, the note spent.
func (m *Manager) afterFreshClose(agent string) {
	check(sessionstate.ForgetConversation(m.Q, agent))
	check(db.SetCursor(m.Q, RecordOwedKey(agent), m.now()))
	m.Handoff.ClearNote(m.Q, agent)
}
