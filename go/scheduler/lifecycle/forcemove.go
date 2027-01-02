package lifecycle

import (
	"fmt"
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/timefmt"
)

func moveByKey(agent string) string { return "move_by:" + agent }

// ForceMove is agent.move: a person's move of the agent to dest. An idle agent's live session moves now, through the handoff's own move,
// and a closed agent's next wake starts it there. One mid-turn keeps the move, one per agent (a later call replaces its
// target), and RunPendingMove runs it when the turn ends. Nothing is ended unless dest takes one more agent. by is recorded on the event.
// model, "" for none, is the model it runs on dest, which a move to another tool's account must name: it is written as the move runs.
// Whether it did or kept it and what it says; a refusal is the first false.
func (v *Mover) ForceMove(agent, dest, model, by string) (ok bool, said string, err error) {
	defer catch(&err)
	m := v.M
	defer m.lockAgent(agent)()
	row := must(db.GetAgentState(m.Q, agent))
	if end := must(sessionstate.CurrentEnd(m.Q, agent)); end != nil {
		return v.replaceEndMove(*end, row, dest, model, by)
	}
	if why := v.livePhase(row); why != "" {
		return false, why, nil
	}
	if why := v.moveRefused(agent, dest, model, row); why != "" {
		return false, why, nil
	}
	if row.Closed() || v.turnOver(agent) {
		ok, said = v.moveIdle(agent, dest, model, by, row)
		return ok, said, nil
	}
	v.reserve(agent, dest, model, by, db.SwitchScheduled)
	return true, fmt.Sprintf("%s is mid-turn: it moves to %s when the turn ends (by %s)", addr.Ref(agent), m.name(dest), addr.Ref(by)), nil
}

// MoveRefusal is why ForceMove of the agent to dest (with model) would refuse now, "" when it would not, and nothing is changed.
func (v *Mover) MoveRefusal(agent, dest, model string) (why string, err error) {
	defer catch(&err)
	m := v.M // no agent lock: it only reads, and ForceMove asks again under the lock when the owner approves
	row := must(db.GetAgentState(m.Q, agent))
	if end := must(sessionstate.CurrentEnd(m.Q, agent)); end != nil {
		return v.endMoveDestinationRefusal(*end, dest, model, row), nil
	}
	if why := v.livePhase(row); why != "" {
		return why, nil
	}
	return v.moveRefused(agent, dest, model, row), nil
}

// MoveNow is agent.move_now: the agent's move, to dest or with dest "" the one it keeps, starts now. A turn under way is ended by stop,
// under the agent's lock so it cannot hit the note's turn; RunPendingMove moves it once its handoff note is in. A turn stop cannot end
// keeps the move for the turn's end, where it can still be cancelled. model is ForceMove's; with dest "" the kept move's model goes with it.
func (v *Mover) MoveNow(agent, dest, model, by string, stop func() error) (ok bool, said string, err error) {
	defer catch(&err)
	m := v.M
	defer m.lockAgent(agent)()
	mark := must(db.EventMark(m.Q))
	row := must(db.GetAgentState(m.Q, agent))
	s := must(db.LiveSwitch(m.Q, row, m.now()))
	if s != nil && s.Phase == db.SwitchSaving && strings.HasPrefix(s.Waits, BackgroundWaits) &&
		row.State != states.Handoff && row.State != states.Stalled && m.agentState(agent).PastTurn() &&
		!must(db.HasSessionEnd(m.Q, agent)) {
		ok, said = v.moveOffBackground(agent, dest, model, by, s, row, mark)
		return ok, said, nil
	}
	if dest == "" {
		if !s.Pending() {
			return false, addr.Ref(agent) + " has no move waiting; name the account to move it to", nil
		}
		dest = s.To
		model, _ = must2(db.Meta(m.Q, db.MoveModelMeta(agent)))
	}
	if end := must(sessionstate.CurrentEnd(m.Q, agent)); end != nil {
		return v.replaceEndMove(*end, row, dest, model, by)
	}
	if why := v.livePhase(row); why != "" {
		return false, why, nil
	}
	if why := v.moveRefused(agent, dest, model, row); why != "" {
		return false, why, nil
	}
	if row.Closed() {
		ok, said = v.moveIdle(agent, dest, model, by, row)
		return ok, said, nil
	}
	if m.sessionBusy(agent) {
		if err := stop(); err != nil {
			v.reserve(agent, dest, model, by, db.SwitchScheduled)
			return true, fmt.Sprintf("%s's turn could not be stopped (%v): it moves to %s when the turn ends (by %s)", addr.Ref(agent), err, m.name(dest), addr.Ref(by)), nil
		}
	}
	v.reserve(agent, dest, model, by, db.SwitchStopping)
	return true, fmt.Sprintf("%s moves to %s once its handoff note is in (by %s)", addr.Ref(agent), m.name(dest), addr.Ref(by)), nil
}

