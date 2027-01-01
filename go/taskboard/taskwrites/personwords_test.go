package taskwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

func TestBriefKeepsItsPersonsWords(t *testing.T) {
	for _, tc := range []struct {
		name, author, caller string
		refused              bool
	}{
		{"agent edits person", "p2", "worker", true},
		{"owner edits another person", "p2", "p1", true},
		{"person edits own", "p2", "p2", false},
		{"agent edits agent", "worker", "manager", false},
		{"person edits agent", "worker", "p1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d, home, _ := discardEnvHome(t)
			exec(t, d, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Person', 'member', 0)")
			execArgs(t, d, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'worker', ?, 1)", tc.author)
			execArgs(t, d, "INSERT INTO board_requests(id, requester, target, body, state, kind, queue_order, ts) VALUES(10, ?, 'worker', 'original', 'queued', 'say', 10, 1)", tc.author)
			exec(t, d, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 10)")
			tx, err := d.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			body := "changed"
			why, _, err := editTask(tx, 1, tc.caller, home, nil, nil, nil, &body, nil, nil, nil, nil)
			if err != nil {
				t.Fatal(err)
			}
			if (why != "") != tc.refused || tc.refused && !strings.Contains(why, tc.author+"'s own message") {
				t.Fatalf("refusal = %q", why)
			}
			var got string
			if err := tx.QueryRow("SELECT body FROM requests WHERE id = 10").Scan(&got); err != nil {
				t.Fatal(err)
			}
			want := body
			if tc.refused {
				want = "original"
			}
			if got != want {
				t.Fatalf("body = %q, want %q", got, want)
			}
		})
	}
}

func TestCommentKeepsItsPersonsWords(t *testing.T) {
	d, _, mk := discardEnvHome(t)
	exec(t, d, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Person', 'member', 0)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'worker', 'p2', 1)",
		"INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(1, 1, 'p2', 'original', 1), (2, 1, 'worker', 'agent words', 1)")
	callAs := func(person, method string, comment int, text, request string) map[string]any {
		t.Helper()
		s := mk("", nil)
		if person == "p2" {
			s.Wrap(method, func(next func(*rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
				return func(c *rpc.Conn, p map[string]any) (any, error) {
					c.Caller = rpc.Caller{Kind: "person", Key: person, Role: "member"}
					return next(c, p)
				}
			})
		}
		return call(t, s, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":%q,"params":{"task":1,"comment":%d,"text":%q,"request_id":%q}}`, method, comment, text, request))[0]
	}
	if got := callAs("p1", "task.comment.edit", 1, "changed", "edit-other"); !strings.Contains(errText(got), "p2's own message") {
		t.Fatalf("owner editing another person's words: %v", got)
	}
	if count(t, d, "SELECT COUNT(*) FROM task_comments WHERE id = 1 AND body = 'original'") != 1 {
		t.Fatal("refused edit changed the comment")
	}
	if got := callAs("p2", "task.comment.edit", 1, "own edit", "edit-own"); got["result"] == nil {
		t.Fatalf("person edits own comment: %v", got)
	}
	if got := callAs("p1", "task.comment.edit", 2, "owner edit", "edit-agent"); got["result"] == nil {
		t.Fatalf("owner edits agent comment: %v", got)
	}
	if got := callAs("p1", "task.comment.delete", 1, "", "delete-other"); got["result"] == nil {
		t.Fatalf("owner deletes comment: %v", got)
	}
}
