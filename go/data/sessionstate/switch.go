package sessionstate

import (
	"encoding/json"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
)

// A settings switch that has not touched its session yet is a session end booked ahead: why SettingsWhy, at waiting_turn,
// stopping_turn or saving_note, and driven by the settings pass alone (db.BookedSwitchSQL). CurrentEnd does not answer it, and any
// other end asked for takes its place, as the fresh start that follows reads the settings anyway.
//
// Its applied column holds what puts the earlier settings back (DeleteEnd), and its deadline says how it holds what arrives: 0 while
// it does, above 0 for one a person told to go now (when it stops waiting for the turn), switchReleased for one that holds nothing.
const (
	SettingsWhy    = "settings"
	switchReleased = -1
)

// BookedSwitch is the settings switch booked for agent, nil for none.
func BookedSwitch(q db.Q, agent string) (*End, error) {
	return endWhere(q, agent, db.BookedSwitchSQL)
}

func booked(why, step string) bool {
	return why == SettingsWhy && (step == "waiting_turn" || step == "stopping_turn" || step == "saving_note")
}

// BookSwitch books a settings switch of the agent's open session for by, or adds changes (what this write changed, for the undo) to
// the one booked. Nothing is booked for a closed agent, nor beside another end.
func BookSwitch(q db.Q, agent, by string, changes []EndModelChange, at int64) error {
	return atomically(q, func(tx db.Q) error {
		row, err := db.GetAgentState(tx, agent)
		if err != nil || row == nil || row.Closed() {
			return err
		}
		current, err := BookedSwitch(tx, agent)
		if err != nil {
			return err
		}
		if err := actions.DismissFailures(tx, actions.KindSettingSwitch, agent, at); err != nil {
			return err
		}
		if current == nil {
			applied, err := mergeChanges("", changes)
			if err != nil {
				return err
			}
			_, err = InsertEnd(tx, End{Agent: agent, ID: NewEndID(), Step: "waiting_turn", StepAt: at, Why: SettingsWhy, AskedBy: by, Next: "fresh", Applied: applied})
			return err
		}
		applied, err := mergeChanges(current.Applied, changes)
		if err != nil {
			return err
		}
		_, err = tx.Exec("UPDATE session_ends SET rev=rev+1, asked_by=?, applied=?, deadline=MAX(deadline, 0) WHERE agent=? AND id=? AND rev=?",
			by, applied, agent, current.ID, current.Rev)
		return err
	})
}

// mergeChanges adds changes to the kept ones: a value changed again keeps what it was before the first change.
func mergeChanges(kept string, changes []EndModelChange) (string, error) {
	var all []EndModelChange
	if kept != "" {
		if err := json.Unmarshal([]byte(kept), &all); err != nil {
			return "", err
		}
	}
next:
	for _, change := range changes {
		for i := range all {
			if all[i].ID == change.ID && all[i].Column == change.Column {
				all[i].Now = change.Now
				continue next
			}
		}
		all = append(all, change)
	}
	if len(all) == 0 {
		return "", nil
	}
	encoded, err := json.Marshal(all)
	return string(encoded), err
}

// DropSwitch takes a booked switch away and leaves the settings as they are, for the session's next fresh start.
func DropSwitch(q db.Q, agent string) error {
	_, err := q.Exec("DELETE FROM session_ends WHERE agent = ? AND "+db.BookedSwitchSQL, agent)
	return err
}

// ReleaseSwitch puts a booked switch that could not go back to waiting, holding nothing that arrives.
func ReleaseSwitch(q db.Q, observed End) error {
	_, err := q.Exec("UPDATE session_ends SET rev=rev+1, step='waiting_turn', deadline=? WHERE agent=? AND id=? AND rev=? AND "+db.BookedSwitchSQL,
		switchReleased, observed.Agent, observed.ID, observed.Rev)
	return err
}
