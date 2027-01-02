package daemon

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/scheduler/procload"
)

func TestStoppedOrphanIsRecorded(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	d := &Daemon{db: q, cfg: Config{Log: func(string, ...any) {}}}
	d.recordStoppedOrphan(housekeeping.Thing{Agent: "a1", Procs: []procload.Proc{{PID: 123, RSS: 1024, Cmd: "worker"}}})
	var kind, agent, command string
	var pid, memory int
	err = q.QueryRow("SELECT kind, agent, json_extract(payload, '$.pid'), json_extract(payload, '$.memory'), "+
		"json_extract(payload, '$.command') FROM events WHERE kind = 'orphan_stopped'").Scan(&kind, &agent, &pid, &memory, &command)
	if err != nil || kind != "orphan_stopped" || agent != "a1" || pid != 123 || memory != 1024 || command != "worker" {
		t.Fatalf("kind=%q agent=%q pid=%d memory=%d command=%q error=%v", kind, agent, pid, memory, command, err)
	}
}
