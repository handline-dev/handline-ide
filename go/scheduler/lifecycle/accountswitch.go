package lifecycle

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/textsafe"
)

// LaunchRefusedKind is the event of a launch the daemon refused, which says the account or the agent cannot start and that no session is coming.
const LaunchRefusedKind = "launch_refused"

const noRoomMessage = "no account can take one more agent"

// NoRoomWake checks the launcher's refusal for the last wake. A screen can truncate it or still show an older command.
func (l *Launcher) NoRoomWake(agent string, since int64) bool {
	id, refusal, ok, err := db.LastEvent(l.Q, agent, LaunchRefusedKind)
	if err != nil || !ok {
		return false
	}
	why, _ := refusal["why"].(string)
	blocked, marked := refusal["no_account"].(bool)
	if !marked { // refusals recorded before the launcher identified this cause
		blocked = strings.Contains(why, ": "+noRoomMessage)
	}
	if !blocked {
		return false
	}
	start, _, err := db.LastActivityID(l.Q, agent, []string{"wake_reserved", "launching", "SessionStart"})
	if err != nil || start >= id {
		return false
	}
	failed, found, err := db.LastEventID(l.Q, agent, "wake_failed")
	if err != nil || !found || failed <= id {
		return false
	}
	at, _, err := db.LastEventTS(l.Q, agent, "wake_failed")
	return err == nil && at >= since
}

// noteSwitch writes a step of the agent's account switch and shows it at once: the steps of a move pass inside one tick.
func (m *Manager) noteSwitch(agent, cause, from, to, phase string) {
	check(db.SetSwitch(m.Q, db.AccountSwitch{Agent: agent, Cause: cause, From: from, To: to, Phase: phase, Since: m.now()}))
	m.refreshView(agent)
}

func (m *Manager) refreshView(agent string) {
	if m.RefreshView != nil {
		m.RefreshView(agent)
	}
}

// saving begins the switch a movable trigger starts; waits is what it waits for before the move, "" for not known. A trigger fires every tick
// until it is dealt with, so one under way keeps its step and since, and a saving one takes a newer waits.
func (v *Mover) saving(agent, kind, waits string) {
	if !MovableTrigger(kind) {
		return
	}
	m := v.M
	live := must(db.LiveSwitch(m.Q, must(db.GetAgentState(m.Q, agent)), m.now()))
	switch {
	case live == nil || live.Phase == db.SwitchWaiting:
		check(db.SetSwitch(m.Q, db.AccountSwitch{Agent: agent, Cause: kind, From: m.Agents.CurrentAccount(m.Q, agent), Phase: db.SwitchSaving,
			Waits: waits, Since: m.now()}))
	case live.Phase == db.SwitchSaving && waits != "" && live.Waits != waits:
		live.Waits = waits
		check(db.SetSwitch(m.Q, *live))
	default:
		return
	}
	m.refreshView(agent)
}

// deferredSaving is saving for a handoff put off to a later tick, shown only while closePlan finds an account to move to: with none the close
// will not move, so a saving switch is cleared and a wait is left as it is.
func (v *Mover) deferredSaving(agent, kind, dest, waits string) {
	if !MovableTrigger(kind) {
		return
	}
	if there, _ := v.closePlan(agent, kind, dest); there != "" {
		v.saving(agent, kind, waits)
		return
	}
	m := v.M
	if s := must(db.GetSwitch(m.Q, agent)); s != nil && s.Phase == db.SwitchSaving {
		check(db.ClearSavingSwitch(m.Q, agent))
		m.refreshView(agent)
	}
}

// parkedSwitch is what a park does to the switch: a wait for the wall, none for a park that is no wall, and a move's short retry keeps the
// step it stopped at.
func (v *Mover) parkedSwitch(agent, kind, from string, reason verdict.ParkReason, wake int64) {
	m := v.M
	switch {
	case reason == verdict.ParkWall && wake > m.now():
		m.noteSwitch(agent, kind, from, "", db.SwitchWaiting)
	case reason != verdict.ParkMoving:
		check(db.ClearSwitch(m.Q, agent))
	}
}

// ClosedWait is the wait of a closed agent whose wake an account's wall holds, as the switch a park at that wall records, and when the
// wall rolls over (0 unknown); nil for none. No row records it: it is read from what holds the wake, so it ends when that does.
func (v *Mover) ClosedWait(agent string, row *db.AgentState) (wait *db.AccountSwitch, until int64, err error) {
	defer catch(&err)
	m := v.M
	if !isClosed(row) || row.State == states.Stalled || m.moveOwed(agent, row) != nil { // a moved one waits on where it was sent
		return nil, 0, nil
	}
	if row.Terminal.String == "" && m.keptWorktree(row) == "" { // nothing to wake it in: it gets a new start, which switch_now cannot make
		return nil, 0, nil
	}
	cause := must(m.ClosedWakeCause(agent, row))
	// The wake the hold is on is also a deadline come due, with a message or task still to be told.
	if cause == nil && (!m.wakeDue(row) || !m.waitingFor(agent)) {
		return nil, 0, nil
	}
	w := v.launch().WakeWait(m.Q, agent, row)
	if w == nil || w.Slot { // a paused account or a full workspace is no wall
		return nil, 0, nil
	}
	kind := "usage"
	if w.IsLong {
		kind = "usage_7d"
	}
	// It has waited since something first had to be told to it, not since its session closed.
	since := int64(0)
	if cause != nil {
		for _, r := range cause.Requests {
			if since == 0 || r.TS < since {
				since = r.TS
			}
		}
	}
	since = max(since, row.ClosedAt.Int64)
	// From is its own account, as a parked one's: with no session to resume, the wall named may be the first of the others to lift.
	from := row.Account.String
	if from == "" {
		from = w.Account
	}
	return &db.AccountSwitch{Agent: agent, Cause: kind, From: from, Phase: db.SwitchWaiting, Since: since}, w.Reset, nil
}

