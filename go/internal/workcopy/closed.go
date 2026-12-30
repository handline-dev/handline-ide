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
func RemoveClosed(db *sql.DB, home string, now time.Time, log func(format string, a ...any)) error {
	if err := nodesessions.ClearEnded(db); err != nil {
		return err
	}
	closed, err := workrefs.Closed(db)
	if err != nil {
		return err
	}
	for _, w := range closed {
		failed := false
		for _, folder := range []string{w.Folder, workbundle.MirrorRepo(home)} {
			if folder == "" {
				continue
			}
			out := gitrun.RunTimeout(folder, workbundle.Limit, "update-ref", "-d", w.Ref)
			if out.RC != 0 && gitrun.RunTimeout(folder, workbundle.Limit, "rev-parse", "--git-dir").RC == 0 {
				if log != nil {
					log("workcopy: the ref of task %d claim %d was not removed: %s", w.Task, w.Claim, strings.TrimSpace(out.Stderr))
				}
				failed = true
			}
		}
		if failed {
			continue
		}
		if err := workrefs.MarkRemoved(db, w.Task, w.Claim, now.Unix()); err != nil {
			return err
		}
	}
	return nil
}
