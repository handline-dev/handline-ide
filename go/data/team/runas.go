package team

import (
	"database/sql"
	"errors"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/sqltext"
)

// RunAs is the person agent (its key) runs as on the task it holds now: another person's, when that person took the task over and the
// agent stays the same (a land_by agent serves the whole workspace, so it has no seat per person); "" when the task names no one else,
// and the agent runs as its owner. It lives on the task row, so it ends with the task.
func RunAs(q db.Q, agent string) (string, error) {
	var person sql.NullString
	err := q.QueryRow("SELECT t.run_as FROM agent_state s JOIN tasks t ON t.id = s.current_task "+
		"WHERE s.agent = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL", agent).Scan(&person)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return person.String, err
}

// RunAsOfTask is the person task tid asks its agent to run as, "" for its owner.
func RunAsOfTask(q db.Q, tid int64) (string, error) {
	return textOrNone(q, "SELECT run_as FROM tasks WHERE id = ?", tid)
}

// textOrNone is the one text column query gives, "" for a NULL or for no row.
func textOrNone(q db.Q, query sqltext.SQL, args ...any) (string, error) {
	var text sql.NullString
	err := q.QueryRow(string(query), args...).Scan(&text)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return text.String, err
}

// SessionIsOtherPerson is whether the account agent's (its key) session runs on is another person's than the one task tid runs as: its
// run_as, else the agent's owner. An account cannot change inside a session, so a task that runs as someone else starts a new one, and
// so does the next task of that agent, which runs as its owner again. An account or an owner that is no one's cannot differ.
func SessionIsOtherPerson(q db.Q, agent string, tid int64) (bool, error) {
	account, err := CurrentAccount(q, agent)
	if err != nil || account == "" {
		return false, err
	}
	var holder string
	if err := q.QueryRow("SELECT owner FROM accounts WHERE name = ?", account).Scan(&holder); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	want, err := RunAsOfTask(q, tid)
	if err != nil {
		return false, err
	}
	if want == "" {
		if want, err = addr.OwnerOf(q, agent); err != nil && !errors.Is(err, actor.ErrNoOwner) {
			return false, err
		}
	}
	return holder != "" && want != "" && holder != want, nil
}
