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
func KeepLocal(db *sql.DB, agent, repo, folder string, now time.Time) error {
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	task, held, err := dbpkg.CurrentTask(tx, agent)
	if err != nil || !held || task == 0 {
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
	if out := gitrun.RunTimeout(folder, workbundle.Limit, "update-ref", ref, sha); out.RC != 0 {
		return fmt.Errorf("git update-ref %s: %s", ref, strings.TrimSpace(out.Stderr))
	}
	return workrefs.NoteCopied(db, task, claim, sha, repo, now.Unix())
}
