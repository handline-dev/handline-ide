package workcopy

import (
	"database/sql"
	"errors"
	"os"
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
	editsLeft := false
	for len(closed) > 0 {
		n := 1
		for n < len(closed) && closed[n].Task == closed[0].Task {
			n++
		}
		left, err := removeClosedTask(db, home, closed[:n], now, log)
		if err != nil {
			return err
		}
		editsLeft = editsLeft || left
		closed = closed[n:]
	}
	if editsLeft {
		return errors.New("could not remove a closed task's edits ref")
	}
	return nil
}

// removeClosedTask removes the refs of one task's claims, as read before the task was locked: a reopen may have come since. The record
// forgets first, and only while the task is closed, so no ref a reopened task still owes is deleted.
func removeClosedTask(db *sql.DB, home string, claims []workrefs.Row, now time.Time, log func(format string, a ...any)) (editsLeft bool, err error) {
	task := claims[0].Task
	unlock := LockTask(task)
	defer unlock()
	closed, err := workrefs.ForgetClosed(db, task)
	if err != nil || !closed {
		return false, err
	}
	for _, w := range claims {
		editsRef := workrefs.EditsRef(w.Task, w.Claim)
		failed := false
		for _, folder := range []string{w.Folder, workbundle.MirrorRepo(home)} {
			for _, ref := range []string{w.Ref, workrefs.FinishRef(w.Task, w.Claim), editsRef} {
				expected := ""
				if ref == editsRef {
					expected = w.Edits
				}
				if err := removeRef(folder, ref, expected); err != nil {
					if log != nil {
						log("workcopy: %s of task %d claim %d was not removed: %s", ref, w.Task, w.Claim, err)
					}
					failed = true
					editsLeft = editsLeft || ref == editsRef
				}
			}
		}
		if failed {
			continue
		}
		if err := workrefs.MarkRemoved(db, w.Task, w.Claim, w.Folder, now.Unix()); err != nil {
			return editsLeft, err
		}
	}
	return editsLeft, nil
}

// removeRef deletes ref in folder's repository only while it holds expected, or what it holds now when expected is empty.
func removeRef(folder, ref, expected string) error {
	if folder == "" {
		return nil
	}
	if _, err := os.Stat(folder); errors.Is(err, os.ErrNotExist) {
		return nil
	} else if err != nil {
		return err
	}
	found := gitrun.RunTimeout(folder, workbundle.Limit, "rev-parse", "--verify", "--quiet", ref)
	if found.RC == 1 {
		return nil
	}
	if found.RC != 0 {
		if gitrun.RunTimeout(folder, workbundle.Limit, "rev-parse", "--git-dir").RC != 0 {
			return nil
		}
		return errors.New(strings.TrimSpace(found.Stderr))
	}
	if expected == "" {
		expected = strings.TrimSpace(found.Stdout)
	}
	if out := gitrun.RunTimeout(folder, workbundle.Limit, "update-ref", "-d", ref, expected); out.RC != 0 {
		return errors.New(strings.TrimSpace(out.Stderr))
	}
	return nil
}
