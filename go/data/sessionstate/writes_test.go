package sessionstate_test

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/kit/store"
)

// open is a scratch board whose clock reads 1000.
func open(t *testing.T) db.Q {
	t.Helper()
	q, err := store.Open(filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	was := db.Now
	db.Now = func() int64 { return 1000 }
	t.Cleanup(func() { db.Now = was; _ = q.Close() })
	return q
}

func TestAgentStateWritesCreateIdleRowsAndKeepRunning(t *testing.T) {
	q := open(t)
	_ = sessionstate.Terminal(q, "a", "%1", "/w")
	s, _ := db.GetAgentState(q, "a")
	if s == nil || s.State != "IDLE" || s.Terminal.String != "%1" {
		t.Fatalf("%+v", s)
	}
	_ = sessiontest.Set(q, "a", "RUNNING", 0, "")
	if ok, _ := sessionstate.Moved(q, "a", "x"); ok {
		t.Fatal("overwrote RUNNING")
	}
	_ = sessiontest.Set(q, "a", "PARKED", 50, "by hand")
	if due, _ := db.DueAgents(q, 49); len(due) != 0 {
		t.Fatal("not yet due")
	}
	if due, _ := db.DueAgents(q, 50); len(due) != 1 {
		t.Fatal("due")
	}
	sessiontest.Close(q, "a", "sess")
	if s, _ := db.GetAgentState(q, "a"); !s.ClosedAt.Valid || s.ResumeSession.String != "sess" {
		t.Fatalf("%+v", s)
	}
	_ = sessionstate.Up(q, "a")
	if s, _ := db.GetAgentState(q, "a"); s.ClosedAt.Valid || s.ResumeSession.Valid {
		t.Fatalf("%+v", s)
	}
	_, _ = q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(9, 't', 'a', 'human', 1)")
	const give, clearTask = true, false
	_ = db.SetCurrentTask(q, "a", 9, give)
	if n, ok, _ := db.CurrentTask(q, "a"); n != 9 || !ok {
		t.Fatal(n, ok)
	}
	_ = db.SetCurrentTask(q, "a", 0, clearTask)
	if _, ok, _ := db.CurrentTask(q, "a"); ok {
		t.Fatal("not cleared")
	}
}

func TestEveryTerminalNamedForAnAgentIsKeptAfterTheAgentMoves(t *testing.T) {
	q := open(t)
	row := func(handle string) (agent any, opened int64, closed any) {
		t.Helper()
		if err := q.QueryRow("SELECT agent, opened_at, closed_at FROM agent_terminals WHERE handle = ?", handle).Scan(&agent, &opened, &closed); err != nil {
			t.Fatal(handle, err)
		}
		return
	}
	if err := sessionstate.Terminal(q, "a", "%1", "/wt"); err != nil {
		t.Fatal(err)
	}
	db.Now = func() int64 { return 2000 }
	_ = sessionstate.Terminal(q, "a", "%1", "/wt") // the launch names the pane its spawn named: still the first opening
	_ = sessionstate.Terminal(q, "a", "%2", "/wt") // a relaunch moves the agent; %1 stays on record
	_ = sessionstate.Terminal(q, "a", "", "/wt")   // a close names no terminal and records none
	if a, at, c := row("%1"); a != "a" || at != 1000 || c != nil {
		t.Fatal(a, at, c)
	}
	if a, at, _ := row("%2"); a != "a" || at != 2000 {
		t.Fatal(a, at)
	}
	_, _ = q.Exec("UPDATE agent_terminals SET closed_at = 1500 WHERE handle = '%1'")
	db.Now = func() int64 { return 3000 }
	_ = sessionstate.Terminal(q, "b", "%1", "/wt2") // a handle reused for another agent is a new opening
	if a, at, c := row("%1"); a != "b" || at != 3000 || c != nil {
		t.Fatal(a, at, c)
	}
	_ = db.RecordTerminal(q, "%3", "") // a terminal opened with no agent
	if a, _, _ := row("%3"); a != nil {
		t.Fatal(a)
	}
	var n int
	_ = q.QueryRow("SELECT COUNT(*) FROM agent_terminals").Scan(&n)
	if n != 3 {
		t.Fatal(n)
	}
}

// A session that ends or is taken off its machine takes its turn with it; a parked agent keeps its wait.
func TestAGoneSessionEndsOnlyARunningTurn(t *testing.T) {
	q := open(t)
	for agent, gone := range map[string]func() error{
		"ended":   func() error { return sessionstate.Ended(q, "ended", "", "gone") },
		"dropped": func() error { return sessionstate.Dropped(q, "dropped", "gone") },
	} {
		for _, was := range []string{"RUNNING", "PARKED"} {
			if err := sessiontest.Set(q, agent, was, 50, "was"); err != nil {
				t.Fatal(err)
			}
			if err := gone(); err != nil {
				t.Fatal(err)
			}
			want := map[string]string{"RUNNING": "IDLE", "PARKED": "PARKED"}[was]
			if s, _ := db.GetAgentState(q, agent); s.State != want || s.WakeAt.Valid != (want == "PARKED") {
				t.Errorf("%s from %s: %+v", agent, was, s)
			}
		}
	}
}