// moveOffBackground is MoveNow on a move that waits on the agent's background work: the move goes at once, to dest or with dest ""
// where the daemon's own plan takes it, and its close ends the work, as past the background wait setting but with no note asked: a person's order is
// not held for one. The next session is told what was stopped.
func (v *Mover) moveOffBackground(agent, dest, model, by string, s *db.AccountSwitch, row *db.AgentState, mark int64) (bool, string) {
	m := v.M
	if dest != "" {
		if why := v.moveRefused(agent, dest, model, row); why != "" {
			return false, why
		}
	}
	there, why := v.closePlan(agent, s.Cause, dest, model)
	if there == "" {
		return false, fmt.Sprintf("%s stays on %s: %s", addr.Ref(agent), m.name(s.From), why)
	}
	bg, now := v.E.BackgroundWork(m.Q, agent), m.now()
	waited := now - v.backgroundWaitSince(agent, now)
	v.log("  %s: move now by %s past background work (%s) after %s: %s", agent, by, bg.Words, timefmt.Ago(waited), bg.Lines)
	_, stale := v.perform(agent, HandoffTrigger{Kind: s.Cause, By: by, Reason: fmt.Sprintf("moved now by %s past background work: %s -> %s", by, m.name(s.From), m.name(there))}, dest, model, row, mark)
	if stale {
		return false, "the session changed before the move; try again"
	}
	if landed := must(db.GetAgentState(m.Q, agent)); landed != nil && landed.Account.Valid && landed.Account.String != s.From {
		must(db.AddEventAt(m.Q, now, agent, MovedPastBackgroundKind, db.KV{K: "kind", V: s.Cause}, db.KV{K: "jobs", V: bg.Words},
			db.KV{K: "waited_s", V: waited}, db.KV{K: "by", V: by}))
		return true, fmt.Sprintf("%s moved %s -> %s (by %s); its background work was stopped", addr.Ref(agent), m.name(s.From), m.name(landed.Account.String), addr.Ref(by))
	}
	return false, fmt.Sprintf("%s did not move: its session did not close, or the new one did not start on %s - it stays on %s", addr.Ref(agent), m.name(there), m.name(s.From))
}

// CancelMove is agent.move_cancel: the move the agent keeps for its turn's end is dropped. Too late once move_now has stopped the turn.
func (v *Mover) CancelMove(agent string) (ok bool, said string, err error) {
	defer catch(&err)
	m := v.M
	defer m.lockAgent(agent)()
	s := must(db.LiveSwitch(m.Q, must(db.GetAgentState(m.Q, agent)), m.now()))
	switch {
	case !s.Pending():
		return false, addr.Ref(agent) + " has no move waiting", nil
	case s.Phase == db.SwitchStopping:
		return false, fmt.Sprintf("too late: %s's turn was stopped for the move to %s and its note is being written", addr.Ref(agent), m.name(s.To)), nil
	}
	check(db.ClearSwitch(m.Q, agent))
	check(db.SetMeta(m.Q, db.MoveModelMeta(agent), ""))
	m.refreshView(agent)
	v.log("  %s: the move to %s is cancelled", agent, s.To)
	return true, fmt.Sprintf("%s stays on %s: the move to %s is cancelled", addr.Ref(agent), m.name(s.From), m.name(s.To)), nil
}

