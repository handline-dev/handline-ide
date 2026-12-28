package setaside

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/asideboard"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/watcher"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

// forked is two boards that are one board up to a point: the old master's, which went on writing after it (aside), and the current
// one, a copy of it at that point, which wrote its own rows after it from the same next ids (cur).
func forked(t *testing.T, before, after func(q *sql.DB)) (aside, cur *sql.DB, stores []string) {
	t.Helper()
	dir := t.TempDir()
	a, err := storetest.OpenAt(t, filepath.Join(dir, "aside.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.Close() })
	before(a)
	if _, err := a.Exec("VACUUM INTO ?", filepath.Join(dir, "cur.sqlite")); err != nil {
		t.Fatal(err)
	}
	c, err := storetest.OpenAt(t, filepath.Join(dir, "cur.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	after(a)
	// The old master kept a person's says in their store (the owner's, which storetest attached), beside its board.
	var file string
	scan(t, a.QueryRow("SELECT file FROM pragma_database_list WHERE name = ?", store.PersonSchema("p1")), &file)
	return a, c, []string{file}
}

func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// fork is two forked boards and the ids of the rows the old master wrote after the split: a comment on the task both hold, two tasks
// opened by one agent in one second, a comment on the first, and a person's message. The current board wrote a task, a comment and a
// message of its own after the split, from the same ids.
type fork struct {
	aside, cur                                    *sql.DB
	stores                                        []string
	shared, later, sharedNote, onLater, say, mine int64
}

func (f fork) local() Local { return Local{DB: f.aside, Stores: f.stores} }

func newFork(t *testing.T) fork {
	id := must[int64](t)
	var f fork
	f.aside, f.cur, f.stores = forked(t, func(a *sql.DB) {
		f.shared = id(db.NewTask(a, "shared work", "a2", "a1", 0, 2, "report", 0, ""))
		id(db.AddComment(a, f.shared, "a2", "before the split"))
		id(boardSay(t, a, "p1", "a2", "said before"))
	}, func(a *sql.DB) {
		f.sharedNote = id(db.AddComment(a, f.shared, "a2", "written on the old master"))
		f.later = id(db.NewTask(a, "made on the old master", "a3", "a2", 0, 1, "report", 0, ""))
		second := id(db.NewTask(a, "made next on the old master", "a3", "a2", 0, 1, "report", 0, ""))
		if _, err := a.Exec("UPDATE tasks SET created_at = 1000 WHERE id IN (?, ?)", f.later, second); err != nil {
			t.Fatal(err)
		}
		f.onLater = id(db.AddComment(a, f.later, "a3", "on the new task"))
		f.say = id(db.AddRequest(a, db.NewRequest{Requester: "p1", Target: "a2", Body: "said after", Kind: "say", State: db.Landed}))
		id(db.AddRequest(a, db.NewRequest{Requester: "a2", Target: "p1", Body: "an agent's answer", Kind: "say", State: db.Landed}))
		if _, err := db.MarkTaskDone(a, f.shared, "abc123"); err != nil {
			t.Fatal(err)
		}
	})
	f.mine = id(db.NewTask(f.cur, "the current board's own", "a5", "a4", 0, 2, "report", 0, ""))
	id(db.AddComment(f.cur, f.mine, "a5", "the current board's own comment"))
	id(db.AddRequest(f.cur, db.NewRequest{Requester: "a4", Target: "a5", Body: "own", Kind: "say"}))
	return f
}

// boardSay writes a say between a person and an agent to the board's own table, where a board set aside by an older daemon kept it (a
// say of a person is kept in their store now, which is no part of a board's file).
func boardSay(t *testing.T, q db.Q, requester, target, body string) (int64, error) {
	t.Helper()
	rid, err := store.TakeRequestID(q)
	if err != nil {
		return 0, err
	}
	_, err = q.Exec("INSERT INTO board_requests(id, ts, requester, target, body, kind, chain_id, state, edge_ok, landed_at, state_at) "+
		"VALUES(?, ?, ?, ?, ?, 'say', ?, 'landed', 1, ?, ?)", rid, db.Now(), requester, target, body, strconv.FormatInt(rid, 10), db.Now(), db.Now())
	return rid, err
}

const board = "n1:db.set-aside-1.sqlite"

type Key = asideboard.Key

func scan(t *testing.T, r *sql.Row, dest ...any) {
	t.Helper()
	if err := r.Scan(dest...); err != nil {
		t.Fatal(err)
	}
}

// Rows written on the old master after the split are listed, those before it are not, and the current board's own rows after it,
// with the same ids, are not taken for shared ones.
func TestASetAsideBoardListsWhatItWroteAfterTheSplit(t *testing.T) {
	f := newFork(t)
	l, err := List(f.cur, f.local(), board)
	if err != nil {
		t.Fatal(err)
	}
	if l.Split.Tasks != f.shared || l.Split.Comments != f.sharedNote-1 || l.Split.At == "" {
		t.Fatalf("split = %+v, want tasks %d and comments %d", l.Split, f.shared, f.sharedNote-1)
	}
	type seen struct {
		kind string
		id   int64
		text string
	}
	var got []seen
	for _, it := range l.Items {
		got = append(got, seen{it.Kind, it.ID, it.Text})
	}
	want := []seen{{KindTask, f.later, ""}, {KindTask, f.later + 1, ""}, {KindComment, f.sharedNote, "written on the old master"},
		{KindComment, f.onLater, "on the new task"}, {KindDone, f.shared, "abc123"}, {KindSay, f.say, "said after"}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("listed %+v, want %+v", got, want)
	}
	if it := l.Items[2]; it.TaskHere == nil || *it.TaskHere != f.shared || it.TaskTitle != "shared work" || it.Who != "a2" {
		t.Fatalf("the comment on the shared task: %+v", it)
	}
	if it := l.Items[3]; it.TaskHere != nil {
		t.Fatalf("a comment on a task made after the split has no task here yet: %+v", it)
	}
}

// Everything the set-aside board wrote after the split goes back with no pick: the tasks as drafts, a comment under the task it was put
// back as, a done as a comment on its task, a person's message delivered; a second run puts nothing back twice.
func TestASetAsideBoardGoesBackWhole(t *testing.T) {
	f := newFork(t)
	src := f.local()
	put, refused, err := putBack(f.cur, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(put) != 6 || len(refused) != 0 || put[0].Kind != KindTask || put[1].Kind != KindTask {
		t.Fatalf("put %+v, refused %+v: want both tasks first, then two comments, the done and the message", put, refused)
	}
	newID := map[Key]int64{}
	for _, r := range put {
		newID[Key{Kind: r.Kind, ID: r.ID}] = r.NewID
	}
	var title, owner, opener string
	scan(t, f.cur.QueryRow("SELECT title, owner, opened_by FROM tasks WHERE id = ? AND queued_at IS NULL", newID[Key{Kind: KindTask, ID: f.later}]), &title, &owner, &opener)
	if title != "made on the old master" || owner != "a3" || opener != "a2" {
		t.Fatalf("the task put back is %q for %s by %s, want a draft as it was", title, owner, opener)
	}
	var task int64
	scan(t, f.cur.QueryRow("SELECT task_id FROM task_comments WHERE id = ?", newID[Key{Kind: KindComment, ID: f.onLater}]), &task)
	if task != newID[Key{Kind: KindTask, ID: f.later}] {
		t.Fatalf("the new task's comment went under T%d, want the task it was put back as", task)
	}
	scan(t, f.cur.QueryRow("SELECT task_id FROM task_comments WHERE id = ?", newID[Key{Kind: KindComment, ID: f.sharedNote}]), &task)
	if task != f.shared {
		t.Fatalf("the shared task's comment went under T%d, want T%d", task, f.shared)
	}
	var body string
	scan(t, f.cur.QueryRow("SELECT task_id, body FROM task_comments WHERE id = ?", newID[Key{Kind: KindDone, ID: f.shared}]), &task, &body)
	if task != f.shared || body != DoneText+"abc123" {
		t.Fatalf("the done went back as %q on T%d", body, task)
	}
	var state string
	scan(t, f.cur.QueryRow("SELECT body, state FROM requests WHERE id = ?", newID[Key{Kind: KindSay, ID: f.say}]), &body, &state)
	if body != "said after" || state != db.Landed {
		t.Fatalf("the message went back as %q, %s", body, state)
	}

	count := func() (n int) {
		scan(t, f.cur.QueryRow("SELECT (SELECT COUNT(*) FROM tasks) + (SELECT COUNT(*) FROM task_comments) + (SELECT COUNT(*) FROM requests)"), &n)
		return n
	}
	before := count()
	if put, refused, err = putBack(f.cur, src); err != nil || len(put) != 0 || len(refused) != 0 || count() != before {
		t.Fatalf("a second run put %+v, refused %+v (%v): want nothing", put, refused, err)
	}
	if got := wentBack(t, f.cur); got != "comment:2 done:1 say:1 task:2" {
		t.Fatalf("put back from the board: %s", got)
	}
}

// A person's message put back is told to the chat and the inbox that are open, though it is older than the newest message they were told.
// It keeps the time it was written and shows as read.
func TestAMessagePutBackIsToldToAnOpenChat(t *testing.T) {
	f := newFork(t)
	written := int64(db.Now()) - 7200
	if _, err := f.aside.Exec(string("UPDATE "+store.Schema(store.PersonSchema("p1"))+".requests SET ts = ?, state_at = ? WHERE id = ?"), written, written, f.say); err != nil {
		t.Fatal(err)
	}
	log := &stream.Log{DB: f.cur}
	env := &reads.Env{DB: f.cur}
	chat, inbox := &watcher.ChatLines{Reads: env}, &watcher.Inbox{Reads: env}
	look := func() {
		t.Helper()
		for _, scan := range []func(*sql.DB, watcher.Emit) error{chat.Scan, inbox.Scan} {
			if err := scan(f.cur, func(e stream.Entry) (*stream.Event, error) { return log.Append(e) }); err != nil {
				t.Fatal(err)
			}
		}
	}
	look()
	must[int64](t)(db.AddRequest(f.cur, db.NewRequest{Requester: "p1", Target: "a2", Body: "said here just now", Kind: "say"}))
	look()
	before := must[[]*stream.Event](t)(log.Since(0, []string{"chat", "inbox"}, "", 100))
	if _, _, err := putBack(f.cur, f.local()); err != nil {
		t.Fatal(err)
	}
	look()
	at := time.Unix(written, 0).UTC()
	told := map[string]int{}
	for _, e := range must[[]*stream.Event](t)(log.Since(0, []string{"chat", "inbox"}, "", 100))[len(before):] {
		type message struct {
			Body        string
			At, Created time.Time
			Read        bool
		}
		if e.Type == "chat.line_removed" {
			continue
		}
		var data struct {
			message
			Message *message // a chat.line's
		}
		if err := json.Unmarshal(e.Data, &data); err != nil {
			t.Fatal(err)
		}
		m := data.message
		if data.Message != nil {
			m = *data.Message
		}
		if m.Body != "said after" {
			continue
		}
		told[e.Topic]++
		if e.Topic == "chat" && (*e.Agent != "a2" || !m.At.Equal(at)) || e.Topic == "inbox" && (!m.Read || !m.Created.Equal(at)) {
			t.Errorf("%s told %s, want it in a2's chat and read, written at %s", e.Type, e.Data, at)
		}
	}
	if told["chat"] != 1 || told["inbox"] != 1 {
		t.Fatalf("the message put back was told %v, want once to the chat and once to the inbox", told)
	}
}

// A comment whose task is not on this board (here its task was refused before) is refused once, and kept so: the next run asks nothing.
func TestACommentWithNoTaskIsRefusedOnce(t *testing.T) {
	f := newFork(t)
	src := f.local()
	if _, err := asideboard.KeepPutBack(f.cur, board, Key{Kind: KindTask, ID: f.later}, 0); err != nil {
		t.Fatal(err)
	}
	put, refused, err := putBack(f.cur, src)
	if err != nil {
		t.Fatal(err)
	}
	if len(refused) != 1 || refused[0].Kind != KindComment || refused[0].ID != f.onLater || len(put) != 4 {
		t.Fatalf("put %+v, refused %+v: want the comment on the refused task refused alone", put, refused)
	}
	if put, refused, err = putBack(f.cur, src); err != nil || len(put) != 0 || len(refused) != 0 {
		t.Fatalf("a second run put %+v, refused %+v (%v): want the refused comment not asked again", put, refused, err)
	}
	if got := wentBack(t, f.cur); got != "comment:1 done:1 say:1 task:1" {
		t.Fatalf("a refused item is not counted: %s", got)
	}
}

// wentBack is the count of each kind put back here (a refused item, kept with new id 0, is none), as "kind:n" in kind order.
func wentBack(t *testing.T, q *sql.DB) string {
	t.Helper()
	rs, err := q.Query("SELECT kind, COUNT(*) FROM put_back WHERE new_id > 0 GROUP BY kind ORDER BY kind")
	if err != nil {
		t.Fatal(err)
	}
	defer rs.Close()
	var out []string
	for rs.Next() {
		var kind string
		var n int
		if err := rs.Scan(&kind, &n); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%s:%d", kind, n))
	}
	if err := rs.Err(); err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, " ")
}

// putBack enters every item List finds on cur.
func putBack(cur *sql.DB, src Source) (put, refused []Result, err error) {
	l, err := List(cur, src, board)
	if err != nil {
		return nil, nil, err
	}
	return PutBackListed(cur, board, l)
}

// Local is a Source on a board file this process opened.
type Local struct {
	DB     *sql.DB
	Stores []string // the person stores beside it
}

func (l Local) Rows(table string, before int64, limit int) ([]Row, error) {
	return asideboard.Read(l.DB, l.Stores, table, before, limit)
}
func (l Local) Dones(since, after int64, limit int) ([]Row, error) {
	return asideboard.DonesSince(l.DB, since, after, limit)
}
