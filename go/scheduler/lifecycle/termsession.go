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
func (m *Manager) endSession(agent, resume string, st SessionStatus, restart *owedRestart) (bool, string) {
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
			m.keepRestart(agent, restart)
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
	if pid != 0 && !stray {
		// Kept from before the terminal goes: with it gone nothing else finds the session. SettleOrphanedClose looks at it every tick, so a
		// daemon stopped here starts nothing over it.
		check(db.SetMeta(m.Q, orphanResumeKey(agent), resume))
		m.keepRestart(agent, restart)
		check(db.SetCursor(m.Q, orphanKey(agent)+":start", m.TermRun.PidStart(pid)))
		check(db.SetCursor(m.Q, orphanKey(agent)+":since", m.now()))
		check(db.SetCursor(m.Q, orphanKey(agent), int64(pid)))
	}
	if ok, why := m.Term.CloseTerminal(handle); !ok {
		clearOrphan(m, agent)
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
		m.recordClosed(agent, resume, st)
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
	m.recordClosed(agent, resume, st)
	clearOrphan(m, agent)
	return true, addr.Ref(agent) + ": session ended, terminal closed"
}

func (m *Manager) noteNoSession(agent, reason string) {
	if m.Log != nil {
		m.Log("  %s: no session process: %s", agent, reason)
	}
}

func orphanKey(agent string) string { return "close_pending:" + agent }

// orphanResumeKey is the meta row of the session the next start resumes once the one that outlived its terminal has ended.
func orphanResumeKey(agent string) string { return orphanKey(agent) + ":resume" }

// orphanRestartKey is the meta row of the restart (owedRestart) to owe once the session that outlived its terminal has ended.
func orphanRestartKey(agent string) string { return orphanKey(agent) + ":restart" }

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
	must(db.AddEvent(m.Q, agent, RestartOwedKind, db.KV{K: "by", V: r.By}, db.KV{K: "fresh", V: r.Fresh}, db.KV{K: "cause", V: r.Cause},
		db.KV{K: "applying", V: r.Applying}, db.KV{K: "cold_by_policy", V: r.ColdByPolicy}, db.KV{K: "quiet", V: r.Quiet}))
}

// keepRestart is kept beside the session that is ending; nil keeps none.
func (m *Manager) keepRestart(agent string, r *owedRestart) {
	text := ""
	if r != nil {
		text = string(must(json.Marshal(r)))
	}
	check(db.SetMeta(m.Q, orphanRestartKey(agent), text))
}

// stillEnding is whether the agent's last session has not ended though its terminal is closed: nothing is started over it.
func (m *Manager) stillEnding(agent string) bool {
	return must(db.Cursor(m.Q, orphanKey(agent))) != 0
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

func clearOrphan(m *Manager, agent string) {
	for _, k := range []string{orphanKey(agent), orphanKey(agent) + ":start", orphanKey(agent) + ":since", orphanKey(agent) + ":told"} {
		check(db.ClearCursor(m.Q, k))
	}
	check(db.SetMeta(m.Q, orphanResumeKey(agent), ""))
	check(db.SetMeta(m.Q, orphanRestartKey(agent), ""))
}

// orphanEnded is whether the session that outlived its pane is over: its pid is gone, or a process of that number started at another time
// (the number was reused).
func (m *Manager) orphanEnded(agent string, pid int) bool {
	if m.TermRun.PidGone(pid) {
		return true
	}
	start := must(db.Cursor(m.Q, orphanKey(agent)+":start"))
	now := m.TermRun.PidStart(pid)
	return start != 0 && now != 0 && now != start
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
	pid := int(must(db.Cursor(m.Q, orphanKey(agent)))) // under the lock: the close may have just recorded its own end
	if pid == 0 {
		return false
	}
	row := must(db.GetAgentState(m.Q, agent))
	if row == nil {
		clearOrphan(m, agent)
		return false
	}
	if holds, known := m.TermRun.PaneHolds(row.Terminal.String, pid); row.Terminal.String != "" && known && holds && !m.orphanEnded(agent, pid) {
		clearOrphan(m, agent) // the daemon stopped before it closed the terminal: the session goes on as it was
		return false
	}
	if !m.orphanEnded(agent, pid) {
		since := must(db.Cursor(m.Q, orphanKey(agent)+":since"))
		if since != 0 && m.now()-since >= OrphanGiveUpS && must(db.Cursor(m.Q, orphanKey(agent)+":told")) == 0 {
			check(db.SetCursor(m.Q, orphanKey(agent)+":told", m.now()))
			why := fmt.Sprintf("its session (pid %d) has run %dh past its closed terminal; end it by hand, then the agent can be started", pid, (m.now()-since)/3600)
			must(db.AddEvent(m.Q, agent, "needs_you", db.KV{K: "reason", V: why}, db.KV{K: "pid", V: pid}))
			m.Log("  %s: %s", agent, why)
		}
		return false
	}
	resume, _ := must2(db.Meta(m.Q, orphanResumeKey(agent)))
	m.recordClosed(agent, resume, m.Status.ReadForAgent(agent, m.Agents.CurrentAccount(m.Q, agent))) // again when the sweep marked it closed
	if resume == "" {
		m.afterFreshClose(agent)
	}
	if text, _ := must2(db.Meta(m.Q, orphanRestartKey(agent))); text != "" {
		var restart owedRestart
		check(json.Unmarshal([]byte(text), &restart))
		if row.State == states.Stalled {
			const keepStop = false
			_, err := sessionstate.LiftIf(m.Q, row, "its stalled session was ended by a restart", keepStop)
			check(err)
		}
		m.oweRestart(agent, &restart) // after the close, which ends one owed before it
	}
	clearOrphan(m, agent)
	m.Log("  %s: the session that outlived its terminal has ended (pid %d)", agent, pid)
	return true
}

// afterFreshClose is what a close with no resume id leaves behind: nothing to resume, the record owed, the note spent.
func (m *Manager) afterFreshClose(agent string) {
	check(sessionstate.ForgetConversation(m.Q, agent))
	check(db.SetCursor(m.Q, RecordOwedKey(agent), m.now()))
	m.Handoff.ClearNote(m.Q, agent)
}
