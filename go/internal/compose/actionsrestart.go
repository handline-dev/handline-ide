package compose

import (
	"database/sql"
	"time"

	"github.com/handline/handline/go/data/actions"
)

// EndActionsOfTheLastDaemon runs once as the daemon opens: no action can be running yet, so each one the records still show as running
// ended with the daemon, and says so. A move is left to its own sweep, which takes what it made on the target away before it closes it,
// an update to the daemon's, which settles it from the versions its machine runs now, and a GitHub login to its recovery.
func EndActionsOfTheLastDaemon(d *sql.DB, logf func(string, ...any)) {
	if err := actions.FailRunning(d, time.Now().Unix(), actions.KindMove, actions.KindUpdate, actions.KindGitHub); err != nil {
		logf("ending the actions the last daemon left running: %v", err)
	}
}
