package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/scheduler/session"
)

func TestSweepRejectsAChangedTerminalOrHookDuringObservation(t *testing.T) {
	for _, change := range []string{"terminal", "hook"} {
		for _, deadTerminal := range []bool{true, false} {
			t.Run(change+map[bool]string{true: "-terminal", false: "-session"}[deadTerminal], func(t *testing.T) {
				r, _ := newRec(t, nil)
				if err := sessionstate.Terminal(r.Q, "a", "old", "/wt"); err != nil {
					t.Fatal(err)
				}
				r.Ports.Observe = func([]string, map[string]string) map[string]session.Observed {
					if change == "terminal" {
						if err := sessionstate.Terminal(r.Q, "a", "new", "/wt"); err != nil {
							t.Fatal(err)
						}
					} else {
						if _, err := db.AddEvent(r.Q, "a", "SessionStart"); err != nil {
							t.Fatal(err)
						}
					}
					return map[string]session.Observed{"a": {TerminalAlive: ptr(!deadTerminal), SessionSeen: true}}
				}
				var actions []string
				if err := r.Sweep(&actions); err != nil {
					t.Fatal(err)
				}
				row, _ := db.GetAgentState(r.Q, "a")
				if row.Closed() || row.Terminal.String == "" || len(actions) != 0 {
					t.Fatalf("row=%+v actions=%v", row, actions)
				}
			})
		}
	}
}

type activityDuringProbe struct {
	reconTerm
	onProbe func()
}

func (p activityDuringProbe) ScreenBlocker(string) *term.Blocker { p.onProbe(); return nil }

func TestIdleProbeRechecksActivityBeforeEndingTurn(t *testing.T) {
	r, _ := newRec(t, nil)
	if err := sessionstate.Terminal(r.Q, "a", "pane", "/wt"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Set(r.Q, "a", "RUNNING", 0, "working"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Q.Exec("INSERT INTO events(ts,agent,kind) VALUES(1,'a','UserPromptSubmit')"); err != nil {
		t.Fatal(err)
	}
	r.Ports.Term = activityDuringProbe{reconTerm: reconTerm{idle: true}, onProbe: func() {
		if _, err := r.Q.Exec("INSERT INTO events(ts,agent,kind) VALUES(5000,'a','task_note')"); err != nil {
			t.Fatal(err)
		}
	}}
	row, _ := db.GetAgentState(r.Q, "a")
	var actions []string
	if err := r.unstickRunning("a", row, &actions); err != nil {
		t.Fatal(err)
	}
	row, _ = db.GetAgentState(r.Q, "a")
	if row.State != "RUNNING" || len(actions) != 0 {
		t.Fatalf("row=%+v actions=%v", row, actions)
	}
}
