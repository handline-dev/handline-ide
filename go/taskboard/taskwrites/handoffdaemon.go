package taskwrites

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/kit/paths"
)

// HandOffAsDaemon hands the task on the daemon's own account.
func HandOffAsDaemon(d *sql.DB, home string, tell Teller, tid int64, to, note string) error {
	tx, err := d.BeginTx(context.Background(), nil)
	if err != nil {
		return err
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
