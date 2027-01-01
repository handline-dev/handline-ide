package daemon

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/runner"
)

func TestRunningListKeepsTheRunnersListenAddresses(t *testing.T) {
	d := start(t, fakeAuth{}, "")
	if _, err := d.db.Exec("INSERT INTO devices(id,person,name,token_hash,created) VALUES('dev_n1','p1','box','h1',1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec("INSERT INTO nodes(id,joined_at,device) VALUES('n1',1,'dev_n1')"); err != nil {
		t.Fatal(err)
	}
	var beat runner.Beat
	if err := json.Unmarshal([]byte(`{"running":[{"id":"7.1","kind":"server","name":"serve","ports":[8080],"listeners":[{"address":"::1","port":8080}],"since":1,"state":"in_use"},{"id":"8.1","kind":"server","name":"old","ports":[9000],"since":1,"state":"in_use"},{"id":"9.1","kind":"app","name":"empty","listeners":[],"since":1,"state":"in_use"}]}`), &beat); err != nil {
		t.Fatal(err)
	}
	d.nodes.Hear("n1", beat, time.Now())
	out, err := d.runningList(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	things := out.(map[string]any)["things"].([]any)
	got := map[string]map[string]any{}
	for _, value := range things {
		thing := value.(map[string]any)
		got[thing["id"].(string)] = thing
	}
	row := got["n1/7.1"]
	if row == nil || row["node"] != "n1" {
		t.Fatalf("remote row: %v", row)
	}
	listeners, ok := row["listeners"].([]housekeeping.Listener)
	if !ok || len(listeners) != 1 || listeners[0] != (housekeeping.Listener{Address: "::1", Port: 8080}) {
		t.Fatalf("listeners: %v", row["listeners"])
	}
	old := got["n1/8.1"]
	if old == nil {
		t.Fatal("old runner's row was lost")
	}
	if _, ok := old["listeners"]; ok {
		t.Fatalf("old runner reported invented addresses: %v", old)
	}
	empty := got["n1/9.1"]
	if empty == nil {
		t.Fatal("known-empty row was lost")
	}
	if listeners, ok := empty["listeners"].([]housekeeping.Listener); !ok || len(listeners) != 0 {
		t.Fatalf("known-empty listeners: %v", empty["listeners"])
	}
}
