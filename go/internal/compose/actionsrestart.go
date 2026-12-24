package compose

import (
	"database/sql"
	"time"

	"github.com/handline/handline/go/data/actions"
)

// EndActionsOfTheLastDaemon runs once as the daemon opens: no action can be running yet, so each one the records still show as running
// ended with the daemon, and says so. A move is left to its own sweep, which takes what it made on the target away before it closes it.
func EndActionsOfTheLastDaemon(d *sql.DB, logf func(string, ...any)) {
	if err := actions.FailRunning(d, time.Now().Unix(), "move"); err != nil {
		logf("ending the actions the last daemon left running: %v", err)
	}
}