// RunPendingMove runs the person's move the agent keeps once what it waits for is over: the turn's end for a scheduled one; for one
// move_now stopped, the note (NoteHold) and the turn that writes it, or NoteWaitStaleS since the stop, past which it moves on the daemon's
// own record. A target that cannot take it then clears the move and leaves a move_failed line, never retried. Whether it acted.
func (v *Mover) RunPendingMove(agent string) (acted bool, err error) {
	defer catch(&err)
	m := v.M
	if s := must(db.GetSwitch(m.Q, agent)); !s.Pending() {
		return false, nil // the common case, read without the lock a person's move holds through its close and wake
	}
	defer m.lockAgent(agent)()
	row := must(db.GetAgentState(m.Q, agent))
	// An owed move counts here: it already says where the agent starts next, and the kept move runs after that start.
	if must(sessionstate.CurrentEnd(m.Q, agent)) != nil {
		return false, nil
	}
	now := m.now()
	s := must(db.LiveSwitch(m.Q, row, now))
	if !s.Pending() {
		return false, nil
	}
	if m.Agents.CurrentAccount(m.Q, agent) == s.To {
		check(db.ClearSwitch(m.Q, agent))
		check(db.SetMeta(m.Q, db.MoveModelMeta(agent), ""))
		return true, nil
	}
	closed := row.Closed()
	if !closed {
		switch {
		case !m.sessionAlive(agent):
			return false, nil // a session ending or starting: it is judged when it is one or the other
		case s.Phase == db.SwitchScheduled && !v.turnOver(agent):
			return false, nil
		case s.Phase == db.SwitchStopping && now-s.Since <= db.NoteWaitStaleS && (m.sessionBusy(agent) || v.E.NoteHold(m.Q, agent, "forced", now)):
			return false, nil
		}
	}
	by, _ := must2(db.Meta(m.Q, moveByKey(agent)))
	model, _ := must2(db.Meta(m.Q, db.MoveModelMeta(agent)))
	why := "it broke off; the daemon log says why"
	defer func() {
		if why != "" {
			v.M.moveFailed(agent, s.To, why)
		}
	}()
	if why = v.moveRefused(agent, s.To, model, row); why == "" {
		var ok bool
		if ok, why = v.moveIdle(agent, s.To, model, by, row); ok {
			why = ""
		}
	} else {
		check(db.ClearSwitch(m.Q, agent))
		check(db.SetMeta(m.Q, db.MoveModelMeta(agent), ""))
	}
	return true, nil
}

// turnOver is whether the agent's turn has ended for a move: idle, or stopped at the usage limit (its dialog up, or quiet since).
func (v *Mover) turnOver(agent string) bool {
	if !v.M.sessionBusy(agent) || v.E.LimitDialogOpen(agent) {
		return true
	}
	at, stopped := v.E.AtLimit(v.M.Q, agent)
	return stopped && v.M.now()-at >= states.LimitSettleS
}

// reserve keeps a person's move of the agent to dest, with the model it names ("" for none), at phase, replacing the one it kept.
func (v *Mover) reserve(agent, dest, model, by, phase string) {
	m := v.M
	check(db.SetMeta(m.Q, moveByKey(agent), by))
	check(db.SetMeta(m.Q, db.MoveModelMeta(agent), model))
	m.noteSwitch(agent, "forced", m.Agents.CurrentAccount(m.Q, agent), dest, phase)
	v.log("  %s: keeps a move to %s (%s, by %s)", agent, dest, phase, by)
}

// livePhase refuses a person's move while another switch of the agent is under way or move_now has stopped its turn, "" otherwise.
func (v *Mover) livePhase(row *db.AgentState) string {
	m := v.M
	s := must(db.LiveSwitch(m.Q, row, m.now()))
	if s == nil || s.Phase == db.SwitchWaiting || s.Phase == db.SwitchScheduled {
		return ""
	}
	return fmt.Sprintf("%s is already switching accounts (%s %s -> %s)", addr.Ref(row.Agent), s.Phase, m.name(s.From), m.name(s.To))
}

