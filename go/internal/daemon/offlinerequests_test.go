package daemon

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/internal/watcher"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

func TestOfflineRequestsFollowTimeAndMovability(t *testing.T) {
	q, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	for _, statement := range []sqltext.SQL{
		"INSERT INTO nodes(id, joined_at, last_seen) VALUES('other', 1, 100)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'one', 'a1', 'p1', 1, 'other'), (2, 'two', 'a2', 'p1', 1, 'other')",
	} {
		if _, err := q.Exec(string(statement)); err != nil {
			t.Fatal(err)
		}
	}
	registry := nodes.New(q, t.TempDir())
	registry.Self = "self"
	now := time.Unix(100, 0)
	registry.SetClock(func() time.Time { return now })
	registry.Hear("other", runner.Beat{Version: "v1"}, now)
	allow := true
	target := "self"
	var unavailable *string
	d := &Daemon{db: q, nodes: registry, cfg: Config{Session: func() *sessionrpc.Env {
		return &sessionrpc.Env{TaskPlaces: func(id int64, person string) (taskmove.Places, error) {
			return taskmove.Places{CanMove: allow && id == 1 && person == "p1", Places: []taskmove.Place{{Node: target, UnavailableReason: unavailable}}}, nil
		}}
	}}}
	read := func() []map[string]any {
		t.Helper()
		rows, err := d.offlineDevices(q, "p1")
		if err != nil {
			t.Fatal(err)
		}
		return rows
	}
	now = now.Add(59 * time.Minute)
	if rows := read(); len(rows) != 0 {
		t.Fatalf("early: %v", rows)
	}
	now = now.Add(time.Minute)
	rows := read()
	if len(rows) != 1 || rows[0]["id"] != "other@100" {
		t.Fatalf("offline row: %v", rows)
	}
	device := rows[0]["offline_device"].(map[string]any)
	if tasks := device["tasks"].([]map[string]any); len(tasks) != 1 || tasks[0]["task"] != int64(1) {
		t.Fatalf("movable tasks: %v", tasks)
	}
	allow = false
	if rows := read(); len(rows) != 0 {
		t.Fatalf("no movable task: %v", rows)
	}
	allow = true
	target = "other"
	if rows := read(); len(rows) != 0 {
		t.Fatalf("no destination: %v", rows)
	}
	target = "self"
	reason := "Offline"
	unavailable = &reason
	if rows := read(); len(rows) != 0 {
		t.Fatalf("unavailable destination: %v", rows)
	}
	unavailable = nil
	registry.Hear("other", runner.Beat{Version: "v1"}, now)
	if rows := read(); len(rows) != 0 {
		t.Fatalf("online: %v", rows)
	}
}

func TestOfflineHourWakesWatcherWithoutBoardWrite(t *testing.T) {
	q, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	_, err = q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0)")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	seen := now.Add(-59 * time.Minute).Unix()
	_, err = q.Exec("INSERT INTO nodes(id, joined_at, last_seen) VALUES('other', 1, ?)", seen)
	if err != nil {
		t.Fatal(err)
	}
	_, err = q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'one', 'a1', 'p1', 1, 'other')")
	if err != nil {
		t.Fatal(err)
	}
	registry := nodes.New(q, t.TempDir())
	registry.Self = "self"
	registry.SetClock(func() time.Time { return now })
	registry.Hear("other", runner.Beat{Version: "v1"}, now.Add(-59*time.Minute))
	d := offlineTestDaemon(q, registry)
	log := &stream.Log{DB: q}
	w := &watcher.ForYou{Reads: &reads.Env{DB: q, Home: t.TempDir(), OfflineDevices: d.offlineDevices}}
	if err := w.Scan(q, log.Append); err != nil {
		t.Fatal(err)
	}
	before := d.offlineSignature()
	now = now.Add(time.Minute)
	if after := d.offlineSignature(); before == after || after == "" {
		t.Fatalf("signature: %q -> %q", before, after)
	}
	if err := w.Scan(q, log.Append); err != nil {
		t.Fatal(err)
	}
	mark, found, err := db.Meta(q, "offline_told:p1:other")
	if err != nil || !found || mark != fmt.Sprint(seen) {
		t.Fatalf("notice mark: %q %v %v", mark, found, err)
	}
}

