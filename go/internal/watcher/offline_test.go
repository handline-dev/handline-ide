package watcher

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
)

func TestOfflineNoticeSurvivesRestartAndRetriesFailedEmit(t *testing.T) {
	database, log := rig(t)
	active := true
	item := offlineTestItem()
	env := &reads.Env{DB: database, Home: t.TempDir(), OfflineDevices: func(_ *sql.DB, person string) ([]map[string]any, error) {
		if person != "p1" || !active {
			return nil, nil
		}
		copy := make(map[string]any, len(item))
		for key, value := range item {
			copy[key] = value
		}
		return []map[string]any{copy}, nil
	}}
	watch := &ForYou{Reads: env}
	if err := watch.Scan(database, log.Append); err != nil || !watch.Pending() {
		t.Fatalf("first scan: pending=%v err=%v", watch.Pending(), err)
	}
	fail := func(stream.Entry) (*stream.Event, error) { return nil, errors.New("send failed") }
	if err := watch.Scan(database, fail); err == nil || !watch.Pending() {
		t.Fatalf("failed emit: pending=%v err=%v", watch.Pending(), err)
	}
	if err := watch.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	got := noticesTold(t, log, 0)
	if len(got) != 1 || got[0] != "for_you.opened offline_device:node@100 Laptop is offline / Offline for 1h · 1 task waits" {
		t.Fatalf("notices: %q", got)
	}
	// A restarted main computer hides the row until its offline grace ends.
	active = false
	restarted := &ForYou{Reads: env, OfflineKnown: func(string) bool { return active }}
	if err := restarted.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	active = true
	if err := restarted.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	if got := noticesTold(t, log, 0); len(got) != 2 || got[1] != "for_you.changed" {
		t.Fatalf("restart repeated notice: %q", got)
	}
	active = false
	if err := restarted.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	active = true
	if err := restarted.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	got = noticesTold(t, log, 0)
	if len(got) != 4 || got[3] != "for_you.opened" {
		t.Fatalf("same spell returned: %q", got)
	}
	active = false
	if err := restarted.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	item["id"] = "node@200"
	active = true
	if err := restarted.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	got = noticesTold(t, log, 0)
	if len(got) != 6 || got[5] != "for_you.opened offline_device:node@200 Laptop is offline / Offline for 1h · 1 task waits" {
		t.Fatalf("new spell: %q", got)
	}
}

func TestOfflineLaterStaysDeferredAcrossRestart(t *testing.T) {
	database, log := rig(t)
	active := true
	item := offlineTestItem()
	env := &reads.Env{DB: database, Home: t.TempDir(), OfflineDevices: func(_ *sql.DB, person string) ([]map[string]any, error) {
		if person != "p1" || !active {
			return nil, nil
		}
		return []map[string]any{maps.Clone(item)}, nil
	}}
	watch := &ForYou{Reads: env}
	if err := watch.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	if err := watch.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	exec(t, database, `INSERT INTO prefs(person, nav, updated_at) VALUES('p1', '{"later":{"offline_device:node@100":{"at":"2099-01-01T00:00:00Z","until":"2099-01-02T00:00:00Z"}}}', 0)`)
	active = false
	restarted := &ForYou{Reads: env, OfflineKnown: func(string) bool { return active }}
	if err := restarted.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	active = true
	if err := restarted.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	if got := noticesTold(t, log, 0); len(got) != 2 || got[1] != "for_you.closed withdraw offline_device:node@100" {
		t.Fatalf("deferred item reopened: %q", got)
	}
	exec(t, database, `UPDATE prefs SET nav = '{}' WHERE person = 'p1'`)
	if err := restarted.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	if got := noticesTold(t, log, 0); len(got) != 3 || got[2] != "for_you.opened" {
		t.Fatalf("return from later: %q", got)
	}
}

func TestOfflineNoticeIsMarkedForEachPerson(t *testing.T) {
	database, log := rig(t)
	exec(t, database, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Member', 'member', 0)")
	item := offlineTestItem()
	env := &reads.Env{DB: database, Home: t.TempDir(), OfflineDevices: func(_ *sql.DB, person string) ([]map[string]any, error) {
		if person != "p1" && person != "p2" {
			return nil, nil
		}
		return []map[string]any{maps.Clone(item)}, nil
	}}
	watch := &ForYou{Reads: env}
	if err := watch.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	if err := watch.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	for _, person := range []string{"p1", "p2"} {
		mark, found, err := db.Meta(database, "offline_told:"+person+":node")
		if err != nil || !found || mark != "100" {
			t.Fatalf("%s mark %q %v %v", person, mark, found, err)
		}
	}
}

func TestOfflineNoticeWaitsForTheRestartGraceBeforeClosing(t *testing.T) {
	database, log := rig(t)
	active, known := true, true
	item := offlineTestItem()
	env := &reads.Env{DB: database, Home: t.TempDir(), OfflineDevices: func(_ *sql.DB, person string) ([]map[string]any, error) {
		if person == "p1" && active {
			return []map[string]any{maps.Clone(item)}, nil
		}
		return nil, nil
	}}
	watch := &ForYou{Reads: env}
	if err := watch.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	if err := watch.Scan(database, log.Append); err != nil {
		t.Fatal(err)
	}
	active, known = false, false
	restarted := &ForYou{Reads: env, OfflineKnown: func(string) bool { return known }}
	now := time.Now()
	loop := &Watcher{DB: database, Emit: log.Append, Detectors: []Detector{restarted}, Now: func() time.Time { return now },
		Log: func(format string, args ...any) { t.Errorf(format, args...) }}
	ctx := context.Background()
	conn, err := database.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	const all, changed = true, false
	loop.scanMoved(ctx, conn, all)
	if !restarted.Pending() {
		t.Fatal("the deferred comparison will not be tried again")
	}
	if got := noticesTold(t, log, 0); len(got) != 1 {
		t.Fatalf("a notice was withdrawn before the machine could be heard: %q", got)
	}
	now = now.Add(2 * time.Second)
	loop.scanMoved(ctx, conn, changed) // consume any table changes from the first scan
	known = true
	now = now.Add(2 * time.Second)
	loop.scanMoved(ctx, conn, changed) // no write or signature change wakes this scan
	if restarted.Pending() {
		t.Fatal("the comparison is still pending after the machine became known")
	}
	if got := noticesTold(t, log, 0); len(got) != 2 || got[1] != "for_you.closed withdraw offline_device:node@100" {
		t.Fatalf("the ended notice was not withdrawn: %q", got)
	}
}

func offlineTestItem() map[string]any {
	return map[string]any{"kind": "offline_device", "id": "node@100", "task": nil, "agent": nil, "title": "Laptop is offline", "need": "decision", "since": "1970-01-01T01:01:40Z", "offline_device": map[string]any{"node": "node", "tasks": []map[string]any{{"task": int64(1), "from": "node"}}}}
}
