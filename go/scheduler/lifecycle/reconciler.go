package lifecycle

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"syscall"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/scheduler/session"
)

// The words a stall carries, which the sweep finds it by when the world refutes it.
const (
	TrustStall    = "folder-trust prompt"
	TrustDecision = "[trust stall]"
	DialogStall   = "start-up dialog"
	StartStall    = "starts for waiting work failed"
	WakeStall     = "wakes started no session"
	HandoffStall  = "failures in a row"
)

// TrustStallPrefixes are what the decisions a trust stall raised start with.
func TrustStallPrefixes(agent string) []string {
	return []string{TrustDecision, "[trust] " + agent + "'s terminal is showing"}
}

// ReconcilerPorts is everything the startup pass and the sweep reach that another group owns.
type ReconcilerPorts struct {
	Agents           func() []string                                                                // the agents the daemon drives
	Registered       func() ([]string, error)                                                       // the registered agents, an error where the listing cannot be read
	Observe          func(agents []string, terminals map[string]string) map[string]session.Observed // what the process table shows of each agent's session
	ResumeHandoff    func(q db.Q, h sessionstate.End) error                                         // finishes a handoff from the step it reached
	SettleEnding     func(agent string) error                                                       // checks a process that outlived its terminal
	TakeTerminal     func(agent string) (func(), bool)                                              // holds external session work against a close or start
	WaitingFor       func(q db.Q, agent string) (bool, error)                                       // whether anything waits to be told to the agent
	WakeAgent        func(q db.Q, agent string) (bool, string, error)                               // wakes the agent: whether it started, and what was said
	QueuedOrIdle     func(q db.Q, agent, why string, expected *db.AgentState) (string, error)       // sets the agent queued or idle if the wake is unchanged
	RefreshView      func(q db.Q, agent string)                                                     // rewrites the agent's view
	LiftLogin        func(q db.Q, agent string, row *db.AgentState, actions *[]string)              // releases an agent stalled with its account once the account's stall ends
	StillDrawn       func(handle string) bool                                                       // whether the session is still on screen, asked without waiting
	ResumableSession func(q db.Q, agent string) string                                              // the session id to remember for a closed agent
	Resolve          func(q db.Q, id int64, why string) (func() error, error)                       // writes the close, returning its after-commit work
	Term             interface {
		Available() bool
		TrustPromptGone(handle string) bool
		ScreenBlocker(handle string) *term.Blocker
		IdleNow(handle string) bool
	}
	Now func() int64
}

// Reconciler is the startup pass and the per-tick sweep that hold each agent's recorded state to its session.
type Reconciler struct {
	Q     db.Q
	Log   func(string)
	Ports ReconcilerPorts

	probeTurn      int
	saidExhaustion int64
	saidDrawn      map[string]string
}

// ownFailure is an error that belongs to one agent - its unreadable row or a file it needs - as against the daemon's own fault,
// which the pass keeps propagating: a ConfigError or a file system or system call error.
func ownFailure(err error) bool {
	var cfg *ConfigError
	var pathErr *fs.PathError
	var linkErr *os.LinkError
	var sysErr *os.SyscallError
	var errno syscall.Errno
	return errors.As(err, &cfg) || errors.As(err, &pathErr) || errors.As(err, &linkErr) || errors.As(err, &sysErr) || errors.As(err, &errno)
}

func isExhaustion(err error) bool {
	return errors.Is(err, syscall.EMFILE) || errors.Is(err, syscall.ENFILE)
}

// sayExhaustion says a descriptor shortage at most once a minute, so a spell of it does not become the log.
func (r *Reconciler) sayExhaustion(err error, doing string) {
	if now := r.now(); r.saidExhaustion == 0 || now-r.saidExhaustion >= exhaustionEveryS {
		r.saidExhaustion = now
		r.logf("out of file descriptors while %s: %v", doing, err)
	}
}

const exhaustionEveryS = 60

func (r *Reconciler) now() int64 {
	if r.Ports.Now != nil {
		return r.Ports.Now()
	}
	return time.Now().Unix()
}

// Stop is sessionstate.Failed with the agent's view stored at once, so a screen shows the stop and its tries now, not at the next tick.
func (r *Reconciler) Stop(agent string, c sessionstate.Cause) (row *db.AgentState, raised bool, err error) {
	row, raised, err = sessionstate.Failed(r.Q, agent, c)
	if err == nil {
		r.Ports.RefreshView(r.Q, agent)
	}
	return row, raised, err
}

