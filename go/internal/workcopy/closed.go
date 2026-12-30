package workcopy

import (
	"database/sql"
	"strings"
	"time"

	"github.com/handline/handline/go/data/nodesessions"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
)

// RemoveClosed removes the local refs of the claims of closed tasks from the repositories that hold them: a task's copy goes with it.
// A level trigger: every pass takes the closed tasks' refs not yet removed. A repository that is gone has nothing left to remove; one
// that could not be written is left for the next pass.
func RemoveClosed(db *sql.DB, now time.Time, log func(format string, a ...any)) error {
	if err := nodesessions.ClearEnded(db); err != nil {
		return err
	}
	closed, err := workrefs.Closed(db)
	if err != nil {
		return err
	}
	for _, w := range closed {
		out := gitrun.Result{}
		if w.Folder != "" {
			out = gitrun.RunTimeout(w.Folder, workbundle.Limit, "update-ref", "-d", w.Ref)
		}
		if w.Folder != "" && out.RC != 0 && gitrun.RunTimeout(w.Folder, workbundle.Limit, "rev-parse", "--git-dir").RC == 0 {
			if log != nil {
				log("workcopy: the ref of task %d claim %d was not removed: %s", w.Task, w.Claim, strings.TrimSpace(out.Stderr))
			}
			continue
		}
		if err := workrefs.MarkRemoved(db, w.Task, w.Claim, now.Unix()); err != nil {
			return err
		}
	}
	return nil
}
