package db

import (
	"testing"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/sqltext"
)

// A task's person is the person it answers to (its reporter, else its opener), else its nearest parent's, else the one the task of the
// request it serves answers to, else the owner of the agent that opened it, else the install's owner. A removed person stays the task's
// person, and an owner decides for them.
func TestTaskPersonIsWhomTheTaskAnswersTo(t *testing.T) {
	q := open(t)
	for _, s := range []sqltext.SQL{
		"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0), (3, 'Lee', 'member', 0)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'opened by Kim', 'a1', 'p2', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, reporter, created_at) VALUES(2, 'reports to Lee', 'a1', 'p2', 'p3', 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, parent_task, created_at) VALUES(3, 'under Kim''s', 'a2', 'a1', 1, 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, request, created_at) VALUES(4, 'serves Lee''s request', 'a2', 'a1', 2, 1)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(5, 'an agent''s own', 'a2', 'a1', 1)",
		"INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(4, 'Gone', 'member', 0, 5)",
		"INSERT INTO tasks(id, title, owner, opened_by, reporter, parent_task, created_at) VALUES(6, 'reports to Gone', 'a2', 'p4', 'p4', 1, 1)",
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '/w', 0)",
		"INSERT INTO agents(id, workspace, name, role, owner, created_at) VALUES(7, 1, 'kims', 'work', 'p2', 0)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'Kim''s agent''s own', 'a2', 'a7', 1)",
	} {
		if _, err := q.Exec(string(s)); err != nil {
			t.Fatal(err)
		}
	}
	for tid, want := range map[int64]string{1: "p2", 2: "p3", 3: "p2", 4: "p3", 5: "p1", 6: "p4", 7: "p2"} {
		if got, err := TaskPerson(q, tid); err != nil || got != want {
			t.Errorf("T%d: %q %v, want %s", tid, got, err, want)
		}
	}
	for tid, want := range map[int64]string{1: "p2", 6: "p1"} {
		if got, err := addr.Decider(q, tid); err != nil || got != want {
			t.Errorf("decider of T%d: %q %v, want %s", tid, got, err, want)
		}
	}
}
