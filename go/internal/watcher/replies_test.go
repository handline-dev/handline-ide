package watcher

import (
	"database/sql"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/sqltext"
)

// replyRig is a Replies on a clock the test moves, and what it puts, as "<agent>: <body>" or "withdraw <id>".
type replyRig struct {
	*Replies
	d   *sql.DB
	now int64
	off bool // the account server does not answer: what is put is not sent
	put []push.Note
}

func newReplyRig(t *testing.T) *replyRig {
	t.Helper()
	d, _ := rig(t)
	exec(t, d, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'harbor', '/w', 1)")
	exec(t, d, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(7, 1, 'bob', 'p1', 1), (8, 1, 'amy', 'p1', 1)")
	r := &replyRig{d: d, now: t0}
	r.start(t)
	return r
}

// start is the daemon starting: a Replies that has looked at nothing yet.
func (r *replyRig) start(t *testing.T) {
	r.Replies = &Replies{Reads: &reads.Env{DB: r.d, Home: t.TempDir()}, Put: r.take, Now: func() int64 { return r.now }}
}

func (r *replyRig) take(n push.Note) {
	r.put = append(r.put, n)
	if !r.off {
		if err := n.Sent(); err != nil {
			panic(err)
		}
	}
}

func (r *replyRig) say(t *testing.T, id int64, agent, body string) {
	t.Helper()
	exec(t, r.d, "INSERT INTO board_requests(id, ts, requester, target, body, state, edge_ok, kind) VALUES(?, ?, ?, 'p1', ?, 'queued', 1, 'say')", id, r.now, agent, body)
}

func (r *replyRig) read(t *testing.T, agent string, upTo int64) {
	t.Helper()
	if err := db.RaiseCursor(r.d, db.ForYouSeenOf("p1")+agent, upTo); err != nil {
		t.Fatal(err)
	}
}

// at moves the clock to t0+s and is what a look there puts.
func (r *replyRig) at(t *testing.T, s int64) []string {
	t.Helper()
	r.now, r.put = t0+s, nil
	if err := r.Scan(r.d, nil); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range r.put {
		if !n.Reply || n.Person != "p1" {
			t.Fatalf("%+v", n)
		}
		if n.Silent {
			out = append(out, "withdraw "+n.Withdraw)
		} else {
			out = append(out, fmt.Sprintf("%s: %s: %s", n.ID, n.Title, n.Body))
		}
	}
	return out
}

func is(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: %q, want %q", what, got, want)
	}
}

// A message is told once it has gone unread for 30 seconds, an agent's newest alone; a newer one takes its place; the chat read takes it
// back, once. One read before its 30 seconds is never told.
func TestAReplyIsToldWhenStillUnreadAndTakenBackWhenRead(t *testing.T) {
	r := newReplyRig(t)
	r.say(t, 1, "a7", "First.")
	r.say(t, 2, "a7", "**Done**, see\n`x`")
	r.say(t, 3, "a8", "Hi")
	is(t, "at once", r.at(t, 0))
	if r.now = t0 + 29; r.Pending() {
		t.Fatal("pending before the 30 seconds")
	}
	r.read(t, "a8", 3)
	is(t, "after 29 s", r.at(t, 29))
	if r.now = t0 + 30; !r.Pending() {
		t.Fatal("not pending at 30 seconds")
	}
	is(t, "after 30 s", r.at(t, 30), "chat:a7: bob: Done, see")
	is(t, "again", r.at(t, 31))
	if r.Pending() {
		t.Fatal("pending with nothing to come of age")
	}

	r.say(t, 4, "a7", "One more.")
	is(t, "a newer one, young", r.at(t, 40))
	is(t, "a newer one", r.at(t, 70), "chat:a7: bob: One more.")
	r.read(t, "a7", 3)
	is(t, "read up to the one before", r.at(t, 71))
	r.say(t, 5, "a7", "`x`")
	r.read(t, "a7", 4)
	is(t, "read, with a young one after it", r.at(t, 72))
	is(t, "that one in its place", r.at(t, 102), "chat:a7: bob: New message")
	r.read(t, "a7", 5)
	is(t, "read", r.at(t, 103), "withdraw chat:a7")
	is(t, "still read", r.at(t, 104))
}

// What came of age, or was read, while the daemon was down is told, or taken back, when it is back; what stands is not told again.
func TestReplyNoticesOutliveARestart(t *testing.T) {
	r := newReplyRig(t)
	r.say(t, 1, "a7", "First.")
	r.say(t, 2, "a8", "Hi")
	is(t, "young", r.at(t, 10))
	r.start(t)
	is(t, "after a restart", slices.Sorted(slices.Values(r.at(t, 60))), "chat:a7: bob: First.", "chat:a8: amy: Hi")
	r.read(t, "a8", 2)
	r.start(t)
	r.off = true
	is(t, "after another", r.at(t, 61), "withdraw chat:a8")
	is(t, "waiting to be sent", r.at(t, 62))
	r.start(t)
	r.off = false
	is(t, "not sent before the restart", r.at(t, 63), "withdraw chat:a8")
	r.start(t)
	is(t, "sent before the restart", r.at(t, 64))
}

// An ask, an ask raised by a task comment, the message of a task that waits for the person and a person's or the daemon's own message are no replies.
func TestOnlyAnAgentsChatMessageIsAReply(t *testing.T) {
	r := newReplyRig(t)
	for i, q := range []sqltext.SQL{
		"'a7', 'p1', 'Which one?', 'queued', 1, 'ask', NULL", "'a7', 'p1', '@human?', 'queued', 1, 'say', 5",
		"'p2', 'p1', 'Hello', 'queued', 1, 'say', NULL", "'daemon', 'p1', 'Note', 'queued', 1, 'say', NULL", "'a7', 'a8', 'Hello', 'queued', 1, 'say', NULL",
	} {
		exec(t, r.d, "INSERT INTO board_requests(id, ts, requester, target, body, state, edge_ok, kind, comment_id) VALUES(?, ?, "+q+")", i+1, t0)
	}
	r.say(t, 9, "a7", "Pick one")
	exec(t, r.d, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick', 'p1', 'a7', 1, 'a7')")
	exec(t, r.d, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 9)")
	is(t, "none of them", r.at(t, 60))
}