// waiting is the wait at a wall the agent is in, nil for none: the one a park recorded, else ClosedWait's, which derived says.
func (v *Mover) waiting(agent string, row *db.AgentState) (wait *db.AccountSwitch, derived bool) {
	m := v.M
	if live := must(db.LiveSwitch(m.Q, row, m.now())); live != nil {
		if live.Phase != db.SwitchWaiting {
			return nil, false
		}
		return live, false
	}
	wait, _, err := v.ClosedWait(agent, row)
	check(err)
	return wait, wait != nil
}

// SwitchOffer is the account to offer a person for an agent waiting at its wall, and since when it waits: the policy wanted a move and no
// account has room, so the closest is offered. "" when it is not waiting, stays by choice, is pinned, or nothing could take it.
func (v *Mover) SwitchOffer(agent string) (to string, since int64, err error) {
	defer catch(&err)
	m := v.M
	row := must(db.GetAgentState(m.Q, agent))
	wait, derived := v.waiting(agent, row)
	if wait == nil {
		return "", 0, nil
	}
	// A closed agent's wake is itself the work waiting.
	if _, _, roomless := v.plan(agent, wait.Cause, derived); !roomless {
		return "", 0, nil
	}
	return v.launch().Closest(agent, v.waitExclude(agent, wait.From)), wait.Since, nil
}

// waitExclude is moveExclude with the account the agent waits on, which this wait found cannot take it.
func (v *Mover) waitExclude(agent, from string) map[string]string {
	exclude := v.moveExclude(agent, from)
	exclude[from] = "the account it waits on"
	return exclude
}

// OfferWords is the switch offer's line for a person, to named as they see it.
func (v *Mover) OfferWords(to string) string {
	return v.M.name(to) + " is the closest, and may reach its limit again soon."
}

// SwitchNow is a person's answer to the offer: the agent waiting at its wall starts on dest, or with dest "" on the closest account, now,
// whatever the room test says of it; a wall, a full account and a pin still refuse. A start that fails leaves it waiting, on a fresh session
// if the old one had to close. by is recorded on the log line.
func (v *Mover) SwitchNow(agent, dest, by string) (ok bool, said string, err error) {
	defer catch(&err)
	m := v.M
	release, mine := m.Typing.TakeTerminal(agent)
	if !mine {
		return false, TypingElsewhere + "; not switching", nil
	}
	defer release()
	defer m.lockAgent(agent)()
	row := must(db.GetAgentState(m.Q, agent))
	wait, derived := v.waiting(agent, row)
	if wait == nil {
		return false, addr.Ref(agent) + " is not waiting for an account", nil
	}
	if dest == "" {
		if dest = m.Launch.Closest(agent, v.waitExclude(agent, wait.From)); dest == "" {
			return false, "no account can take " + addr.Ref(agent) + " now", nil
		}
	}
	if dest == wait.From {
		return false, fmt.Sprintf("%s is already on %s", addr.Ref(agent), m.name(dest)), nil
	}
	if can := m.Launch.CanChoose(agent, dest); !can.OK {
		return false, fmt.Sprintf("%s %s - not moving %s there", m.name(dest), can.Why, addr.Ref(agent)), nil
	}
	alive := m.sessionAlive(agent)
	if !alive && !isClosed(row) {
		return false, addr.Ref(agent) + "'s session is ending; try again in a moment", nil
	}
	if alive && m.sessionBusy(agent) && !v.E.LimitDialogOpen(agent) {
		return false, addr.Ref(agent) + " is mid-turn", nil
	}
	started := false
	defer func() { // a panic on the way leaves it waiting too; a stall or a session that came up late stands
		if now := must(db.GetAgentState(m.Q, agent)); !started && now.State != states.Stalled && now.State != states.Running {
			check(db.SetParked(m.Q, agent, row.State, row.WakeAt.Int64, row.ParkReason.String, row.Detail.String))
			if derived { // the wait is read again from what holds it
				check(db.ClearSwitch(m.Q, agent))
			} else {
				check(db.SetSwitch(m.Q, *wait))
			}
			if isClosed(row) && row.ResumeSession.String != "" { // the start let the conversation go before it failed
				check(db.SetResume(m.Q, agent, row.ResumeSession.String))
			}
			m.refreshView(agent)
		}
	}()
	m.noteSwitch(agent, wait.Cause, wait.From, dest, db.SwitchSwitching)
	if alive {
		if closed, why := v.closeFor(agent, "forced", closeToMove); !closed {
			return false, fmt.Sprintf("%s stays on %s: %s", addr.Ref(agent), m.name(wait.From), why), nil
		}
	}
	reason := "switched now by " + by
	landed, why := v.land(agent, HandoffTrigger{Kind: wait.Cause, Reason: reason}, wait.From, dest, reason, "", true)
	if !landed {
		return false, fmt.Sprintf("%s could not start on %s: %s", addr.Ref(agent), m.name(dest), textsafe.Cut(why, 120)), nil
	}
	started = true
	return true, fmt.Sprintf("%s moved %s -> %s (%s)", addr.Ref(agent), m.name(wait.From), m.name(dest), reason), nil
}
