package nodes

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestRunnerLeftoversAreRecordedOncePerNodeAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db.sqlite")
	q, err := storetest.OpenAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	due := housekeeping.Row{ID: "123.456", Agent: "a1", Name: "server", Folder: "/work", Memory: 123, Since: 456,
		State: housekeeping.RunningLeft, StopsAt: now.Unix()}
	rows := []housekeeping.Row{due,
		{ID: "later", State: housekeeping.RunningLeft, StopsAt: now.Unix() + 1},
		{ID: "unknown", State: housekeeping.RunningLeft},
		{ID: "asked", State: housekeeping.RunningAsked, StopsAt: now.Unix()},
		{ID: "tab", State: housekeeping.RunningTab, StopsAt: now.Unix()},
		{ID: "in-use", State: housekeeping.RunningInUse, StopsAt: now.Unix()}}
	for _, node := range []string{"first", "first", "second", "first"} {
		if err := recordRunnerLeftovers(q, node, rows, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.DeleteEventNoise(q, now.Unix()-14*24*3600, 100); err != nil {
		t.Fatal(err)
	}
	if err := q.Close(); err != nil {
		t.Fatal(err)
	}
	q, err = storetest.OpenAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if err := recordRunnerLeftovers(q, "first", rows, now); err != nil {
		t.Fatal(err)
	}
	newStart := due
	newStart.ID = "123.457"
	if err := recordRunnerLeftovers(q, "first", []housekeeping.Row{newStart}, now); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := q.QueryRow("SELECT count(*) FROM events WHERE kind = 'orphan_would_stop'").Scan(&count); err != nil || count != 3 {
		t.Fatalf("events=%d error=%v", count, err)
	}
	var node, name, folder string
	var memory, since int64
	err = q.QueryRow("SELECT json_extract(payload, '$.node'), json_extract(payload, '$.name'), json_extract(payload, '$.folder'), "+
		"json_extract(payload, '$.memory'), json_extract(payload, '$.since') FROM events WHERE dedup_key = ?", "runner-orphan:first/123.456").
		Scan(&node, &name, &folder, &memory, &since)
	if err != nil || node != "first" || name != due.Name || folder != due.Folder || memory != due.Memory || since != due.Since {
		t.Fatalf("recorded node=%q name=%q folder=%q memory=%d since=%d error=%v", node, name, folder, memory, since, err)
	}
	if _, err := db.DeleteEventNoise(q, now.Unix()+1, 100); err != nil {
		t.Fatal(err)
	}
	if err := recordRunnerLeftovers(q, "first", []housekeeping.Row{due}, now); err != nil {
		t.Fatal(err)
	}
	if err := q.QueryRow("SELECT count(*) FROM events WHERE kind = 'orphan_would_stop'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("events after expiry=%d error=%v", count, err)
	}
	if _, err := db.DeleteEventNoise(q, now.Unix()+1, 100); err != nil {
		t.Fatal(err)
	}
	if err := q.QueryRow("SELECT count(*) FROM events WHERE kind = 'orphan_would_stop'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("sole old event was retained: count=%d error=%v", count, err)
	}
}

func TestHeartbeatRecordsAndLogsRunnerLeftovers(t *testing.T) {
	r := registry(t)
	now := time.Unix(1_000_020, 0)
	r.SetClock(func() time.Time { return now })
	link := &rpc.Conn{}
	r.links["n1"] = link
	var logs []string
	r.Log = func(format string, args ...any) { logs = append(logs, fmt.Sprintf(format, args...)) }
	row := housekeeping.Row{ID: "123.456", Agent: "a1", Name: "server", State: housekeeping.RunningLeft, StopsAt: now.Unix()}
	beat := map[string]any{"running": []housekeeping.Row{row}}
	for range 2 {
		if _, err := r.heartbeat(link, beat); err != nil {
			t.Fatal(err)
		}
	}
	link = &rpc.Conn{}
	r.links["n1"] = link
	if _, err := r.heartbeat(link, beat); err != nil {
		t.Fatal(err)
	}
	row.State = housekeeping.RunningAsked
	if _, err := r.heartbeat(link, map[string]any{"running": []housekeeping.Row{row}}); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := r.DB.QueryRow("SELECT count(*) FROM events WHERE kind = 'orphan_would_stop'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("events=%d error=%v", count, err)
	}
	var changes, kept int
	for _, line := range logs {
		if strings.Contains(line, "n1 running: 1 total, 1 left over") {
			changes++
		}
		if strings.Contains(line, "n1 running: 1 total, 0 left over") {
			kept++
		}
	}
	if changes != 1 || kept != 1 {
		t.Fatalf("count-change logs=%d kept=%d, logs=%v", changes, kept, logs)
	}
}