// started is sessionstate.Started with the agent's view stored at once: a session was seen running, so the stop is over.
func (r *Reconciler) started(agent string) error {
	ended, err := sessionstate.Started(r.Q, agent)
	if err == nil && ended {
		r.Ports.RefreshView(r.Q, agent)
	}
	return err
}

func (r *Reconciler) logf(format string, a ...any) { r.Log(fmt.Sprintf(format, a...)) }

// ExpireHandoffs fails any handoff past its deadline. It runs every tick: checked only at startup, a handoff that wedged while the
// daemon stayed up was never timed out and its agent sat in HANDOFF, out of trigger evaluation, for ever.
func (r *Reconciler) ExpireHandoffs() ([]string, error) {
	var actions []string
	now := r.now()
	rows, err := sessionstate.Ends(r.Q)
	if err != nil {
		return nil, err
	}
	for _, h := range rows {
		if h.PID != 0 {
			if r.Ports.SettleEnding != nil {
				if err := r.Ports.SettleEnding(h.Agent); err != nil {
					return actions, err
				}
			}
			continue
		}
		if h.Step == "starting" {
			if r.Ports.ResumeHandoff != nil {
				if err := r.Ports.ResumeHandoff(r.Q, h); err != nil {
					return actions, err
				}
			}
			continue
		}
		if h.Deadline == 0 || h.Deadline >= now {
			continue
		}
		if h.Step == "ending" {
			if r.Ports.ResumeHandoff != nil {
				if err := r.Ports.ResumeHandoff(r.Q, h); err != nil {
					return actions, err
				}
			}
			continue
		}
		release := func() {}
		if r.Ports.TakeTerminal != nil {
			var mine bool
			release, mine = r.Ports.TakeTerminal(h.Agent)
			if !mine {
				continue
			}
		}
		why := fmt.Sprintf("handoff timed out at step '%s'", h.Step)
		outcome, tries, err := sessionstate.ExpireHandoffEnd(r.Q, h, now, now+states.DegradedRetryS, HandoffStall)
		release()
		if err != nil {
			return actions, err
		}
		if outcome == "" || outcome == "running" {
			continue
		}
		r.Ports.RefreshView(r.Q, h.Agent)
		if outcome == states.Stalled {
			actions = append(actions, fmt.Sprintf("%s: %s -> STALLED after %d failures", h.Agent, why, tries))
			r.logf("  %s: %s -> STALLED after %d failures", h.Agent, why, tries)
			continue
		}
		if outcome != states.Degraded {
			continue
		}
		actions = append(actions, fmt.Sprintf("%s: handoff timed out at step '%s' -> DEGRADED", h.Agent, h.Step))
		r.logf("  %s: handoff timed out at step '%s' -> DEGRADED", h.Agent, h.Step)
	}
	return actions, nil
}

// stallAgent counts one agent's own failure against it and stalls it once the streak reaches verdict.MaxTries, rather than let it
// wedge every other agent behind it. What counts as the agent's own is the caller's decision.
func (r *Reconciler) stallAgent(agent string, actions *[]string, cause error, where string) error {
	if isExhaustion(cause) {
		// The daemon ran out of descriptors: no agent's fault, and three of these stalled every agent in the team.
		r.sayExhaustion(cause, fmt.Sprintf("%s for %s", where, agent))
		return nil
	}
	*actions = append(*actions, fmt.Sprintf("%s: %s: %v", agent, where, cause))
	r.logf("  %s: %s: %v", agent, where, cause)
	stopped, raised, err := r.Stop(agent, sessionstate.Cause{Kind: verdict.StuckHandoff, What: "failed attempts", Why: fmt.Sprintf("%s: %v", where, cause)})
	if raised {
		r.logf("  %s: STALLED after %d failed attempts", agent, stopped.StopTries)
	}
	return err
}

// StallAgent is stallAgent for a caller outside the package: the tick counts one agent's failing turn against it the same way.
func (r *Reconciler) StallAgent(agent string, actions *[]string, cause error, where string) error {
	return r.stallAgent(agent, actions, cause, where)
}