func TestAnAwayMachineChangesTheRequestsSignatureWithoutABoardWrite(t *testing.T) {
	q, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	if _, err := q.Exec("INSERT INTO nodes(id, joined_at, last_seen) VALUES('other', 1, 100)"); err != nil {
		t.Fatal(err)
	}
	now := time.Unix(100, 0)
	registry := nodes.New(q, t.TempDir())
	registry.Self = "self"
	registry.SetClock(func() time.Time { return now })
	registry.Hear("other", runner.Beat{Version: "v1"}, now)
	d := offlineTestDaemon(q, registry)
	before := d.offlineSignature()
	now = now.Add(nodes.OfflineAfter + time.Second)
	if after := d.offlineSignature(); before == after {
		t.Fatalf("signature did not move: %q", after)
	}
}

func TestOfflineRequestsWaitForRestartGraceEvenWhenAlreadyTold(t *testing.T) {
	q, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	now := time.Now()
	seen := now.Add(-time.Hour).Unix()
	_, err = q.Exec("INSERT INTO nodes(id, joined_at, last_seen) VALUES('other', 1, ?)", seen)
	if err != nil {
		t.Fatal(err)
	}
	_, err = q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(1, 'one', 'a1', 'p1', 1, 'other')")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.SetMeta(q, "offline_told:p1:other", fmt.Sprint(seen)); err != nil {
		t.Fatal(err)
	}
	registry := nodes.New(q, t.TempDir())
	registry.Self = "self"
	registry.SetClock(func() time.Time { return now })
	d := offlineTestDaemon(q, registry)
	rows, err := d.offlineDevices(q, "p1")
	if err != nil || len(rows) != 0 || d.offlineSignature() != "" || d.offlineKnown("other") || !d.offlineKnown("removed") {
		t.Fatalf("during grace: %v %v", rows, err)
	}
	now = now.Add(nodes.OfflineAfter + time.Second)
	rows, err = d.offlineDevices(q, "p1")
	if err != nil || len(rows) != 1 || rows[0]["id"] != fmt.Sprintf("other@%d", seen) || d.offlineSignature() == "" || !d.offlineKnown("other") {
		t.Fatalf("after grace: %v %v", rows, err)
	}
	// A device that reconnects during another restart's grace never appears.
	restart := nodes.New(q, t.TempDir())
	restart.Self = "self"
	now = time.Now()
	restart.SetClock(func() time.Time { return now })
	d.nodes = restart
	restart.Hear("other", runner.Beat{Version: "v1"}, now)
	now = now.Add(nodes.OfflineAfter / 2)
	rows, err = d.offlineDevices(q, "p1")
	if err != nil || len(rows) != 0 || !d.offlineKnown("other") {
		t.Fatalf("returned during grace: %v %v", rows, err)
	}
}

func offlineTestDaemon(q *sql.DB, registry *nodes.Registry) *Daemon {
	return &Daemon{db: q, nodes: registry, cfg: Config{Session: func() *sessionrpc.Env {
		return &sessionrpc.Env{TaskPlaces: func(int64, string) (taskmove.Places, error) {
			return taskmove.Places{CanMove: true, Places: []taskmove.Place{{Node: "self"}}}, nil
		}}
	}}}
}

func TestMainHeartbeatKeepsItsOfflineHourFromStartingAtDaemonLaunch(t *testing.T) {
	dir := t.TempDir()
	q, err := store.Open(filepath.Join(dir, "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	if err := keepOwnNode(q, dir); err != nil {
		t.Fatal(err)
	}
	self, err := db.NodeID(dir, q)
	if err != nil {
		t.Fatal(err)
	}
	registry := nodes.New(q, dir)
	registry.Self = self
	d := &Daemon{db: q, nodes: registry, cfg: Config{Home: dir, Log: func(string, ...any) {}}}
	_, err = q.Exec("INSERT INTO nodes(id, joined_at) VALUES('other', 1)")
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-2 * time.Hour).Unix()
	_, err = q.Exec("UPDATE nodes SET last_seen = ? WHERE id = ?", old, self)
	if err != nil {
		t.Fatal(err)
	}
	d.ownNodeBeat(time.Now(), time.Time{})
	var seen int64
	if err := q.QueryRow("SELECT last_seen FROM nodes WHERE id = ?", self).Scan(&seen); err != nil {
		t.Fatal(err)
	}
	if seen <= old {
		t.Fatal("main heartbeat was not updated")
	}
	replacement := nodes.New(q, t.TempDir())
	replacement.Self = "other"
	now := time.Now().Add(nodes.OfflineAfter + time.Second)
	replacement.SetClock(func() time.Time { return now })
	if replacement.OfflineHour(self, seen) {
		t.Fatal("replacement counted the old daemon start as the offline hour")
	}
}
