package workcopy

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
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
	if err := removeClosedEdits(db, home, log); err != nil {
		return err
	}
	closed, err := workrefs.Closed(db)
	if err != nil {
		return err
	}
	for _, w := range closed {
		unlock := LockTask(w.Task)
		task, err := dbpkg.GetTask(db, w.Task)
		if err != nil {
			unlock()
			return err
		}
		if task == nil || !task.Ended() {
			unlock()
			continue
		}
		failed := false
		for _, folder := range []string{w.Folder, workbundle.MirrorRepo(home)} {
			if folder == "" {
				continue
			}
			for _, ref := range []string{w.Ref, workrefs.FinishRef(w.Task, w.Claim)} {
				out := gitrun.RunTimeout(folder, workbundle.Limit, "update-ref", "-d", ref)
				if out.RC != 0 && gitrun.RunTimeout(folder, workbundle.Limit, "rev-parse", "--git-dir").RC == 0 {
					if log != nil {
						log("workcopy: the ref of task %d claim %d was not removed: %s", w.Task, w.Claim, strings.TrimSpace(out.Stderr))
					}
					failed = true
				}
			}
		}
		if failed {
			unlock()
			continue
		}
		if err := workrefs.MarkRemoved(db, w.Task, w.Claim, now.Unix()); err != nil {
			unlock()
			return err
		}
		unlock()
	}
	return nil
}

func removeClosedEdits(db *sql.DB, home string, log func(format string, a ...any)) error {
	rows, err := workrefs.ClosedEdits(db)
	if err != nil {
		return err
	}
	for _, row := range rows {
		unlock := LockTask(row.Task)
		cleared, err := workrefs.ClearClosedEdits(db, row.Task, row.Claim, row.Edits)
		if err != nil || !cleared {
			unlock()
			if err != nil {
				return err
			}
			continue
		}
		failed := false
		for _, folder := range []string{row.Folder, workbundle.MirrorRepo(home)} {
			ref := workrefs.EditsRef(row.Task, row.Claim)
			if _, err := os.Stat(folder); errors.Is(err, os.ErrNotExist) {
				continue
			} else if err != nil {
				failed = true
				continue
			}
			found := gitrun.RunTimeout(folder, workbundle.Limit, "rev-parse", "--verify", "--quiet", ref)
			if found.RC == 1 {
				continue
			}
			if found.RC != 0 {
				if gitrun.RunTimeout(folder, workbundle.Limit, "rev-parse", "--git-dir").RC != 0 {
					continue
				}
				failed = true
				continue
			}
			args := []string{"update-ref", "-d", ref}
			if row.Edits != "" {
				args = append(args, row.Edits)
			} else {
				args = append(args, strings.TrimSpace(found.Stdout))
			}
			if out := gitrun.RunTimeout(folder, workbundle.Limit, args...); out.RC != 0 {
				if log != nil {
					log("workcopy: edits of task %d claim %d were not removed: %s", row.Task, row.Claim, strings.TrimSpace(out.Stderr))
				}
				failed = true
			}
		}
		unlock()
		if failed {
			return errors.New("could not remove a closed task's edits ref")
		}
	}
	return nil
}
