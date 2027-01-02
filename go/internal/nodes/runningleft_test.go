package nodes

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestHeartbeatLogsAChangeOfRunnerCounts(t *testing.T) {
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
