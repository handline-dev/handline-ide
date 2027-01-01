package workcopy

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
)

// KeepLocal points the claim's ref in repo at the HEAD of agent's worktree at folder, and records the sha on the claim: the commit of an
// agent that runs on this machine, kept where git's own cleaning will not take it. The ref is never pushed. An agent that holds no task,
// or whose task is closed, keeps nothing.
func KeepLocal(db *sql.DB, agent, node, repo, folder string, now time.Time) error {
	task, held, err := dbpkg.CurrentTask(db, agent)
	if err != nil || !held || task == 0 {
		return err
	}
	row, err := dbpkg.GetTask(db, task)
	if err != nil || row == nil {
		return err
	}
	release := LockTask(task)
	defer release()
	const keepDevice = true
	return keepLocalLocked(db, agent, task, row.Claim, node, repo, folder, now, keepDevice)
}

// KeepLocalLocked keeps a known claim while its task copy lock is held.
func KeepLocalLocked(db *sql.DB, agent string, expectedTask, expectedClaim int64, node, repo, folder string, now time.Time) error {
	const keepDevice = false
	return keepLocalLocked(db, agent, expectedTask, expectedClaim, node, repo, folder, now, keepDevice)
}

func keepLocalLocked(db *sql.DB, agent string, expectedTask, expectedClaim int64, node, repo, folder string, now time.Time, keepDevice bool) error {
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	task, held, err := dbpkg.CurrentTask(tx, agent)
	if err != nil || !held || task != expectedTask {
		return err
	}
	row, err := dbpkg.GetTask(tx, task)
	if err != nil || row == nil {
		return err
	}
	if row.Ended() || row.Claim != expectedClaim {
		return nil
	}
	if device, err := dbpkg.EffectiveTaskDevice(tx, task, node); err != nil || node != "" && device != "" && device != node {
		return err
	}
	begun, err := workrefs.Begun(tx, agent, task)
	if err != nil || !begun {
		return err
	}
	claim, ref, _, _, err := workrefs.Current(tx, task)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil { // git runs outside the write
		return err
	}
	head := gitrun.RunTimeout(folder, workbundle.Limit, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if head.RC != 0 {
		return nil // no commit yet
	}
	sha := strings.TrimSpace(head.Stdout)
	old := gitrun.RunTimeout(folder, workbundle.Limit, "rev-parse", "--verify", "--quiet", ref)
	if out := gitrun.RunTimeout(folder, workbundle.Limit, "update-ref", ref, sha, strings.TrimSpace(old.Stdout)); out.RC != 0 {
		return fmt.Errorf("git update-ref %s: %s", ref, strings.TrimSpace(out.Stderr))
	}
	return noteLocal(db, agent, node, repo, task, claim, sha, now, keepDevice)
}

func noteLocal(db *sql.DB, agent, node, repo string, task, claim int64, sha string, now time.Time, keepDevice bool) error {
	write, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = write.Rollback() }()
	current, held, err := dbpkg.CurrentTask(write, agent)
	if err != nil || !held || current != task {
		return err
	}
	currentTask, err := dbpkg.GetTask(write, task)
	if err != nil || currentTask == nil || currentTask.Ended() || currentTask.Claim != claim {
		return err
	}
	if device, err := dbpkg.EffectiveTaskDevice(write, task, node); err != nil || node != "" && device != "" && device != node {
		return err
	}
	if begun, err := workrefs.Begun(write, agent, task); err != nil || !begun {
		return err
	}
	if err := workrefs.NoteLocal(write, task, claim, sha, repo, now.Unix()); err != nil {
		return err
	}
	if keepDevice && node != "" {
		if err := dbpkg.KeepTaskOnWork(write, task, node); err != nil {
			return err
		}
	}
	return write.Commit()
}
