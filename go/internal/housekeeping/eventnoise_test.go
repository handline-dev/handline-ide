package housekeeping

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

func TestEventNoiseGoesOldAndKeepsHistoryAndTheNewestOfAnAgent(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	const now = int64(10_000_000)
	old, fresh := now-EventNoiseKeepS-1, now-100
	add := func(agent, kind string, ts int64) {
		t.Helper()
		if _, err := q.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(?, ?, ?, '{}')", ts, agent, kind); err != nil {
			t.Fatal(err)
		}
	}
	add("a", "Stop", old-2)
	add("a", "Stop", old-1) // the newest Stop of a: stays
	add("b", "Stop", old)
	add("b", "Stop", fresh) // recent: stays, and b's old one goes
	add("a", "orphan_would_stop", old)
	add("a", "task_handoff", old)
	add("a", "comment_add", old)
	add("a", "rpc_write", old)
	add("a", "rpc_write", old)
	n := &EventNoise{}
	if err := n.Check(q, now); err != nil {
		t.Fatal(err)
	}
	count := func(kind string) (c int) {
		t.Helper()
		if err := q.QueryRow("SELECT count(*) FROM events WHERE kind = ?", kind).Scan(&c); err != nil {
			t.Fatal(err)
		}
		return c
	}
	for kind, want := range map[string]int{"Stop": 2, "orphan_would_stop": 1, "task_handoff": 1, "comment_add": 1, "rpc_write": 2} {
		if got := count(kind); got != want {
			t.Errorf("%s: %d left, want %d", kind, got, want)
		}
	}
	add("a", "Stop", fresh)
	if err := n.Check(q, now+1); err != nil || count("Stop") != 3 {
		t.Fatalf("a settled board is looked at once an hour: %v", err)
	}
	if err := n.Check(q, now+eventNoiseEveryS); err != nil || count("Stop") != 2 {
		t.Fatalf("the old Stop of a, now not its newest, goes: %d (%v)", count("Stop"), err)
	}
}

func TestEventNoiseKeepsOtherKindsWithARunnerOrphanKey(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if _, err := q.Exec("INSERT INTO events(ts, agent, kind, dedup_key) VALUES(?, ?, ?, ?)", 1, "a", "Stop", "runner-orphan:test"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.DeleteEventNoise(q, 2, 100); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := q.QueryRow("SELECT count(*) FROM events WHERE kind = 'Stop'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("newest Stop was removed: count=%d error=%v", count, err)
	}
}
