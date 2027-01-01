package db

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/storetest"
)

func open(t *testing.T) Q {
	t.Helper()
	dir, err := os.MkdirTemp("", "db")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	d, err := storetest.OpenAt(t, filepath.Join(dir, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	Now = func() int64 { return 1000 }
	t.Cleanup(func() { Now = defaultNow })
	return d
}

func TestEventsKeepKeyOrderAndDedup(t *testing.T) {
	q := open(t)
	id, err := AddEvent(q, "a", "ask", KV{"to", "b"}, KV{"n", 2})
	if err != nil || id == 0 {
		t.Fatal(id, err)
	}
	var p string
	q.QueryRow("SELECT payload FROM events WHERE id = ?", id).Scan(&p)
	if p != `{"to": "b", "n": 2}` {
		t.Fatal(p)
	}
	if id, _ := AddEventDeduped(q, "a", "k", "once"); id == 0 {
		t.Fatal("first dedup write lost")
	}
	if id, _ := AddEventDeduped(q, "a", "k", "once"); id != 0 {
		t.Fatal("second dedup write landed")
	}
}

func TestMetaAndCursors(t *testing.T) {
	q := open(t)
	if _, ok, _ := Meta(q, "x"); ok {
		t.Fatal("unset meta reads as set")
	}
	SetMeta(q, "taskhold:1", "v")
	SetMeta(q, "taskhold:2", "")
	SetMeta(q, "other", "v")
	names, _ := MetaNames(q, "taskhold:")
	if len(names) != 2 {
		t.Fatal(names)
	}
	if v, ok, _ := Meta(q, "taskhold:1"); v != "v" || !ok {
		t.Fatal(v, ok)
	}
	ClearMeta(q, "taskhold:1")
	if _, ok, _ := Meta(q, "taskhold:1"); ok {
		t.Fatal("cleared")
	}
	if n, _ := Cursor(q, "c"); n != 0 {
		t.Fatal(n)
	}
	SetCursor(q, "c", 7)
	if n, _ := Cursor(q, "c"); n != 7 {
		t.Fatal(n)
	}
	if at, ok, _ := CursorUpdated(q, "c"); !ok || at != 1000 {
		t.Fatal(at, ok)
	}
}

func TestToldAheadDropsMarksOutsideTheLine(t *testing.T) {
	q := open(t)
	MarkToldAhead(q, "a", 5, []int64{5})
	MarkToldAhead(q, "a", 6, []int64{6})
	if ok, _ := ToldAhead(q, "a", 5); ok {
		t.Fatal("a request that left the line stays marked")
	}
	if ok, _ := ToldAhead(q, "a", 6); !ok {
		t.Fatal("mark lost")
	}
	SetCursor(q, "notify:a", 3)
	ForgetTold(q, "a")
	if ok, _ := ToldAhead(q, "a", 6); ok {
		t.Fatal("forget_told left a mark")
	}
	if _, ok, _ := CursorUpdated(q, "notify:a"); ok {
		t.Fatal("forget_told left the notify cursor")
	}
}

func TestMetaIsReplacedOnlyWhileItsJSONHoldsTheFields(t *testing.T) {
	q := open(t)
	must(t, SetMetaAt(q, "run", `{"state": "running", "started": 5}`, 10))
	if ok, err := ReplaceMetaIfAt(q, 20, "run", `{"state": "done"}`, KV{"state", "running"}, KV{"started", 6}); ok || err != nil {
		t.Fatal("replaced a run started at another time", err)
	}
	if ok, err := ReplaceMetaIfAt(q, 20, "run", `{"state": "done"}`, KV{"state", "running"}, KV{"started", 5}); !ok || err != nil {
		t.Fatal("kept the run it was asked to end", err)
	}
	if v, _, _ := Meta(q, "run"); v != `{"state": "done"}` {
		t.Fatal(v)
	}
	must(t, SetMeta(q, "name", " "))
	must(t, SetMetaIfBlank(q, "name", "a"))
	must(t, SetMetaIfBlank(q, "name", "b"))
	must(t, SetMetaIfNone(q, "name", "c"))
	if v, _, _ := Meta(q, "name"); v != "a" {
		t.Fatal(v)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestCursorsMoveOnlyAsTheirWriteSays(t *testing.T) {
	q := open(t)
	must(t, SetCursorIfNone(q, "c", 5, 1))
	must(t, SetCursorIfNone(q, "c", 9, 1))
	must(t, RaiseCursor(q, "c", 3))
	must(t, MoveCursor(q, "c", 4, 8))
	if id, _ := Cursor(q, "c"); id != 5 {
		t.Fatal(id)
	}
	must(t, MoveCursor(q, "c", 5, 8))
	must(t, RaiseCursor(q, "c", 10))
	must(t, TouchCursor(q, "c", 77))
	if id, _ := Cursor(q, "c"); id != 10 {
		t.Fatal(id)
	}
	if at, _, _ := CursorUpdated(q, "c"); at != 77 {
		t.Fatal(at)
	}
	if moved, err := TryMoveCursor(q, "c", 8, 11); err != nil || moved {
		t.Fatalf("moved a cursor at a different row: %v, %v", moved, err)
	}
	if moved, err := TryMoveCursor(q, "c", 10, 11); err != nil || !moved {
		t.Fatalf("did not move a cursor at the expected row: %v, %v", moved, err)
	}
	if cleared, err := ClearCursorAt(q, "c", 10); err != nil || cleared {
		t.Fatalf("cleared a cursor at a different row: %v, %v", cleared, err)
	}
	if cleared, err := ClearCursorAt(q, "c", 11); err != nil || !cleared {
		t.Fatalf("did not clear a cursor at the expected row: %v, %v", cleared, err)
	}
}