// Reconcile is the one unconditional pass at startup: crossings missed while the daemon was down, handoffs left in flight by a kill,
// and wake_at deadlines that elapsed with nobody listening.
func (r *Reconciler) Reconcile() ([]string, error) {
	now := r.now()
	actions, err := r.ExpireHandoffs()
	if err != nil {
		return actions, err
	}
	// Finish the handoffs still in flight from the step they reached: a log line claiming a resume is not a resume.
	rows, err := sessionstate.Ends(r.Q)
	if err != nil {
		return actions, err
	}
	for _, h := range rows {
		if err := r.Ports.ResumeHandoff(r.Q, h); err != nil {
			if !ownFailure(err) {
				return actions, err
			}
			// One agent's unreadable row must not leave every other handoff, and every due wake below, unresolved.
			if e := r.stallAgent(h.Agent, &actions, err, fmt.Sprintf("could not resume handoff from step '%s'", h.Step)); e != nil {
				return actions, e
			}
			continue
		}
		actions = append(actions, fmt.Sprintf("%s: resumed in-flight handoff from step '%s'", h.Agent, h.Step))
	}

	due, err := db.DueAgents(r.Q, now)
	if err != nil {
		return actions, err
	}
	for _, row := range due {
		agent := row.Agent
		if row.State != states.Parked && row.State != states.Degraded {
			continue
		}
		closed := row.Closed()
		// A closed agent has no session left to notice its own wake_at, so it is woken here, before the deadline is cleared: a wake that
		// failed - the dead terminal a reboot leaves is the ordinary way - has to stay due, or the agent sleeps until a human looks.
		waiting := false
		if closed && row.Terminal.String != "" {
			if waiting, err = r.Ports.WaitingFor(r.Q, agent); err != nil {
				return actions, err
			}
		}
		if waiting {
			ok, why, err := r.Ports.WakeAgent(r.Q, agent)
			if err != nil {
				if !ownFailure(err) {
					return actions, err
				}
				if e := r.stallAgent(agent, &actions, err, "could not wake at reconciliation"); e != nil {
					return actions, e
				}
				continue
			}
			if !ok {
				actions = append(actions, fmt.Sprintf("%s: could not wake at reconciliation, still due - %s", agent, why))
				continue
			}
			actions = append(actions, agent+": woken at reconciliation")
		}
		next, err := r.Ports.QueuedOrIdle(r.Q, agent, "woke from "+row.State+" at reconciliation", row)
		if err != nil {
			return actions, err
		}
		if next == "" {
			continue
		}
		actions = append(actions, fmt.Sprintf("%s: %s -> %s (wake_at was %s)", agent, row.State, next, intOrNone(row.WakeAt.Int64, row.WakeAt.Valid)))
	}

	// Agents we know about but have no state row for.
	have := map[string]bool{}
	all, err := db.AllAgentStates(r.Q)
	if err != nil {
		return actions, err
	}
	for _, s := range all {
		have[s.Agent] = true
	}
	var fresh []string
	for _, a := range r.Ports.Agents() {
		if !have[a] {
			fresh = append(fresh, a)
		}
	}
	sort.Strings(fresh)
	for _, a := range fresh {
		created, err := sessionstate.RegisterIfMissing(r.Q, a)
		if err != nil {
			return actions, err
		}
		if !created {
			continue
		}
		actions = append(actions, a+": IDLE (first seen)")
	}
	for _, a := range actions {
		r.logf("  reconcile: %s", a)
	}
	return actions, nil
}

func intOrNone(n int64, ok bool) string {
	if !ok {
		return "None"
	}
	return fmt.Sprint(n)
}

// closeStall resolves the decisions a lifted stall raised (those whose body starts with one of prefixes), then the stall: decision first, row second, so a lift whose close failed
// does not strand the decision, and a kept stall is retried on the next tick.
func (r *Reconciler) closeStall(agent string, expected *db.AgentState, actions *[]string, prefixes []string, what string) error {
	var afterCommit []func() error
	const endStop = true
	lifted, err := sessionstate.LiftIf(r.Q, expected, "the "+what+" is answered; the stall is lifted", endStop, func(tx db.Q) error {
		for _, prefix := range prefixes {
			ids, err := db.OpenDecisionCardIDs(tx, agent, prefix, nil)
			if err != nil {
				return err
			}
			for _, id := range ids {
				after, err := r.Ports.Resolve(tx, id, "cleared - its "+what+" is answered")
				if err != nil {
					return fmt.Errorf("close decision %d: %w", id, err)
				}
				if after != nil {
					afterCommit = append(afterCommit, after)
				}
			}
			ids, err = db.OpenDecisionCardIDs(tx, agent, prefix, nil)
			if err != nil {
				return err
			}
			if len(ids) > 0 {
				return fmt.Errorf("decision remains open")
			}
		}
		return nil
	})
	if err != nil {
		r.logf("  %s: could not close decision (%v); the stall stays", agent, err)
		return nil
	}
	if !lifted {
		return nil
	}
	for _, after := range afterCommit {
		if err := after(); err != nil {
			r.logf("  %s: could not finish closing a decision: %v", agent, err)
		}
	}
	r.Ports.RefreshView(r.Q, agent)
	*actions = append(*actions, fmt.Sprintf("%s: STALLED -> IDLE (its %s is answered)", agent, what))
	r.logf("  %s: its %s is answered; the stall is lifted", agent, what)
	return nil
}

