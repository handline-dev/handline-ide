package runner

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
)

// copiedStore makes person's store with one message to agent a1 and a1's reply, copies it into person's folder under home as a
// runner's mirror holds it, and marks the copy matched at at.
func copiedStore(t *testing.T, home, person string, at time.Time) {
	t.Helper()
	path := filepath.Join(home, "people", person, "store.sqlite")
	db := storetest.Open(t)
	if err := store.AttachPerson(db, person, path); err != nil {
		t.Fatal(err)
	}
	schema := store.Schema(store.PersonSchema(person))
	say := "INSERT INTO " + schema + ".requests(id, ts, requester, target, body, kind, state) VALUES(?, ?, ?, ?, ?, 'say', 'landed')"
	row := "INSERT INTO " + schema + ".transcript_events(agent, seq, at, kind, body) VALUES(?, 1, 10, 'text', ?)"
	for _, q := range []struct {
		text sqltext.SQL
		args []any
	}{
		{say, []any{1, 10, person, "a1", "hello from " + person}},
		{say, []any{2, 11, "a1", person, "hi back"}},
		{say, []any{3, 12, "a2", person, "another agent"}},
		{row, []any{"a1", "said"}},
		{row, []any{"a2", "not asked"}},
	} {
		if _, err := db.Exec(string(q.text), q.args...); err != nil {
			t.Fatal(err)
		}
	}
	var copies boardcopy.Stores
	copies.Sync(home, []string{person}, func(string) string { return path }, t.Logf)
	probe := filepath.Join(t.TempDir(), "probe.sqlite")
	for end := time.Now().Add(15 * time.Second); boardcopy.Restore(boardcopy.StoreDir(home, person), probe) != nil; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("the store's copy never held a restorable change")
		}
	}
	db.Close()
	if err := copies.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := boardcopy.MarkMatched(home, person, at); err != nil {
		t.Fatal(err)
	}
}

// On a person's own machine an offline read answers from their copy of their store, with the copy's age; another person, or a machine
// that keeps no copy of the asker's store (a shared machine holds other people's), is told the store is offline and is never given a copy.
func TestAnOfflineReadAnswersFromTheAskersOwnCopyAndNoOthers(t *testing.T) {
	home := t.TempDir()
	at := time.Now().Add(-90 * time.Second)
	copiedStore(t, home, "p2", at)
	r := &Runner{cfg: Config{Home: home, Log: t.Logf}}

	got, err := r.OfflineChat("p2", "a1")
	if err != nil {
		t.Fatal(err)
	}
	says := got["says"].([]map[string]any)
	if len(says) != 2 || says[0]["body"] != "hello from p2" || says[1]["body"] != "hi back" {
		t.Fatalf("says %v", says)
	}
	if rows := got["transcript"].([]map[string]any); len(rows) != 1 || rows[0]["body"] != "said" {
		t.Fatalf("transcript %v", rows)
	}
	if behind := got["behind_s"].(int64); behind < 89 || behind > 100 {
		t.Fatalf("the copy's age %d s, held at %v", behind, got["matched_at"])
	}
	if left, _ := filepath.Glob(filepath.Join(home, "people", "p2", "store-read-*")); len(left) != 0 {
		t.Fatalf("the scratch of the read was left behind: %v", left)
	}

	for _, asker := range []string{"p3", "p1", "", "../p2"} { // this machine holds p2's copy only
		if got, err := r.OfflineChat(asker, "a1"); err == nil || got != nil || err.Error() == "" {
			t.Fatalf("%q was answered %v, %v", asker, got, err)
		}
	}
}

// A copy that never held what the main computer sent (no age) is not read: it is offline.
func TestAnOfflineReadWithACopyThatNeverMatchedIsOffline(t *testing.T) {
	home := t.TempDir()
	copiedStore(t, home, "p2", time.Now())
	if err := boardcopy.ForgetMatched(home, "p2"); err != nil {
		t.Fatal(err)
	}
	if got, err := (&Runner{cfg: Config{Home: home}}).OfflineChat("p2", "a1"); err == nil {
		t.Fatalf("answered %v", got)
	}
}
