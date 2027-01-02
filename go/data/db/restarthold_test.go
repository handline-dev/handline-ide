package db

import (
	"database/sql"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

// A booked settings switch holds what arrives while it can go: not once one try of it is given up, nor while its agent is neither at a
// turn nor at rest. Settings only owed to the next start hold nothing.
func TestABookedSettingsSwitchHoldsWhatArrivesWhileItCanGo(t *testing.T) {
	q := open(t)
	held := func(now int64) bool {
		t.Helper()
		h, err := RestartHeld(q, "a", now)
		if err != nil {
			t.Fatal(err)
		}
		return h
	}
	run := func(query sqltext.SQL) {
		t.Helper()
		if _, err := q.Exec(string(query)); err != nil {
			t.Fatal(err)
		}
	}
	run(`INSERT INTO agent_state(agent,state,updated) VALUES('a','RUNNING',1)`)
	if err := SetSettingsOwed(q, "a", []string{"model"}, Now()); err != nil {
		t.Fatal(err)
	}
	if held(Now()) {
		t.Fatal("settings owed until a fresh start hold nothing")
	}
	run(`INSERT INTO session_ends(agent,id,rev,step,step_at,deadline,why,asked_by,next) VALUES('a','end',1,'waiting_turn',1,0,'settings','p1','fresh')`)
	if !held(Now() + 10*NoteWaitStaleS) {
		t.Fatal("a long turn let messages through")
	}
	if under, _ := HasSessionEnd(q, "a"); under {
		t.Fatal("a switch only booked counts as an end under way")
	}
	run(`UPDATE session_ends SET deadline=-1`)
	if held(Now()) {
		t.Fatal("a switch given up still holds")
	}
	run(`UPDATE session_ends SET deadline=0`)
	run(`UPDATE agent_state SET state='STALLED'`)
	if held(Now()) {
		t.Fatal("a stalled agent's switch holds")
	}
}

const fresh = false // not a resumed conversation

func TestARestartHoldsUntilTheEndIsSettled(t *testing.T) {
	q := open(t)
	if _, err := q.Exec(`INSERT INTO session_ends(agent,id,rev,step,step_at,deadline,why,asked_by,next) VALUES('a','end',1,'starting',1,0,'restart','p1','resume')`); err != nil {
		t.Fatal(err)
	}
	if h, _ := RestartHeld(q, "a", Now()); !h {
		t.Fatal("a session ending for a restart held nothing")
	}
	if h, _ := RestartHeld(q, "a", Now()+NoteWaitStaleS+5); !h {
		t.Fatal("an unsettled restart stopped holding")
	}
	if _, err := q.Exec("DELETE FROM session_ends WHERE agent='a'"); err != nil {
		t.Fatal(err)
	}
	if h, _ := RestartHeld(q, "a", Now()+1); h {
		t.Fatal("held after the new session started")
	}
}

// A closed agent's move only names the account its next wake starts it on: nothing is held for it.
func TestAnOwedMoveIsNoEndUnderWay(t *testing.T) {
	q := open(t)
	if _, err := q.Exec(`INSERT INTO session_ends(agent,id,rev,step,step_at,deadline,why,asked_by,next,next_account) VALUES('a','end',1,'starting',1,0,'forced','p1','fresh','beta')`); err != nil {
		t.Fatal(err)
	}
	if held, err := RestartHeld(q, "a", Now()); err != nil || held {
		t.Fatalf("held %v %v", held, err)
	}
	if _, err := q.Exec(`UPDATE session_ends SET start='{}'`); err != nil {
		t.Fatal(err)
	}
	if held, err := RestartHeld(q, "a", Now()); err != nil || !held {
		t.Fatalf("a restart owed with the move holds: %v %v", held, err)
	}
}

func TestACacheExpiredStartIsDatedJustBeforeTheMessageThatWokeIt(t *testing.T) {
	q := open(t)
	now := Now()
	request := func(target, state string, ts int64) {
		t.Helper()
		if _, err := q.Exec("INSERT INTO board_requests(ts, requester, target, body, state) VALUES(?, 'human', ?, 'x', ?)", ts, target, state); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := q.Exec(string("INSERT INTO "+storetest.TranscriptEvents(t, q.(*sql.DB))+"(agent, seq, at, kind, body) VALUES('a', 1, ?, 'text', '{}')"), now-5000); err != nil {
		t.Fatal(err)
	}
	request("a", "done", now-6000) // answered before the last transcript line
	request("a", "queued", now-30)
	request("a", "queued", now-10)
	request("a", "withdrawn", now-40)
	request("b", "queued", now-50)
	startedAt := func(agent, cause string) int64 {
		t.Helper()
		id, err := NoteSessionStart(q, agent, cause, fresh, "s-"+cause, "", "", "", "", "")
		if err != nil {
			t.Fatal(err)
		}
		var ts int64
		if err := q.QueryRow("SELECT ts FROM session_starts WHERE id = ?", id).Scan(&ts); err != nil {
			t.Fatal(err)
		}
		return ts
	}
	if got := startedAt("a", "cache_expired"); got != now-31 {
		t.Fatalf("dated %d, want one second before the first message since its last line (%d)", got, now-31)
	}
	if got := startedAt("a", "context_full"); got < now {
		t.Fatalf("another cause keeps its own time: %d", got)
	}
	if got := startedAt("c", "cache_expired"); got < now {
		t.Fatalf("no message waited: dated now, got %d", got)
	}
}

func TestACacheExpiredStartIsNeverDatedPastTheWindowItsSessionBindsIn(t *testing.T) {
	q := open(t)
	now := Now()
	if _, err := q.Exec("INSERT INTO board_requests(ts, requester, target, body, state) VALUES(?, 'human', 'a', 'x', 'queued')", now-7200); err != nil {
		t.Fatal(err)
	}
	id, err := NoteSessionStart(q, "a", "cache_expired", fresh, "s", "", "", "", "", "")
	if err != nil {
		t.Fatal(err)
	}
	var ts int64
	if err := q.QueryRow("SELECT ts FROM session_starts WHERE id = ?", id).Scan(&ts); err != nil {
		t.Fatal(err)
	}
	if ts < now-cacheExpiredDatingS || ts > now {
		t.Fatalf("dated %d seconds back", now-ts)
	}
}
