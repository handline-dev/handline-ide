package taskwrites

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// reportEnv is a database with the agents w (who works the tasks), boss (who opens them), mgr, lead (w's lead) and lead/auditor, and a
// caller of any method as any of them.
func reportEnv(t *testing.T, rows ...sqltext.SQL) (*sql.DB, *fakeTeller, func(agent, method, rid, params string) map[string]any) {
	t.Helper()
	return reportEnvIn(t, t.TempDir(), rows...)
}

// reportEnvIn is reportEnv with the daemon's home at home: lead/auditor is in lead's workspace, boss and mgr lead
// their own.
func reportEnvIn(t *testing.T, home string, rows ...sqltext.SQL) (*sql.DB, *fakeTeller, func(agent, method, rid, params string) map[string]any) {
	t.Helper()
	sdb, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { sdb.Close() })
	teamtest.Seed(t, home, "w", "boss", "mgr", "lead", "lead/auditor")
	homes.Store(sdb, home)
	for _, q := range rows {
		if _, err := exq(sdb, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	f := &fakeTeller{db: sdb}
	return sdb, f, func(agent, method, rid, params string) map[string]any {
		s := rpc.NewServer(auth{as(t, home, agent)}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = sdb
		s.Names = teamtest.DB(t, home)
		Register(s, home, f, nil, nil)
		return call(t, s, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":%q,"params":{"request_id":%q%s}}`, method, rid, params))[0]
	}
}

func said(t *testing.T, r map[string]any) string {
	t.Helper()
	if r["error"] != nil {
		t.Fatalf("refused: %v", r["error"])
	}
	return r["result"].(map[string]any)["said"].(string)
}

func taskState(t *testing.T, sdb *sql.DB, tid int64) string {
	t.Helper()
	tx, err := sdb.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	row, err := getTask(tx, tid)
	if err != nil {
		t.Fatal(err)
	}
	st, err := state(tx, row)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

// A done closes the task, whoever it answers to and whatever lead its owner has: nothing waits on an accept.
func TestDoneClosesAtOnce(t *testing.T) {
	t.Parallel()
	sdb, f, run := reportEnv(t,
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, reporter) VALUES(1, 'own', 'w', 'w', 1, NULL), (2, 'f', 'w', 'boss', 1, NULL), "+
			"(3, 'rep', 'w', 'boss', 1, 'w'), (4, 'asked by boss, w has a lead', 'w', 'boss', 1, NULL)",
	)
	said(t, run("w", "task.done", "a", `,"task":1,"evidence":"x"`))
	said(t, run("human", "task.done", "b", `,"task":2,"evidence":"x"`))
	said(t, run("w", "task.done", "c", `,"task":3,"evidence":"x"`))
	if got := said(t, run("w", "task.done", "d", `,"task":4,"evidence":"built"`)); got != "task T4 done (built)" {
		t.Fatal(got)
	}
	for tid := int64(1); tid <= 4; tid++ {
		if st := taskState(t, sdb, tid); st != "done" {
			t.Fatalf("T%d is %s", tid, st)
		}
	}
	if len(f.done) != 4 {
		t.Fatalf("%v", f.done)
	}
}

// A done reaches the one who asked for it as a notice that waits for its next delivery; one that failed is told at once.
func TestADoneWaitsAsANoticeForItsAskerAndAFailureIsToldAtOnce(t *testing.T) {
	t.Parallel()
	sdb, _, run := reportEnv(t, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'ok', 'w', 'boss', 1), (2, 'bad', 'w', 'boss', 1)")
	said(t, run("w", "task.done", "a", `,"task":1,"evidence":"built"`))
	said(t, run("w", "task.done", "b", `,"task":2,"evidence":"FAIL: it does not build"`))
	for body, want := range map[string]string{"T1 done by%": "1 landed", "T2 done by%": "0 queued"} {
		var notice int
		var st string
		if err := qrow(sdb, "SELECT COALESCE(notice, 0), state FROM requests WHERE target = 'boss' AND body LIKE ?", body).Scan(&notice, &st); err != nil {
			t.Fatalf("%s: %v", body, err)
		}
		if got := fmt.Sprintf("%d %s", notice, st); got != want {
			t.Fatalf("%s: %s, want %s", body, got, want)
		}
	}
}
