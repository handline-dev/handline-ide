package access

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// A workspace's always list keeps an entry once, sandbox.always gives it, and sandbox.always_remove takes it off and says so on the
// agents topic, asking again for it from then on.
func TestAWorkspacesSandboxAlwaysListIsReadAndRemoved(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	teamtest.Set(t, home, "a", "vendor", "claude")
	srv := rpc.NewServer(founder{}, "x", store.LatestVersion(), "local", func(string, ...any) {})
	srv.DB = teamtest.DB(t, home)
	srv.Names = srv.DB
	var events []string
	Register(srv, home, func(topic, typ string, data map[string]any) error { events = append(events, typ); return nil }, nil)
	ws, err := WorkspaceOf(srv.DB, teamtest.Key(t, home, "a"))
	if err != nil || ws == "" {
		t.Fatalf("%q %v", ws, err)
	}
	for i := 0; i < 2; i++ {
		if added, err := AddSandboxAlways(home, ws, "host", "pypi.org", time.Unix(1000, 0)); err != nil || added != (i == 0) {
			t.Fatalf("keep %d: %v %v", i, added, err)
		}
	}
	got := call(t, srv, [2]string{"sandbox.always", `{"workspace":"` + ws + `"}`},
		[2]string{"sandbox.always_remove", `{"workspace":"` + ws + `","kind":"host","value":"pypi.org","request_id":"s1"}`},
		[2]string{"sandbox.always_remove", `{"workspace":"` + ws + `","kind":"host","value":"pypi.org","request_id":"s2"}`},
		[2]string{"sandbox.always", `{"workspace":"nowhere"}`})
	if es := got[0]["result"].(map[string]any)["entries"].([]any); len(es) != 1 || es[0].(map[string]any)["value"] != "pypi.org" {
		t.Fatalf("list: %v", got[0])
	}
	if got[1]["result"].(map[string]any)["removed"] != true || got[2]["result"].(map[string]any)["removed"] != false {
		t.Fatalf("%v %v", got[1], got[2])
	}
	if got[3]["error"] == nil {
		t.Fatalf("an unknown workspace was read: %v", got[3])
	}
	if es, _ := SandboxAlways(home, ws); len(es) != 0 {
		t.Fatalf("still on the list: %v", es)
	}
	if len(events) != 1 || events[0] != "sandbox.always_changed" {
		t.Fatalf("events %v", events)
	}
}