// moveRefused is why a person's move of the agent to dest cannot happen now, "" when it can: an account that is not there, the one it
// is on, no session, a handoff under way or a stall, or what CanChoose refuses (forcedPlan): not logged in on the agent's machine, a
// pin, another tool's account with no model of it named, a model that account cannot run, or no room for the agent on that model.
func (v *Mover) moveRefused(agent, dest, model string, row *db.AgentState) string {
	m := v.M
	if why := v.endMoveRefusal(agent); why != "" {
		return why
	}
	switch {
	case !slices.Contains(paths.ListAccounts(m.Home), dest):
		return fmt.Sprintf("account '%s' does not exist", dest)
	case m.Agents.CurrentAccount(m.Q, agent) == dest:
		return fmt.Sprintf("%s is already on %s", addr.Ref(agent), m.name(dest))
	case row == nil || !row.Closed() && !m.sessionAlive(agent):
		return addr.Ref(agent) + " has no session to move"
	case row.State == states.Handoff || row.State == states.Stalled:
		return fmt.Sprintf("%s is %s", addr.Ref(agent), row.State)
	}
	if model != "" && v.E.ApplyEndModel == nil {
		return "no model can be written here - not moving " + addr.Ref(agent)
	}
	if room, why := v.forcedPlan(agent, dest, model); room == "" {
		return fmt.Sprintf("%s - not moving %s there", why, addr.Ref(agent))
	}
	return ""
}

func (v *Mover) endMoveRefusal(agent string) string {
	if must(db.HasSessionEnd(v.M.Q, agent)) {
		return fmt.Sprintf("%s is %s", addr.Ref(agent), states.Handoff)
	}
	return ""
}

func (v *Mover) endMoveDestinationRefusal(end sessionstate.End, dest, model string, row *db.AgentState) string {
	m := v.M
	agent := end.Agent
	if !slices.Contains(paths.ListAccounts(m.Home), dest) {
		return fmt.Sprintf("account '%s' does not exist", dest)
	}
	if row == nil {
		return addr.Ref(agent) + " has no session to move"
	}
	if end.Step == "starting" && end.LaunchRev == end.Rev && end.NextAccount == dest {
		release, free := m.Typing.TakeTerminal(agent)
		if !free {
			return fmt.Sprintf("%s is already starting on %s", addr.Ref(agent), m.name(dest))
		}
		release()
	}
	if m.Agents.CurrentAccount(m.Q, agent) == dest && (end.NextAccount == "" || end.NextAccount == dest) {
		return fmt.Sprintf("%s is already on %s", addr.Ref(agent), m.name(dest))
	}
	if model != "" && v.E.ApplyEndModel == nil {
		return "no model can be written here - not moving " + addr.Ref(agent)
	}
	var was *RunsAs
	if end.Applied != "" {
		check(sessionstate.WithoutEndModel(m.Q, end, func(q db.Q) error {
			cfg, err := team.NewRosterOn(q, m.Home).Read(agent)
			if err != nil {
				return err
			}
			vendor, chosenModel, _ := team.Parts(cfg)
			pin, _ := cfg["account"].(string)
			was = &RunsAs{Vendor: vendor, Model: chosenModel, Pin: strings.TrimSpace(pin)}
			return nil
		}))
	}
	if room, why := v.forcedPlan(agent, dest, model, was); room == "" {
		return fmt.Sprintf("%s - not moving %s there", why, addr.Ref(agent))
	}
	return ""
}