// Sweep asks the world what is true and corrects the record where it is not. It corrects only what it observed rather than inferred:
// a terminal the host does not list is gone, and a session with no process is not running. Where the only evidence is a probe it wants
// two witnesses before it moves.
func (r *Reconciler) Sweep(actions *[]string) error {
	if err := r.dropUnregistered(actions); err != nil {
		return err
	}
	names := r.Ports.Agents()
	terminals := map[string]string{}
	for _, a := range names {
		t, err := db.Terminal(r.Q, a)
		if err != nil {
			return err
		}
		terminals[a] = t
	}
	mark, err := db.EventMark(r.Q)
	if err != nil {
		return err
	}
	seen := r.Ports.Observe(names, terminals)
	type suspect struct {
		agent string
		row   *db.AgentState
	}
	var suspects []suspect

	for _, agent := range names {
		row, err := db.GetAgentState(r.Q, agent)
		if err != nil {
			return err
		}
		if row == nil {
			continue
		}
		o := seen[agent]
		handle := row.Terminal.String
		if handle != terminals[agent] {
			continue
		}
		valid, err := observed(r.Q, agent, handle, mark, func(db.Q) error { return nil })
		if err != nil {
			return err
		}
		if !valid {
			continue
		}
		closed := row.Closed()

		// The house is gone: nothing may be delivered to it and nothing closed in it, and both key on having a terminal, so dropping
		// the handle is the whole correction. The worktree stays: it is the only record of where this agent's work lives.
		if o.TerminalAlive != nil && !*o.TerminalAlive && handle != "" {
			said := agent + ": terminal is gone; handle dropped"
			sid := ""
			if !closed {
				sid = r.Ports.ResumableSession(r.Q, agent)
				said += "; recorded as closed (resume " + orUnknown(sid) + ")"
			}
			changed, err := observed(r.Q, agent, handle, mark, func(tx db.Q) error {
				if err := sessionstate.Terminal(tx, agent, "", row.Worktree.String); err != nil {
					return err
				}
				if _, err := db.AddEvent(tx, agent, "terminal_gone", db.KV{K: "handle", V: handle}); err != nil {
					return err
				}
				if !closed {
					return sessionstate.Ended(tx, agent, sid, "terminal gone")
				}
				return nil
			})
			if err != nil {
				return err
			}
			if !changed {
				continue
			}
			*actions = append(*actions, said)
			r.Log("  " + said)
			r.Ports.RefreshView(r.Q, agent)
			continue
		}

		if closed && stalledAs(row, verdict.StuckLogin) {
			r.Ports.LiftLogin(r.Q, agent, row, actions) // no session to see: the account working again is the retry
		}

		// Whether a session is running is only answerable about an agent whose terminal was just confirmed; without that, "no process"
		// is as likely to mean "we could not look".
		if _, _, remote := term.OnRunner(handle); remote && !closed && o.TerminalAlive != nil && *o.TerminalAlive &&
			!o.SessionSeen && stalledAs(row, verdict.StuckLogin) {
			// The runner's heartbeat can confirm login recovery without exposing its session PID.
			r.Ports.LiftLogin(r.Q, agent, row, actions)
		}
		if o.TerminalAlive == nil || !*o.TerminalAlive || !o.SessionSeen {
			continue
		}
		alive := o.SessionPID != nil

		if alive && stalledAs(row, verdict.StuckTrust) {
			if r.Ports.Term.TrustPromptGone(handle) {
				if err := r.closeStall(agent, row, actions, TrustStallPrefixes(agent), "folder-trust prompt"); err != nil {
					return err
				}
			}
			if row, err = db.GetAgentState(r.Q, agent); err != nil {
				return err
			}
		}
		if alive && stalledAs(row, verdict.StuckDialog) {
			seenB := r.Ports.Term.ScreenBlocker(handle)
			if seenB == nil || seenB.Kind == term.Backgrounded {
				if err := r.closeStall(agent, row, actions, nil, DialogStall); err != nil {
					return err
				}
			}
			if row, err = db.GetAgentState(r.Q, agent); err != nil {
				return err
			}
		}
		if alive && row.State == states.Stalled {
			r.Ports.LiftLogin(r.Q, agent, row, actions)
			if row, err = db.GetAgentState(r.Q, agent); err != nil {
				return err
			}
		}

		// A session running is a start that took, however late: the stop the starts raised ends, its tries too.
		if alive && (stoppedAs(row, verdict.StuckStart) || stoppedAs(row, verdict.StuckWake)) {
			if err := r.started(agent); err != nil {
				return err
			}
			*actions = append(*actions, agent+": the stop is over (it is running after all)")
			r.logf("  %s: a session is running; the stop is over", agent)
			if row, err = db.GetAgentState(r.Q, agent); err != nil {
				return err
			}
		}

		switch {
		case alive && !closed && row.State == states.Queued:
			if err := sessionstate.Up(r.Q, agent); err != nil {
				return err
			}
		case alive && closed:
			// It came back without us - a human relaunched it, or a resume landed that we never recorded. Believing our own note would
			// close it a second time on top of a live session.
			if err := sessionstate.Up(r.Q, agent); err != nil {
				return err
			}
			*actions = append(*actions, agent+": a session is running; the closed mark was wrong")
			r.logf("  %s: running again (pid %d); cleared the closed mark", agent, *o.SessionPID)
		case !alive && !o.Ended && closed && handle != "" && row.ClosedAt.Valid && r.startedSince(agent, row.ClosedAt.Int64) && r.Ports.StillDrawn(handle):
			// A session announced itself by its start hook after the close, and its screen draws it, while the table lists none (a runner's,
			// or a terminal the table cannot follow). The closed mark is stale: left, nothing wakes the agent for want of work, and its
			// silent turn never reads as hung.
			if err := sessionstate.Up(r.Q, agent); err != nil {
				return err
			}
			*actions = append(*actions, agent+": a session started after the close and is drawn; the closed mark was wrong")
			r.logf("  %s: a session started after the close and is drawn on its terminal; cleared the closed mark", agent)
		case !alive && !o.Ended && !closed && handle != "" && r.Ports.StillDrawn(handle):
			// The table lists no session but the screen draws one: the table missed a live session, and recording it closed would have a
			// wake type a launch line at it. Left as it is; the next reading either lists it or the screen clears.
			if r.saidDrawn == nil {
				r.saidDrawn = map[string]string{}
			}
			if r.saidDrawn[agent] != handle {
				r.saidDrawn[agent] = handle
				r.logf("  %s: the process table lists no session but one is drawn on its terminal; not recorded as closed", agent)
			}
		case !alive && !closed && handle != "":
			// It died, or a human ended it. Recording it closed is what makes work arriving wake it instead of being typed at bash.
			sid := r.Ports.ResumableSession(r.Q, agent)
			var sv any
			if sid != "" {
				sv = sid
			}
			var endActions []string
			changed, err := observed(r.Q, agent, handle, mark, func(tx db.Q) error {
				if o.Ended {
					copy := *r
					copy.Q = tx
					if err := copy.noteRunnerEnd(agent, &endActions); err != nil {
						return err
					}
				}
				if err := sessionstate.Ended(tx, agent, sid, "session ended without us"); err != nil {
					return err
				}
				_, err := db.AddEvent(tx, agent, "session_gone", db.KV{K: "session", V: sv})
				return err
			})
			if err != nil {
				return err
			}
			if !changed {
				continue
			}
			*actions = append(*actions, endActions...)
			*actions = append(*actions, agent+": its session is gone; recorded as closed")
			r.logf("  %s: session gone; recorded as closed (resume %s)", agent, orUnknown(sid))
			r.Ports.RefreshView(r.Q, agent)
		case alive && row.State == states.Running:
			suspects = append(suspects, suspect{agent, row})
		}
	}

	// The second witness is the only thing here that costs: a "not idle" answer takes the probe's full timeout. One per tick bounds the
	// tick at one probe however many are stuck, round-robin so a merely busy agent cannot hold the slot from the stuck one behind it.
	if len(suspects) > 0 {
		s := suspects[r.probeTurn%len(suspects)]
		r.probeTurn++
		return r.unstickRunning(s.agent, s.row, actions)
	}
	return nil
}

