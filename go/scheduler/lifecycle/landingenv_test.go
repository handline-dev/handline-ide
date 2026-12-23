package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/data/team"
)

const noForce = false

func TestOnlyALandByAgentsSessionIsMarkedLanding(t *testing.T) {
	r := newLaunchRig(t)
	for _, c := range []struct {
		landBy string
		want   string
	}{{"ann", "1"}, {"bob, ann", "1"}, {"bob", ""}, {"", ""}} {
		r.l.Ports.Held = func(string) team.Held { return team.Held{LandBy: c.landBy} }
		_, env, err := r.build("ann", nil, noForce, "main")
		if err != nil {
			t.Fatalf("land_by %q: %v", c.landBy, err)
		}
		if env[LandingEnv] != c.want {
			t.Errorf("land_by %q: %s is %q, want %q", c.landBy, LandingEnv, env[LandingEnv], c.want)
		}
	}
}
