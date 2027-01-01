package compose

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/scheduler/tick"
)

// handoffSeen is the tick's handoff port that keeps the trigger it was asked to hand off for.
type handoffSeen struct {
	tick.Handoff
	got tick.Trigger
}

func (h *handoffSeen) PerformHandoff(_ db.Q, _ string, trig tick.Trigger, _ string) bool {
	h.got = trig
	return true
}

func TestARefusedTurnsRecordedLimitPicksTheUsageHandoff(t *testing.T) {
	for details, kind := range map[string]string{"You've hit your weekly limit.": "usage_7d", "": "usage"} {
		t.Run(kind, func(t *testing.T) {
			p, _, wt := termTickRig(t)
			bob := teamtest.Key(t, p.home, "bob")
			writeSession(t, p, "a1", os.Getpid(), `{"cwd":"`+wt+`","sessionId":"s1","status":"idle"}`)
			if err := sessiontest.Set(p.db, bob, states.Running, 0, ""); err != nil {
				t.Fatal(err)
			}
			raw := map[string]any{"hook_event_name": "StopFailure", "session_id": "s1", "error": "rate_limit", "error_details": details}
			if err := hooks.Apply(p.db, p.home, bob, "StopFailure", raw, "refused", time.Now().Unix()); err != nil {
				t.Fatal(err)
			}
			tk := p.Tick(cfgOf(p), TickConfig{Terminals: true}).Tick
			seen := &handoffSeen{Handoff: tk.Handoff}
			tk.Handoff = seen
			var actions []string
			tk.Supervise(bob, time.Now().Unix(), &actions)
			want := details
			if want == "" {
				want = "rate_limit"
			}
			if seen.got.Kind != kind || !strings.Contains(seen.got.Reason, want+" (read from payload.error)") {
				t.Fatalf("trigger %+v, actions %v", seen.got, actions)
			}
		})
	}
}
