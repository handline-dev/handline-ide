package db

import (
	"database/sql"
	"fmt"
	"testing"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
)

// The turn rule (turnRequest), case by case: manager's last Stop was at 10, and T1 holds founder message 1 (a top-level one) by from_request.
// A comment's tell is a sys message.
// Each case adds requests, events and links, then opens a task by manager for owner (worker unless named) and reads its request:
// "own" for a request of its own, "T1" for T1's, "" for none.
func TestTheTurnRuleTakesTheNewestFounderMessageOfTheTurn(t *testing.T) {
	type stmt struct {
		text sqltext.SQL
		args []any
	}
	plain := func(text sqltext.SQL, args ...any) stmt { return stmt{text, args} }
	msg := func(id int, requester, kind string, at, auth int, parent string) stmt {
		var parentID any
		if parent != "NULL" {
			parentID = parent
		}
		return plain("INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth, parent_id) "+
			"VALUES(?, ?, 'manager', 'm', 'landed', ?, ?, ?, ?, ?)", id, requester, kind, at, at, auth, parentID)
	}
	// comment is the founder's (or another's) comment on T1, told to manager by request id at landed.
	comment := func(id int, author string, at int) []stmt {
		return []stmt{msg(id, "sys", "say", at, 0, "NULL"),
			plain("INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(?, 1, ?, 'c', ?)", id, author, at),
			plain("INSERT INTO comment_tells(comment_id, reader, request_id) VALUES(?, 'manager', ?)", id, id)}
	}
	for _, c := range []struct {
		name, owner, want string
		setup             []stmt
	}{
		{"a top-level founder message in the turn", "", "own", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL")}},
		{"one that landed in the second of the Stop", "", "own", []stmt{msg(5, actor.OwnerKey, "say", 10, 1, "NULL")}},
		{"one to another agent", "", "", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL"), plain("UPDATE board_requests SET target = 'other' WHERE id = 5")}},
		{"only one from before the last Stop", "", "", []stmt{msg(5, actor.OwnerKey, "say", 9, 1, "NULL")}},
		{"a StopFailure ends a turn too", "", "", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL"), plain("INSERT INTO events(ts, agent, kind) VALUES(12, 'manager', 'StopFailure')")}},
		{"the newest of two: a free one after one T1 holds", "", "own", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "1"), msg(6, actor.OwnerKey, "say", 12, 1, "NULL")}},
		{"the newest of two: one T1 holds after a free one", "", "T1", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL"), msg(6, actor.OwnerKey, "say", 12, 1, "1")}},
		{"an agent's message", "", "", []stmt{msg(5, "gp", "say", 11, 1, "NULL")}},
		{"a founder's task ask, not a say", "", "", []stmt{msg(5, actor.OwnerKey, "task", 11, 1, "NULL")}},
		{"words the founder's connection did not send", "", "", []stmt{msg(5, actor.OwnerKey, "say", 11, 0, "NULL")}},
		{"a reply in a thread linked to T1", "", "T1", []stmt{msg(5, actor.OwnerKey, "say", 3, 1, "NULL"), plain("INSERT INTO task_requests(task_id, request_id) VALUES(1, 5)"), msg(6, actor.OwnerKey, "say", 11, 1, "5")}},
		{"a founder comment on T1 told in the turn", "", "", comment(7, actor.OwnerKey, 11)},
		{"a comment after a free message", "", "own", append([]stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL")}, comment(7, actor.OwnerKey, 12)...)},
		{"a message after which manager already opened a task", "", "", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL"),
			plain("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'first', 'worker', 'manager', 12)")}},
		{"a task opened in the second the message landed", "", "own", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL"),
			plain("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'before', 'worker', 'manager', 11)")}},
		{"after a gate, a sub-task and a task for the founder", "", "own", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL"),
			plain("INSERT INTO tasks(id, title, owner, opened_by, created_at, parent_task) VALUES(2, 'gate', ?, 'manager', 12, NULL), "+
				"(3, 'sub', 'worker', 'manager', 12, 1), (4, 'ask', ?, 'manager', 12, NULL)", Gate, actor.OwnerKey)}},
		{"a newer message after that task", "", "own", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL"),
			plain("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(2, 'first', 'worker', 'manager', 11)"), msg(6, actor.OwnerKey, "say", 12, 1, "NULL")}},
		{"a task for the founder", actor.OwnerKey, "", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL")}},
		{"a gate", Gate, "", []stmt{msg(5, actor.OwnerKey, "say", 11, 1, "NULL")}},
	} {
		t.Run(c.name, func(t *testing.T) {
			q := open(t)
			for _, s := range append([]stmt{
				msg(1, actor.OwnerKey, "say", 2, 1, "NULL"),
				plain("INSERT INTO tasks(id, title, owner, opened_by, created_at, request, from_request) VALUES(1, 'held', 'manager', 'human', 1, 1, 1)"),
				plain("INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')"),
			}, c.setup...) {
				if _, err := q.Exec(string(s.text), s.args...); err != nil {
					t.Fatalf("%s: %v", s.text, err)
				}
			}
			owner := c.owner
			if owner == "" {
				owner = "worker"
			}
			tid, err := NewTask(q, "new", owner, "manager", 0, DefaultPriority, "report", 0, "")
			if err != nil {
				t.Fatal(err)
			}
			var req any
			if err := q.QueryRow("SELECT request FROM tasks WHERE id = ?", tid).Scan(&req); err != nil {
				t.Fatal(err)
			}
			got := map[string]string{"<nil>": "", fmt.Sprint(tid): "own", "1": "T1"}[fmt.Sprint(req)]
			if got != c.want {
				t.Errorf("request %v (%q), want %q", req, got, c.want)
			}
		})
	}
}

// A founder message in manager's turn gives its request to the first task manager opens after it, and none to the next; a reply in a thread
// T1 holds gives T1's request to the first only too.
func TestOnlyTheFirstTaskOpenedAfterAFounderMessageTakesItsRequest(t *testing.T) {
	for _, c := range []struct {
		name, parent, want string
	}{{"a top-level message", "NULL", "own"}, {"a reply in T1's thread", "1", "1"}} {
		t.Run(c.name, func(t *testing.T) {
			q := open(t)
			parent := any(c.parent)
			if c.parent == "NULL" {
				parent = nil
			}
			for _, s := range []struct {
				text sqltext.SQL
				args []any
			}{
				{"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(1, ?, 'manager', 'm', 'landed', 'say', 2, 2, 1)", []any{actor.OwnerKey}},
				{"INSERT INTO tasks(id, title, owner, opened_by, created_at, request, from_request) VALUES(1, 'held', 'manager', 'human', 1, 1, 1)", nil},
				{"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')", nil},
				{"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth, parent_id) VALUES(5, ?, 'manager', 'm', 'landed', 'say', 11, 11, 1, ?)", []any{actor.OwnerKey, parent}},
			} {
				if _, err := q.Exec(string(s.text), s.args...); err != nil {
					t.Fatalf("%s: %v", s.text, err)
				}
			}
			Now = func() int64 { return 12 }
			t.Cleanup(func() { Now = defaultNow })
			var reqs []string
			for _, title := range []string{"first", "second"} {
				tid, err := NewTask(q, title, "worker", "manager", 0, DefaultPriority, "report", 0, "")
				if err != nil {
					t.Fatal(err)
				}
				var req any
				if err := q.QueryRow("SELECT request FROM tasks WHERE id = ?", tid).Scan(&req); err != nil {
					t.Fatal(err)
				}
				if fmt.Sprint(req) == fmt.Sprint(tid) {
					req = "own"
				}
				reqs = append(reqs, fmt.Sprint(req))
			}
			if got, want := fmt.Sprint(reqs), fmt.Sprintf("[%s <nil>]", c.want); got != want {
				t.Errorf("requests %s, want %s", got, want)
			}
		})
	}
}

// A task for a check agent (an audit, a review, a landing) opened after a founder question answered by chat is not that question's request, and
// leaves it to the work task opened next.
func TestATaskForACheckAgentTakesNoTurnRequest(t *testing.T) {
	q := open(t)
	for _, s := range []sqltext.SQL{
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'w', '/w', 0)",
		"INSERT INTO agents(id, workspace, name, role, owner, created_at) VALUES(7, 1, 'auditor', 'check', 'p2', 0)",
		"INSERT INTO board_requests(id, requester, target, body, state, kind, ts, landed_at, founder_auth) VALUES(5, '" + actor.OwnerKey + "', 'manager', 'why slow?', 'landed', 'say', 11, 11, 1)",
		"INSERT INTO events(ts, agent, kind) VALUES(10, 'manager', 'Stop')",
	} {
		if _, err := q.Exec(string(s)); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	Now = func() int64 { return 12 }
	t.Cleanup(func() { Now = defaultNow })
	audit, err := NewTask(q, "Audit", "auditor", "manager", 0, DefaultPriority, "report", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	var req, origin sql.NullInt64
	if err := q.QueryRow("SELECT request, turn_origin FROM tasks WHERE id = ?", audit).Scan(&req, &origin); err != nil {
		t.Fatal(err)
	}
	if req.Valid || origin.Valid {
		t.Errorf("audit request %v, turn_origin %v, want none", req, origin)
	}
	work, err := NewTask(q, "Work", "worker", "manager", 0, DefaultPriority, "report", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := q.QueryRow("SELECT request, turn_origin FROM tasks WHERE id = ?", work).Scan(&req, &origin); err != nil {
		t.Fatal(err)
	}
	if req.Int64 != work || origin.Int64 != 5 {
		t.Errorf("work request %v, turn_origin %v, want itself and 5", req, origin)
	}
}