// replaceEndMove records a person's account and model together; the close's process proof is untouched.
func (v *Mover) replaceEndMove(current sessionstate.End, row *db.AgentState, dest, model, by string) (bool, string, error) {
	if why := v.endMoveDestinationRefusal(current, dest, model, row); why != "" {
		return false, why, nil
	}
	if by == "" {
		by = must(addr.OwnerOf(v.M.Q, current.Agent))
	}
	requested := sessionstate.End{Agent: current.Agent, ID: sessionstate.NewEndID(), Step: current.Step, StepAt: v.M.now(), Why: "forced", AskedBy: by, Next: "fresh", NextAccount: dest, NextModel: model}
	// No session is left to end and no start is under way: the next wake makes the move.
	closed := row.Closed() && current.Step == "starting" && must(db.WakeLaunchOf(v.M.Q, current.Agent)) == nil
	if current.Step == "starting" {
		requested.Start = current.Start // a restart not yet made is still owed
	}
	end, outcome, err := sessionstate.ReplaceEndByIDWith(v.M.Q, current, requested, func(q db.Q) error {
		if err := db.ClearSwitch(q, current.Agent); err != nil {
			return err
		}
		return db.SetMeta(q, db.MoveModelMeta(current.Agent), "")
	})
	if err != nil {
		return false, "", err
	}
	if end == nil || outcome != sessionstate.EndChanged {
		return false, "the session end changed before the move", nil
	}
	if closed {
		return true, v.owedToNextWake(current.Agent, dest, by, row), nil
	}
	return true, fmt.Sprintf("%s moves to %s once its session ends", addr.Ref(current.Agent), v.M.name(dest)), nil
}

// owedToNextWake follows a move kept for a closed agent: it no longer waits for its old account's limit, and this is what it says.
func (v *Mover) owedToNextWake(agent, dest, by string, row *db.AgentState) string {
	v.wakeFromLimit(agent, row)
	v.M.refreshView(agent)
	return fmt.Sprintf("%s is closed: its next wake starts it on %s (moved by %s)", addr.Ref(agent), v.M.name(dest), addr.Ref(by))
}

// moveIdle moves an agent that moveRefused lets go, under its lock: a closed one owes the move to its next wake. A model it names is
// written first, so the session it starts on dest runs it and nothing else restarts the agent for it; a move that does not land puts
// the model back.
func (v *Mover) moveIdle(agent, dest, model, by string, row *db.AgentState) (bool, string) {
	m := v.M
	here := m.Agents.CurrentAccount(m.Q, agent)
	if row.Closed() {
		if by == "" {
			by = must(addr.OwnerOf(m.Q, agent))
		}
		requested := sessionstate.End{Agent: agent, ID: sessionstate.NewEndID(), Step: "starting", StepAt: m.now(), Why: "forced", AskedBy: by, Next: "fresh", NextAccount: dest, NextModel: model}
		_, outcome, err := sessionstate.AskEndWith(m.Q, requested, sessionstate.EndNow, func(q db.Q) error {
			if err := db.ClearSwitch(q, agent); err != nil {
				return err
			}
			return db.SetMeta(q, db.MoveModelMeta(agent), "")
		})
		check(err)
		if outcome != sessionstate.EndBegan {
			return false, "the session end changed before the move"
		}
		return true, v.owedToNextWake(agent, dest, by, row)
	}
	if _, err := v.performHandoff(agent, HandoffTrigger{Kind: "forced", By: by, Reason: fmt.Sprintf("forced by %s: %s -> %s", by, m.name(here), m.name(dest))}, dest, model); err != nil {
		return false, err.Error()
	}
	landed := must(db.GetAgentState(m.Q, agent))
	if landed == nil || landed.Account.String != dest {
		return false, fmt.Sprintf("%s did not move (mid-turn, or the new session did not start on %s) - it stays on %s", addr.Ref(agent), m.name(dest), m.name(here))
	}
	must(db.AddEvent(m.Q, agent, "forced_move", db.KV{K: "from", V: here}, db.KV{K: "to", V: dest}, db.KV{K: "by", V: by}))
	return true, fmt.Sprintf("%s moved %s -> %s (forced by %s)", addr.Ref(agent), m.name(here), m.name(dest), addr.Ref(by))
}

// wakeFromLimit brings forward the wake of an agent parked until its account's limit resets: moved, it waits for that reset no more.
func (v *Mover) wakeFromLimit(agent string, row *db.AgentState) {
	m := v.M
	if verdict.ParkReason(row.ParkReason.String) == verdict.ParkWall && row.WakeAt.Int64 > m.now() {
		check(sessionstate.MoveEndsWait(m.Q, agent, states.MovingMark, m.now()))
	}
}
