package workcopy

import (
	"database/sql"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
)

// PreserveFolders copies held claim refs before a workspace's old folders are removed.
func PreserveFolders(db *sql.DB, home string, folders []string, log func(string, ...any)) error {
	rows, err := workrefs.Held(db)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if !slices.Contains(folders, row.Folder) {
			continue
		}
		release := LockTask(row.Task)
		err := preserveClaim(db, home, row, log)
		release()
		if err != nil {
			return err
		}
	}
	return nil
}

func preserveClaim(db *sql.DB, home string, row workrefs.Row, log func(string, ...any)) error {
	current, err := workrefs.RescueRow(db, row.Task, row.Claim)
	if err != nil {
		return err
	}
	if current.Folder != row.Folder || current.SHA == "" {
		return nil
	}
	if _, err := os.Stat(current.Folder); os.IsNotExist(err) {
		if log != nil {
			log("workcopy: folder for task %d claim %d is gone", row.Task, row.Claim)
		}
		return nil
	} else if err != nil {
		return err
	}
	ref := gitrun.RunTimeout(current.Folder, workbundle.Limit, "show-ref", "--verify", "--quiet", current.Ref)
	if ref.RC == 1 {
		if log != nil {
			log("workcopy: ref for task %d claim %d is gone", row.Task, row.Claim)
		}
		return nil
	}
	if ref.RC != 0 {
		return fmt.Errorf("git show-ref: %s", strings.TrimSpace(ref.Stderr))
	}
	mirror := workbundle.MirrorRepo(home)
	if err := workbundle.EnsureMirror(mirror); err != nil {
		return err
	}
	out := gitrun.RunTimeout(mirror, workbundle.Limit, "fetch", "--quiet", current.Folder, "+"+current.Ref+":"+current.Ref)
	if out.RC != 0 {
		return fmt.Errorf("git fetch: %s", strings.TrimSpace(out.Stderr))
	}
	return workrefs.MoveFolder(db, row.Task, row.Claim, current.Folder, mirror)
}
