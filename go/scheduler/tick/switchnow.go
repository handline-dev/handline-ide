package tick

import (
	"fmt"
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
)

// Switching is whether the agent has a settings switch agent.move_now or agent.move_cancel is about: one booked, one under way, or a
// change owed to its session.
func Switching(q db.Q, agent string) (bool, error) {
	booked, err := sessionstate.BookedSwitch(q, agent)
	if err != nil || booked != nil {
		return booked != nil, err
	}
	end, err := sessionstate.CurrentEnd(q, agent)
	if err != nil || end != nil && end.Why == sessionstate.SettingsWhy {
		return end != nil, err
	}
	owed, err := db.GetSettingsOwed(q, agent)
	return owed != nil && slices.ContainsFunc(owed.Settings, isFlag), err
}

// SwitchNow is agent.move_now on a settings switch: the turn under way is stopped by stop, and the switch goes on at once. A change
// owed to the next start is booked for it. A turn stop cannot end keeps the switch for the turn's end.
func SwitchNow(q db.Q, agent, by string, midTurn bool, stop func() error, now int64) (ok bool, said string, err error) {
	name := addr.Ref(agent)
	booked, err := sessionstate.BookedSwitch(q, agent)
	if err != nil {
		return false, "", err
	}
	if booked == nil {
		if end, err := sessionstate.CurrentEnd(q, agent); err != nil || end != nil {
			return err == nil, name + " is switching already", err
		}
		if booked, err = bookOwed(q, agent, by, now); err != nil || booked == nil {
			return false, name + " has no session to switch", err
		}
	}
	if booked.Step != "waiting_turn" {
		return true, name + " is switching already", nil
	}
	if midTurn {
		if err := stop(); err != nil {
			return true, fmt.Sprintf("%s's turn could not be stopped (%v): it switches when the turn ends", name, err), nil
		}
	}
	next, err := sessionstate.AdvanceEnd(q, *booked, "stopping_turn", now, now+db.NoteWaitStaleS, nil, nil)
	if err != nil || next == nil {
		return err == nil, name + " is switching already", err
	}
	return true, name + " switches once its handoff note is in", nil
}

// bookOwed books the switch a change owed to the next start waits for, nil when the agent has no session.
func bookOwed(q db.Q, agent, by string, now int64) (*sessionstate.End, error) {
	if err := db.SetMeta(q, db.SettingsByMeta(agent), by); err != nil {
		return nil, err
	}
	if err := db.ClearMeta(q, team.SettingsApplied+agent); err != nil {
		return nil, err
	}
	if err := sessionstate.BookSwitch(q, agent, by, nil, now); err != nil {
		return nil, err
	}
	return sessionstate.BookedSwitch(q, agent)
}

// CancelSwitch is agent.move_cancel on a settings switch: one still waiting is dropped and the earlier settings are put back; one that
// kept none (booked by the tick) leaves them to the next fresh start. Too late
// once its turn is being stopped or its note asked.
func CancelSwitch(q db.Q, agent string) (ok bool, said string, err error) {
	name := addr.Ref(agent)
	late := "too late: " + name + " is already switching"
	booked, err := sessionstate.BookedSwitch(q, agent)
	if err != nil {
		return false, "", err
	}
	if booked == nil {
		end, err := sessionstate.CurrentEnd(q, agent)
		if err != nil || end != nil {
			return false, late, err
		}
		return false, name + " has no switch waiting", nil
	}
	if booked.Step != "waiting_turn" {
		return false, late, nil
	}
	deleted, err := sessionstate.DeleteEnd(q, *booked)
	if err != nil || !deleted {
		return false, late, err
	}
	said = name + " keeps what it runs on: the switch is cancelled"
	if booked.Applied == "" {
		if err := db.SetMeta(q, db.SettingsByMeta(agent), ""); err != nil {
			return false, "", err
		}
		said = name + ": the switch is cancelled; the new settings apply from its next fresh start"
	}
	// Who changed stays beside an undo: another setting they changed is still theirs to apply.
	return true, said, db.SetSettingsOwed(q, agent, nil, 0)
}
