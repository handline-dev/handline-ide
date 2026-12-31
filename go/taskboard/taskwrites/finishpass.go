package taskwrites

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

type finishPass struct {
	row    workrefs.Row
	absent bool
	prior  workrefs.Row
}

// remotePassWithoutChange recognizes an explicit decision or a pass to the opener: neither reads the unrelated session's branch.
func remotePassWithoutChange(c *rpc.Conn, tid int64, to string) (*finishPass, error) {
	if _, remote := c.ForwardWork(); !remote {
		return nil, nil
	}
	current, held, err := db.CurrentTask(c.Server().DB, c.Caller.Actor())
	if err != nil || held && current == tid {
		return nil, err
	}
	task, err := db.GetTask(c.Server().DB, tid)
	if err != nil || task == nil {
		return nil, err
	}
	if to == "" {
		if task.Expects.String != "decision" {
			return nil, nil
		}
		return noRecordedWork(c.Server().DB, tid)
	}
	target, err := paths.TakesTask(c.Server().DB, to, tid)
	if err != nil {
		return nil, err
	}
	if target != task.OpenedBy || goesToLandBy(c.Server().DB, tid, to) {
		return nil, nil
	}
	return noRecordedWork(c.Server().DB, tid)
}

func noRecordedWork(q db.Q, tid int64) (*finishPass, error) {
	change, err := db.TaskChangeOf(q, tid)
	if err != nil || change != nil {
		return nil, err
	}
	if _, _, _, _, err := workrefs.Current(q, tid); err != nil {
		return nil, err
	}
	row, err := workrefs.CurrentRow(q, tid)
	if errors.Is(err, sql.ErrNoRows) {
		return &finishPass{absent: true}, nil
	}
	if err != nil {
		return nil, err
	}
	prior, err := workrefs.PreviousPin(q, tid, row.Claim)
	if err != nil {
		return nil, err
	}
	if prior.Edits != "" {
		return nil, nil
	}
	if row.ReportedSHA != "" && row.ReportedSHA != row.SHA || row.SHA != "" && row.Folder == "" {
		return nil, nil
	}
	for _, work := range []workrefs.Row{row, prior} {
		if work.SHA == "" {
			continue
		}
		if work.Folder == "" {
			return nil, nil
		}
		commits, err := gitrun.Unlanded(work.Folder, work.SHA)
		if err != nil || len(commits) > 0 {
			return nil, nil
		}
	}
	return &finishPass{row: row, prior: prior}, nil
}

// check repeats the database evidence in the finish transaction; the git check was made before it.
func (pass *finishPass) check(q db.Q, tid int64) error {
	if pass == nil {
		return nil
	}
	change, err := db.TaskChangeOf(q, tid)
	if err != nil {
		return err
	}
	row, err := workrefs.CurrentRow(q, tid)
	if errors.Is(err, sql.ErrNoRows) && pass.absent && change == nil {
		return nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if pass.absent || err != nil || change != nil || row != pass.row {
		return refusal("the task's work changed while finishing: start it, then finish again")
	}
	prior, err := workrefs.PreviousPin(q, tid, row.Claim)
	if err != nil {
		return err
	}
	if prior != pass.prior {
		return refusal("the task's work changed while finishing: start it, then finish again")
	}
	return nil
}
