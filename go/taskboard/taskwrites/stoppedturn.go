package taskwrites

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/timefmt"
)

// StoppedCheck returns the still-stopped task and its last activity, or nil.
type StoppedCheck func(db.Q, string, int64) (*db.Task, int64, int64, error)

// EscalateStopped gives the workspace contact a turn on stopped work when due.
func EscalateStopped(d *sql.DB, home string, tell Teller, agent string, now int64, check StoppedCheck) (bool, error) {
	tx, err := d.BeginTx(context.Background(), nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	task, head, since, err := check(tx, agent, now)
	if err != nil || task == nil {
		return false, err
	}
	tries, err := db.TriesOf(tx, db.NudgeChase(agent, task.ID, head))
	if err != nil || now-since < 1800 && (tries.N < 3 || now-since < 600) {
		return false, err
	}
	roster, err := team.ReadTeam(tx)
	if err != nil {
		return false, err
	}
	contact := roster.ContactOf(roster.TeamOf(agent))
	turns, err := db.Turns(tx, task.ID)
	if err != nil {
		return false, err
	}
	if contact == "" || contact == agent || len(turns) >= db.MaxTurns {
		return false, nil
	}
	in, err := db.InStack(tx, task.ID, contact)
	if err != nil || in {
		return false, err
	}
	ask := fmt.Sprintf("%s has stopped on this task for %s. Send it back with `hl task back T%d \"<note>\"`, or hand it on with `hl task handoff T%d <agent> \"<note>\"`.",
		addr.Ref(agent), timefmt.Ago(now-since), task.ID, task.ID)
	const system = true
	h, asked, err := pushTurnOnSystem(tx, home, tell, task.ID, "daemon", contact, ask, 0, "", db.StoppedTurnPrefix+agent, "", stackAlone, system)
	if err != nil {
		return false, err
	}
	if !asked.OK {
		return false, fmt.Errorf("stopped task turn refused: %s", asked.Msg)
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	h.After = asked.After
	tell.HandedOver(h)
	return true, nil
}

// ReturnStoppedTurns returns contact turns after a person restarts the stopped agent.
func ReturnStoppedTurns(d *sql.DB, home string, tell Teller, agent, by string, excluded map[int64]bool) error {
	tx, err := d.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	ids, err := db.StoppedTurnTasks(tx, agent)
	if err != nil {
		return err
	}
	var returned []Popped
	for _, tid := range ids {
		if excluded[tid] {
			continue
		}
		_, due, err := db.StoppedTurnDue(tx, tid, agent, db.Now())
		if err != nil {
			return err
		}
		if !due {
			continue
		}
		popped, err := popTurnTold(tx, home, tell, tid, by, db.TurnPass, "", 0, fmt.Sprintf("T%d is yours again after Restart.", tid))
		if err != nil {
			return err
		}
		if popped.Asked != nil && !popped.Asked.OK {
			return fmt.Errorf("returning stopped task: %s", popped.Asked.Msg)
		}
		returned = append(returned, popped)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	for _, popped := range returned {
		popped.tell(tell)
	}
	return nil
}
