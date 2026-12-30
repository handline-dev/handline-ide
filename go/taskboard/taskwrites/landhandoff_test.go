package taskwrites

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestLandHandoffNamesTheCheckOnlyForAHandoffToTheLander(t *testing.T) {
	e := newScreenEnv(t)
	e.task(8)
	e.rule(team.RuleLandBy, e.lander)
	named := func(by, to string) any {
		t.Helper()
		s := rpc.NewServer(auth{by}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB, s.Names = e.d, teamtest.DB(t, e.home)
		Register(s, e.home, e.tell, nil, nil)
		r := call(t, s, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":"land.handoff","params":{"agent":%q,"task":8,"to":%q}}`, by, to))[0]
		if got := errText(r); got != "" {
			t.Fatal(got)
		}
		res, _ := r["result"].(map[string]any)
		return res["command"]
	}
	if got := named(e.worker, e.lander); got != "" {
		t.Errorf("no rule: %q", got)
	}
	e.rule(team.RuleHandoffCheck, "tools/handoff-check.sh")
	if got := named(e.worker, e.lander); got != "tools/handoff-check.sh" {
		t.Errorf("to the lander: %q", got)
	}
	for _, name := range []string{"lander", "gp/lander"} {
		if got := named(e.worker, name); got != "tools/handoff-check.sh" {
			t.Errorf("to %s: %q", name, got)
		}
	}
	if got := named(e.worker, "gp"); got != "" {
		t.Errorf("to another agent: %q", got)
	}
	if got := named(e.lander, e.lander); got != "" {
		t.Errorf("by the lander: %q", got)
	}
}
