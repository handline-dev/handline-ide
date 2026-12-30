package taskwrites

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/team"
)

func TestLandHandoffNamesTheCheckOnlyForAHandoffToTheLander(t *testing.T) {
	e := newScreenEnv(t)
	e.task(8)
	e.rule(team.RuleLandBy, e.lander)
	named := func(by, to string) any {
		t.Helper()
		r := e.as(by, "land.handoff", fmt.Sprintf(`"agent":%q,"task":8,"to":%q,`, by, to))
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
	if got := named(e.worker, "gp"); got != "" {
		t.Errorf("to another agent: %q", got)
	}
	if got := named(e.lander, e.lander); got != "" {
		t.Errorf("by the lander: %q", got)
	}
}