func orUnknown(s string) string {
	if s == "" {
		return "unknown"
	}
	return s
}

// SilentMinutes is how long this agent has read RUNNING with nothing heard, if too long: the first of the two witnesses, and the only
// one that costs nothing. -1 when verdict.Silent does not call its turn hung.
func SilentMinutes(q db.Q, agent string, row *db.AgentState, now int64) (int64, error) {
	if row == nil || row.State != states.Running {
		return -1, nil
	}
	last, _, err := db.LastActivity(q, agent)
	if err != nil {
		return -1, err
	}
	mins, hung := verdict.Silent(true, last, row.ClosedAt.Valid && row.ClosedAt.Int64 != 0, row.Terminal.String != "", now)
	if !hung {
		return -1, nil
	}
	return mins, nil
}

// unstickRunning: RUNNING is the label that takes an agent out of service, so one that entered it and never left is ignored by the
// daemon while every screen reports it working. This correction rests on a probe, not a fact, and getting it wrong closes an agent
// that is working - so it wants two witnesses that share no source: our own events say nothing has been heard for longer than a
// session may idle, and the terminal host says the terminal is not mid-turn.
func (r *Reconciler) unstickRunning(agent string, row *db.AgentState, actions *[]string) error {
	mins, err := SilentMinutes(r.Q, agent, row, r.now())
	if err != nil || mins < 0 {
		return err
	}
	handle := row.Terminal.String
	mark, err := db.EventMark(r.Q)
	if err != nil {
		return err
	}
	t := r.Ports.Term
	if handle == "" || !t.Available() || !t.IdleNow(handle) {
		return nil
	}
	// idle_now reads a permission prompt or a dialog as idle too; an agent at an unanswered prompt is legitimately waiting on the one
	// thing that has its own path to the founder, and flipping it to IDLE would let delivery type new work over it.
	if t.ScreenBlocker(handle) != nil {
		return nil
	}
	ended := false
	_, err = observed(r.Q, agent, handle, mark, func(tx db.Q) error {
		current, err := db.GetAgentState(tx, agent)
		if err != nil {
			return err
		}
		mins, err = SilentMinutes(tx, agent, current, r.now())
		if err != nil || mins < 0 {
			return err
		}
		if err := sessionstate.TurnEnded(tx, agent, fmt.Sprintf("RUNNING with nothing heard for %dm, and idle", mins)); err != nil {
			return err
		}
		if _, err := db.AddEvent(tx, agent, "unstuck", db.KV{K: "was", V: states.Running}, db.KV{K: "silent_minutes", V: mins}); err != nil {
			return err
		}
		ended = true
		return nil
	})
	if err != nil || !ended {
		return err
	}
	*actions = append(*actions, fmt.Sprintf("%s: RUNNING for %dm with nothing heard; back to IDLE", agent, mins))
	r.logf("  %s: stuck in RUNNING for %dm and idle at its prompt - back to IDLE", agent, mins)
	return nil
}

