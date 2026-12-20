package daemon

import (
	"database/sql"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/runs"
	"github.com/handline/handline/go/scheduler/session"
)

// learnCost keeps what an agent's command that ended cost in its workspace: the sharing policy's guard steers a command whose last run
// was heavy (session.CostOf) through hl use heavy, until it runs cheap dbpkg.ForgetAfter times.
func learnCost(db *sql.DB, e procload.Ending, log func(string, ...any)) {
	key, heavy, ok := session.CostOf(e.Cmd, e.Parent, e.CPUSecs, e.WallS)
	if !ok {
		return
	}
	ws := runs.WorkspaceOf(db, e.Agent)
	if ws == 0 {
		return
	}
	if err := dbpkg.NoteCommandCost(db, ws, key, heavy, time.Now().Unix()); err != nil {
		log("load: keeping what %s cost: %v", key, err)
	}
}
