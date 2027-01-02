package db_test

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

// A launch that names itself after its request was told fills the session in; an older launch's name never does.
func TestOnlyTheNewestLaunchNamesTheToldSession(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if _, err := q.Exec("INSERT INTO agent_state(agent,state,updated) VALUES('a','IDLE',1)"); err != nil {
		t.Fatal(err)
	}
	for _, launch := range []string{"old", "new"} {
		if _, err := db.AddEvent(q, "a", db.SessionPreparedKind, db.KV{K: "launch", V: launch}); err != nil {
			t.Fatal(err)
		}
	}
	told := func(launch, session, want string) {
		t.Helper()
		if err := db.RecordChatSession(q, "a", "acct", session, launch); err != nil {
			t.Fatal(err)
		}
		if got, err := db.NotifiedSession(q, "a"); err != nil || got != want {
			t.Fatalf("%s %s: notified %q, want %q (%v)", launch, session, got, want, err)
		}
	}
	told("new", "untold", "")
	if err := db.SetCursor(q, "notify:a", 1); err != nil {
		t.Fatal(err)
	}
	told("old", "s-old", "")
	told("new", "s-new", "s-new")
	told("new", "s-later", "s-new")
}