// dropUnregistered drops the agent_state row of a name no agent directory backs and no terminal holds: written for a name that never
// was an agent, and a retired agent's row goes with it. A listing that cannot be read, or is empty, says nothing about who is registered
// (a structured agent's row has no terminal by design), so nothing is dropped on it.
func (r *Reconciler) dropUnregistered(actions *[]string) error {
	list, err := r.Ports.Registered()
	if err != nil || len(list) == 0 {
		if err != nil {
			r.logf("  the agents could not be listed (%v); no state row is dropped this tick", err)
		}
		return nil
	}
	registered := map[string]bool{}
	for _, a := range list {
		registered[a] = true
	}
	rows, err := db.AllAgentStates(r.Q)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if !registered[row.Agent] && row.Terminal.String == "" {
			if err := sessionstate.Removed(r.Q, row.Agent); err != nil {
				return err
			}
			if err := db.ClearSwitch(r.Q, row.Agent); err != nil {
				return err
			}
			*actions = append(*actions, row.Agent+": no such agent; its state row is dropped")
		}
	}
	return nil
}

// stalledAs is whether the row is stalled, and for this kind of stall.
func stalledAs(row *db.AgentState, k verdict.StuckKind) bool {
	return row != nil && row.State == states.Stalled && stoppedAs(row, k)
}

// stoppedAs is whether the row's stop record is of this kind, whatever state it is in.
func stoppedAs(row *db.AgentState, k verdict.StuckKind) bool {
	return row != nil && verdict.ParseStuckKind(row.StopKind.String) == k
}
