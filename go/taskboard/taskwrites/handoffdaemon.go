package taskwrites

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

// HandOffAsDaemon hands the task on the daemon's own account.
func HandOffAsDaemon(d *sql.DB, home string, tell Teller, tid int64, to, note string) error {
	const hire = false
	return daemonHandOff(d, home, tell, tid, to, note, hire)
}

// HandOffToHelper moves waiting work only if the hire is still eligible.
func HandOffToHelper(d *sql.DB, home string, tell Teller, tid int64, to, note string) error {
	const hire = true
	return daemonHandOff(d, home, tell, tid, to, note, hire)
}

func daemonHandOff(d *sql.DB, home string, tell Teller, tid int64, to, note string, hire bool) error {
	tx, err := d.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if hire {
		if err := checkHelperHire(tx, tid, to); err != nil {
			return err
		}
	}
	h, asked, err := handOff(tx, home, tell, tid, "daemon", to, note, paths.ListAgents(home), asSystem)
	if err == nil && !asked.OK {
		err = fmt.Errorf("handing T%d to %s was refused: %s", tid, to, asked.Msg)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		_ = tx.Rollback()
		return err
	}
	if asked.After != nil {
		h.After = asked.After
	}
	tell.HandedOver(h)
	return nil
}

// checkHelperHire protects against delivery racing a hire's transactional handoff.
func checkHelperHire(tx *sql.Tx, tid int64, seat string) error {
	origin, err := paths.StandsInFor(tx, seat)
	if err != nil {
		return err
	}
	if origin == "" {
		return fmt.Errorf("helper is no longer at work")
	}
	hired, err := team.HiredFor(tx, seat)
	if err != nil {
		return err
	}
	if hired != tid {
		return fmt.Errorf("helper is no longer hired for the task")
	}
	task, err := db.GetTask(tx, tid)
	if err != nil {
		return err
	}
	if task == nil || task.Owner != origin || task.Acting != origin || task.Ended() || task.QueuedBy.String == origin {
		return fmt.Errorf("task is no longer waiting for the agent")
	}
	requests, err := db.TaskRequests(tx, tid)
	if err != nil {
		return err
	}
	for _, request := range requests {
		if request.Target != origin || request.Kind.String != "task" || !db.Asks(request) {
			continue
		}
		from, err := paths.HiredFrom(tx, request.Requester)
		if err != nil {
			return err
		}
		if from == origin {
			return fmt.Errorf("task was handed back to the agent")
		}
	}
	begun, err := db.BegunBy(tx, tid, origin)
	if err != nil {
		return err
	}
	delivered, err := db.DeliveredTo(tx, tid, origin)
	if err != nil {
		return err
	}
	if delivered {
		return fmt.Errorf("task was delivered before the helper was hired")
	}
	if begun {
		return fmt.Errorf("task was begun before the helper was hired")
	}
	return nil
}
