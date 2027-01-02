package lifecycle

import (
	"fmt"
	"strings"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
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
	if there, _ := v.closePlan(agent, kind, dest, ""); there != "" {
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

func (v *Mover) parkedSwitchIn(q db.Q, agent, kind, from string, reason verdict.ParkReason, wake int64) error {
	switch {
	case reason == verdict.ParkWall && wake > v.M.now():
		return db.SetSwitch(q, db.AccountSwitch{Agent: agent, Cause: kind, From: from, Phase: db.SwitchWaiting, Since: v.M.now()})
	case reason != verdict.ParkMoving:
		return db.ClearSwitch(q, agent)
	}
	return nil
}

// waitExclude is moveExclude with the account the agent waits on, which this wait found cannot take it.
func (v *Mover) waitExclude(agent, from string) map[string]string {
	exclude := v.moveExclude(agent, from)
	exclude[from] = "the account it waits on"
	return exclude
}

// SwitchNow is a person's switch at a limit: the agent waiting at its wall starts on dest, or with dest "" on the closest account, now,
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
	if v.startsAnew(row) {
		return false, addr.Ref(agent) + " has no session to start again: it takes an account at its next start", nil
	}
	if dest == "" {
		choices := v.launch().LimitChoices(agent, v.waitExclude(agent, wait.From), switchable)
		if len(choices.Accounts) == 0 {
			return false, "no account can take " + addr.Ref(agent) + " now", nil
		}
		dest = choices.Accounts[0]
	}
	if dest == wait.From {
		return false, fmt.Sprintf("%s is already on %s", addr.Ref(agent), m.name(dest)), nil
	}
	if can := m.Launch.CanChoose(agent, dest); !can.OK {
		return false, fmt.Sprintf("%s %s - not moving %s there", m.name(dest), can.Why, addr.Ref(agent)), nil
	}
	alive := m.sessionAlive(agent)
	if !alive && !row.Closed() {
		return false, addr.Ref(agent) + "'s session is ending; try again in a moment", nil
	}
	if alive && m.sessionBusy(agent) && !v.E.LimitDialogOpen(agent) {
		return false, addr.Ref(agent) + " is mid-turn", nil
	}
	started := false
	defer func() { // a panic on the way leaves it waiting too; a stall or a session that came up late stands
		if now := must(db.GetAgentState(m.Q, agent)); !started && now.State != states.Stalled && now.State != states.Running {
			if !must(sessionstate.SwitchFailed(m.Q, row, now)) {
				return
			}
			if derived { // the wait is read again from what holds it
				check(db.ClearSwitch(m.Q, agent))
			} else {
				check(db.SetSwitch(m.Q, *wait))
			}
			m.refreshView(agent)
		}
	}()
	end := v.prepareMoveEnd(agent, "forced", by, dest, !alive, nil)
	if end == nil {
		return false, "the session end changed before the move", nil
	}
	m.noteSwitch(agent, wait.Cause, wait.From, dest, db.SwitchSwitching)
	if alive {
		if closed, why := v.closeFor(agent, "forced", closeToMove); !closed {
			return false, fmt.Sprintf("%s stays on %s: %s", addr.Ref(agent), m.name(wait.From), why), nil
		}
	}
	reason := "switched now by " + by
	if alive {
		current := must(sessionstate.CurrentEnd(m.Q, agent))
		if current == nil || current.ID != end.ID || current.Step != "starting" || current.Rev != end.Rev+3 {
			return false, "the session end changed before the move", nil
		}
		end = current
	}
	landed, why := v.land(agent, HandoffTrigger{Kind: wait.Cause, Reason: reason}, wait.From, dest, reason, pastFitTest, end)
	if !landed {
		return false, fmt.Sprintf("%s could not start on %s: %s", addr.Ref(agent), m.name(dest), textsafe.Cut(why, 120)), nil
	}
	started = true
	return true, fmt.Sprintf("%s moved %s -> %s (%s)", addr.Ref(agent), m.name(wait.From), m.name(dest), reason), nil
}
