package db

import (
	"database/sql"
	"errors"
)

// SetCommentRevises keeps that comment mid revises comment of (task_comments.revises).
func SetCommentRevises(q Q, mid, of int64) error {
	_, err := q.Exec("UPDATE task_comments SET revises = ? WHERE id = ?", of, mid)
	return err
}

// NewestRevision is the last comment of the chain of revisions that starts at mid; mid itself when nothing revises it.
func NewestRevision(q Q, mid int64) (int64, error) {
	for {
		var next int64
		err := q.QueryRow("SELECT id FROM task_comments WHERE revises = ?", mid).Scan(&next)
		if errors.Is(err, sql.ErrNoRows) {
			return mid, nil
		}
		if err != nil {
			return 0, err
		}
		mid = next
	}
}

// rechain has the revision of deleted comment mid revise what mid revised (of), so the versions stay one chain.
func rechain(q Q, mid int64, of sql.NullInt64) error {
	_, err := q.Exec("UPDATE task_comments SET revises = ? WHERE revises = ?", of, mid)
	return err
}
