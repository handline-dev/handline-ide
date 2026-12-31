package lifecycle

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
)

// Why a closed agent's wake starts a new session though one was recorded.
const (
	freshRestart   = "restart_fresh"   // a restart that asked for a new conversation
	freshHandoff   = "handoff_owed"    // a close while its handoff's note wait counted
	freshContext   = "context_full"    // the closed session is at the agent's context limit
	freshNextTask  = "next_task"       // woken for a task its session does not go on into
	freshTooBig    = "too_big_to_read" // its cache cannot serve the resume and its context is past ResumeMaxContext
	freshTool      = "tool_changed"    // its tool changed since: a session is never resumed across tools
	freshEnded     = "ended_bare"      // its last session ended on a runner before it did anything
	freshElsewhere = "other_device"    // its next session opens on a machine that does not hold the conversation
)

// start is how a closed agent's wake begins: Session is the session it closed with, resumed when Why is "", else the one its handoff
// record is taken from.
type start struct {
	Session string
	Why     string
	Warm    bool   // the resume keeps its account whatever its prompt cache says
	Cause   string // what a wake given no cause records this start as
}

// noteOwed is a close that asked for its handoff's note while the wait counted (owes, unless a move carries the wake), and the kind of
// that handoff.
type noteOwed struct {
	owes bool
	kind string
}

// owedNote reads the note wait a close left and ends it for a wake that owes it or carries a move.
func (m *Manager) owedNote(agent string, row *db.AgentState, o WakeOpts) noteOwed {
	kind, waits := must2(db.CloseOwedHandoff(m.Q, agent, m.now(), row.ClosedAt.Int64))
	if waits || o.MovedTo != "" {
		check(db.ClearNoteWait(m.Q, agent))
	}
	// A context that filled up is called full, whoever also asked to compact it. Read here, before the session's id is let go.
	if waits && kind == states.CompactAskedKind && m.Handoff.ContextFull(m.Q, agent, row.ResumeSession.String) {
		kind = "context"
	}
	return noteOwed{owes: waits && o.MovedTo == "", kind: kind}
}

// takeHandoffOwed is the fresh start a handoff owed: the record of the closed session, its id let go. It returns the row as it now reads.
func (m *Manager) takeHandoffOwed(agent string, row *db.AgentState) *db.AgentState {
	if row.ResumeSession.String == "" {
		return row
	}
	m.freshFrom(agent, row.ResumeSession.String)
	return must(db.GetAgentState(m.Q, agent))
}

// freshOrResume is the one answer to whether a closed agent's wake resumes the session it closed or starts fresh, and why. It writes
// nothing: takeFresh acts on it (a handoff owed is taken when the wake begins, takeHandoffOwed). restartFresh is a restart owed that
// asked for a new conversation; warm is the restart's or the caller's keep-the-session. A wake carrying a move (o.MovedTo) goes on as its
// mover decided, and on its new account its cache serves nothing, so nothing else is asked.
func (m *Manager) freshOrResume(agent string, row *db.AgentState, o WakeOpts, restartFresh, warm bool, note noteOwed) start {
	s := start{Session: row.ResumeSession.String, Warm: warm}
	largeContext := func() bool { return m.carried(agent, s.Session) == "" }
	switch {
	case note.owes && note.kind == "context":
		s.Cause = "context_full"
	case note.owes && note.kind == states.CompactAskedKind:
		s.Cause = states.CompactAskedKind
	}
	switch {
	case note.owes:
		s.Why = freshHandoff
	case s.Session != "" && m.toolMoved(agent):
		s.Why = freshTool
	case s.Session != "" && m.endedBare(agent):
		s.Why = freshEnded
	case s.Session != "" && m.ConversationElsewhere != nil && m.ConversationElsewhere(agent):
		s.Why = freshElsewhere
	case o.MovedTo != "":
	case restartFresh && s.Session != "":
		s.Why = freshRestart
	case s.Session == "":
	case m.Handoff.ContextFull(m.Q, agent, s.Session):
		s.Why, s.Cause = freshContext, "context_full"
	case !warm && m.FreshOwed != nil && must(m.FreshOwed(m.Q, agent, m.cacheExpiredAt(agent, s.Session, m.now()), largeContext)):
		s.Why, s.Cause = freshNextTask, states.FreshTaskKind
	case !warm && m.cacheExpiredAt(agent, s.Session, m.now()):
		s.Why = freshTooBig
	}
	if s.Why != "" {
		s.Warm = false
	}
	return s
}

// takeFresh acts on s: a fresh start from a session takes its record and lets go of its id. too_big_to_read keeps the id for the
// launch, which takes the record once (launchClosed). It returns the row as it now reads and the session the wake resumes, "" for none.
func (m *Manager) takeFresh(agent string, row *db.AgentState, s start) (*db.AgentState, string) {
	check(db.SetMeta(m.Q, bareEndKey(agent), "")) // the mark is for one start, whichever reason that start had
	switch {
	case s.Why == "" || s.Why == freshTooBig:
		return row, s.Session
	case s.Session == "":
		return row, ""
	case s.Why == freshNextTask:
		m.Log("  %s: starts a fresh session for its next task, which its session did not work", agent)
	}
	m.freshFrom(agent, s.Session)
	return must(db.GetAgentState(m.Q, agent)), ""
}

// toolMoved is whether agent's tool changed since its last session (ToolMoved).
func (m *Manager) toolMoved(agent string) bool {
	if m.ToolMoved == nil {
		return false
	}
	from, to := m.ToolMoved(agent)
	return from != to
}

// endedBare is whether agent's last session ended on a runner before it did any work (Reconciler.noteRunnerEnd).
func (m *Manager) endedBare(agent string) bool {
	v, _ := must2(db.Meta(m.Q, bareEndKey(agent)))
	return v != ""
}
