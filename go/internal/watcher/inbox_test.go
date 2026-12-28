package watcher

import (
	"database/sql"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

const t0 = 1_000_000

func inboxRows(t *testing.T, l *stream.Log) []*stream.Event {
	t.Helper()
	got, err := l.Since(0, []string{"inbox"}, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func request(t *testing.T, d *sql.DB, id, ts int64, requester, target, body string) {
	t.Helper()
	exec(t, d, "INSERT INTO board_requests(id, ts, requester, target, body, state, edge_ok) VALUES(?, ?, ?, ?, ?, 'queued', 1)", id, ts, requester, target, body)
}

func TestTheInboxIsToldWhenAnItemArrivesChangesOrLeavesAndTheFirstLookSaysNothing(t *testing.T) {
	d, l := rig(t)
	request(t, d, 1, t0-100, "amy", "bob", "old for bob")
	request(t, d, 2, t0-100, "amy", "p1", "old for you")
	in := &Inbox{Reads: &reads.Env{DB: d}, Now: func() time.Time { return time.Unix(t0, 0) }}
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	if err := in.Scan(d, emit); err != nil || len(inboxRows(t, l)) != 0 {
		t.Fatalf("the first look said something: %v %v", err, inboxRows(t, l))
	}
	if err := in.Scan(d, emit); err != nil || len(inboxRows(t, l)) != 0 {
		t.Fatalf("nothing changed: %v", inboxRows(t, l))
	}
	// an agent's item arrives, then is read
	request(t, d, 3, t0+5, "amy", "bob", "do x\nmore")
	in.Scan(d, emit)
	got := inboxRows(t, l)
	var item map[string]any
	if len(got) != 1 || got[0].Type != "inbox.added" || *got[0].Agent != "bob" || *got[0].Title != "do x" || string(got[0].Target) != `{"id":"3","screen":"inbox"}` ||
		json.Unmarshal(got[0].Data, &item) != nil || item["id"] != float64(3) || item["read"] != false {
		t.Fatalf("%+v %s", got, got[0].Data)
	}
	exec(t, d, "UPDATE board_requests SET read_at = ?, state_at = ? WHERE id = 3", t0+9, t0+9)
	in.Scan(d, emit)
	if got = inboxRows(t, l); len(got) != 2 || got[1].Type != "inbox.changed" || !json.Valid(got[1].Data) {
		t.Fatalf("%+v", got)
	}
	// the founder's inbox: an item arrives for them
	request(t, d, 4, t0+10, "amy", "p1", "decide?")
	in.Scan(d, emit)
	if got = inboxRows(t, l); len(got) != 3 || got[2].Type != "inbox.added" || *got[2].Agent != "amy" {
		t.Fatalf("%+v", got)
	}
	// a cursor moves: the item is read
	exec(t, d, "INSERT INTO cursors(name, row_id, updated) VALUES('for_you_seen:p1:amy', 99, 0)")
	in.Scan(d, emit)
	got = inboxRows(t, l)
	if len(got) != 5 { // items 2 and 4 both turn read
		t.Fatalf("%d rows: %+v", len(got), got)
	}
	// the founder's inbox is rebuilt only when dirty: a change nothing touched waits for the next touch of one of their requests
	request(t, d, 6, t0+12, "amy", "bob", "for bob")
	in.Scan(d, emit)
	if len(inboxRows(t, l)) != 6 {
		t.Fatalf("%d rows", len(inboxRows(t, l)))
	}
	exec(t, d, "UPDATE board_requests SET body = 'edited quietly' WHERE id = 4")
	in.Scan(d, emit)
	if len(inboxRows(t, l)) != 6 {
		t.Fatalf("the founder's inbox was rebuilt with nothing of theirs touched")
	}
	request(t, d, 5, t0+13, "amy", "p1", "another")
	in.Scan(d, emit)
	if got = inboxRows(t, l); len(got) != 8 { // item 5 arrives and the quiet edit of item 4 is told with it
		t.Fatalf("%d rows", len(got))
	}
	// an item leaves the founder's inbox: dealt with
	exec(t, d, "UPDATE board_requests SET state = 'landed', state_at = ? WHERE id = 5", t0+20)
	in.Scan(d, emit)
	got = inboxRows(t, l)
	last := got[len(got)-1]
	json.Unmarshal(last.Data, &item)
	_, answered := item["answered"]
	if len(got) != 9 || last.Type != "inbox.changed" || item["id"] != float64(5) || item["read"] != true || answered {
		t.Fatalf("%d rows: %+v %s", len(got), last, last.Data)
	}
}

// With two people each one's inbox is told, each item read for the person it is to: Kim's seen mark turns her item read and leaves the
// owner's unread.
func TestEachPersonsInboxIsToldAndReadForThatPerson(t *testing.T) {
	d, l := rig(t)
	exec(t, d, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	in := &Inbox{Reads: &reads.Env{DB: d}, Now: func() time.Time { return time.Unix(t0, 0) }}
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	if err := in.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	request(t, d, 1, t0+5, "amy", "p1", "for the owner")
	request(t, d, 2, t0+5, "amy", "p2", "for Kim")
	if err := in.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	read := func(e *stream.Event) (float64, any) {
		var item map[string]any
		if json.Unmarshal(e.Data, &item) != nil {
			t.Fatalf("%s", e.Data)
		}
		return item["id"].(float64), item["read"]
	}
	got := inboxRows(t, l)
	if len(got) != 2 {
		t.Fatalf("%d rows: %+v", len(got), got)
	}
	for i, e := range got {
		if id, r := read(e); id != float64(i+1) || r != false || e.Type != "inbox.added" {
			t.Fatalf("row %d: %s %s", i, e.Type, e.Data)
		}
	}
	exec(t, d, "INSERT INTO cursors(name, row_id, updated) VALUES('for_you_seen:p2:amy', 99, 0)")
	if err := in.Scan(d, emit); err != nil {
		t.Fatal(err)
	}
	got = inboxRows(t, l)
	if len(got) != 3 {
		t.Fatalf("%d rows: %+v", len(got), got)
	}
	if id, r := read(got[2]); id != 2 || r != true {
		t.Fatalf("Kim's seen mark: %s", got[2].Data)
	}
}

func TestAFirstLookThatFailsIsTakenAgainAndStillSaysNothing(t *testing.T) {
	d, l := rig(t)
	for i := int64(1); i <= 50; i++ {
		request(t, d, i, t0-100, "amy", "bob", "old")
	}
	request(t, d, 51, t0-100, "amy", "p1", "old for you")
	in := &Inbox{Reads: &reads.Env{DB: d}, Now: func() time.Time { return time.Unix(t0, 0) }}
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	dead, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "dead.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	dead.Close()
	if err := in.Scan(dead, emit); err == nil {
		t.Fatal("a first look on a closed database succeeded")
	}
	if err := in.Scan(d, emit); err != nil || len(inboxRows(t, l)) != 0 {
		t.Fatalf("the retried first look said something: %v %d rows", err, len(inboxRows(t, l)))
	}
}

func TestInboxEventsMatchTheRecordedRows(t *testing.T) {
	now := int64(1_790_000_000) // fixed: the recorded rows carry the times
	py, events := parity(t, func(d *sql.DB) Detector { return &Inbox{Reads: &reads.Env{DB: d}} },
		func(run func(sqltext.SQL, ...any)) {
			run("INSERT INTO board_requests(id, ts, requester, target, body, state, edge_ok) VALUES(1, ?, 'amy', 'bob', 'old', 'queued', 1)", now-100)
			run("INSERT INTO board_requests(id, ts, requester, target, body, state, edge_ok) VALUES(2, ?, 'amy', 'p1', 'old for you', 'queued', 1)", now-100)
		},
		func(run func(sqltext.SQL, ...any)) {
			run("INSERT INTO board_requests(id, ts, requester, target, body, kind, state, edge_ok) VALUES(3, ?, 'amy', 'bob', 'do x', 'task', 'queued', 1)", now+100)
			run("INSERT INTO board_requests(id, ts, requester, target, body, state, edge_ok) VALUES(4, ?, 'cat', 'p1', 'decide?', 'queued', 1)", now+100)
			run("UPDATE board_requests SET read_at = ?, state_at = ? WHERE id = 1", now+101, now+101)
			run("INSERT INTO cursors(name, row_id, updated) VALUES('for_you_seen:p1:amy', 99, 0)")
			run("UPDATE board_requests SET state = 'answered', state_at = ? WHERE id = 4", now+102)
		})
	if len(py) != len(events) || len(py) == 0 {
		t.Fatalf("recorded %d rows, go wrote %d", len(py), len(events))
	}
	for i, e := range events {
		sameRow(t, i, py[i], e)
		if !same(py[i]["data"], e.Data) {
			t.Errorf("row %d data: want %v, got %s", i, py[i]["data"], e.Data)
		}
	}
}
