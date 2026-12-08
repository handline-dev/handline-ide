package compose

import (
	"os"
	"testing"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/team/teamtest"
)

// Whether an agent is busy is one answer: the view, the tick's restart check, the lifecycle's session and the reconciler's probe all
// read the one state, for a session file in each status with and without the hooks' word on the turn.
func TestBusyIsAnsweredTheSameEverywhere(t *testing.T) {
	p, _, wt := termTickRig(t)
	bob := teamtest.Key(t, p.home, "bob")
	for _, c := range []struct {
		status, hook string
		want         verdict.State
	}{
		{"idle", "", verdict.Idle},
		{"busy", "", verdict.Working},
		{"waiting", "", verdict.Dialog},
		{"busy", "UserPromptSubmit", verdict.Working},
		{"busy", "Stop", verdict.Idle},
		{"idle", "UserPromptSubmit", verdict.Working},
	} {
		writeSession(t, p, "a1", os.Getpid(), `{"cwd":"`+wt+`","sessionId":"s1","status":"`+c.status+`"}`)
		p.turns = &turns.Tracker{}
		if c.hook != "" {
			p.turns.Hook(bob, c.hook, map[string]any{}, 100)
		}
		st := p.agentState(bob)
		if st != c.want {
			t.Fatalf("%s/%s: %v, want %v", c.status, c.hook, st, c.want)
		}
		rows, host := rowSessions{p, true}, tickHost{p: p, terminals: true}
		if rows.Busy(bob) != st.Busy() || host.SessionIdle(bob) != st.Typeable() || (termRun{p}).State(bob) != st ||
			(reconcileTerm{p: p, on: true}).IdleNow("%1") != st.Typeable() {
			t.Fatalf("%s/%s: the readers disagree with %v", c.status, c.hook, st)
		}
	}
}

// A turn the hooks hold open on a terminal that is gone is no session: its process went without its end being seen.
func TestAWorkingTurnWithNoSessionIsClosed(t *testing.T) {
	p, ft, _ := termTickRig(t)
	bob := teamtest.Key(t, p.home, "bob")
	p.turns = &turns.Tracker{}
	p.turns.Hook(bob, "UserPromptSubmit", map[string]any{}, 100)
	delete(ft.live, "%1")
	if st := p.agentState(bob); st != verdict.Closed {
		t.Fatalf("%v", st)
	}
}
