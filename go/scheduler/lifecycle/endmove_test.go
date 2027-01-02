package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
)

type movedAgents struct{ fakeAgents }

func (movedAgents) CurrentAccount(q db.Q, agent string) string {
	row, _ := db.GetAgentState(q, agent)
	return row.Account.String
}

func TestRecoveryKeepsPendingMoveAndModel(t *testing.T) {
	for _, why := range []string{"context", "usage"} {
		t.Run(why, func(t *testing.T) {
			g, _ := newReserveRig(t)
			g.run.status = "busy"
			if ok, said, err := g.v.ForceMove("a", "beta", "", "human"); err != nil || !ok {
				t.Fatalf("reserve=%v %q: %v", ok, said, err)
			}
			if err := db.SetMeta(g.m.Q, db.MoveModelMeta("a"), "chosen-model"); err != nil {
				t.Fatal(err)
			}
			end, _, err := sessionstate.AskEnd(g.m.Q, sessionstate.End{Agent: "a", ID: "end", Step: "saving_note", StepAt: g.m.now(), Why: why, AskedBy: "daemon", Next: "fresh", Terminal: "t1"}, sessionstate.EndAfterTurn)
			if err != nil {
				t.Fatal(err)
			}
			if err := g.v.ResumeHandoff(*end); err != nil {
				t.Fatal(err)
			}
			pending, err := db.GetSwitch(g.m.Q, "a")
			model, _, modelErr := db.Meta(g.m.Q, db.MoveModelMeta("a"))
			if err != nil || !pending.Pending() || pending.To != "beta" || modelErr != nil || model != "chosen-model" {
				t.Fatalf("pending=%+v model=%q: %v %v", pending, model, err, modelErr)
			}
		})
	}
}

func TestPersonMoveReplacesEveryEndAndItsPendingMove(t *testing.T) {
	for _, step := range []string{"waiting_turn", "stopping_turn", "saving_note", "ending"} {
		for _, call := range []string{"move", "move_now", "refusal"} {
			t.Run(step+"/"+call, func(t *testing.T) {
				g, _ := newReserveRig(t)
				g.l.otherTool = map[string][]string{"beta": {"other"}}
				g.v.E.ApplyEndModel = func(db.Q, string, string, string) ([]sessionstate.EndModelChange, string, error) {
					t.Fatal("model written before the start")
					return nil, "", nil
				}
				if _, err := g.m.Q.Exec(`INSERT INTO session_ends(agent,id,step,step_at,why,asked_by,next) VALUES('a','end',?,1,'context','daemon','fresh')`, step); err != nil {
					t.Fatal(err)
				}
				if err := db.SetSwitch(g.m.Q, db.AccountSwitch{Agent: "a", Cause: "forced", From: "acct", To: "beta", Phase: db.SwitchScheduled, Since: g.m.now()}); err != nil {
					t.Fatal(err)
				}
				if err := db.SetMeta(g.m.Q, db.MoveModelMeta("a"), "kept-model"); err != nil {
					t.Fatal(err)
				}
				var said string
				var err error
				switch call {
				case "move":
					_, said, err = g.v.ForceMove("a", "beta", "other", "p1")
				case "move_now":
					_, said, err = g.v.MoveNow("a", "beta", "other", "p1", func() error { t.Fatal("stopped the turn"); return nil })
				case "refusal":
					said, err = g.v.MoveRefusal("a", "beta", "other")
				}
				if err != nil || call == "refusal" && said != "" || call != "refusal" && said == "" {
					t.Fatalf("result=%q: %v", said, err)
				}
				pending, err := db.GetSwitch(g.m.Q, "a")
				model, _, modelErr := db.Meta(g.m.Q, db.MoveModelMeta("a"))
				if call == "refusal" && (err != nil || !pending.Pending() || pending.To != "beta" || modelErr != nil || model != "kept-model") {
					t.Fatalf("pending=%+v model=%q: %v %v", pending, model, err, modelErr)
				}
				if call != "refusal" {
					end, endErr := sessionstate.CurrentEnd(g.m.Q, "a")
					if err != nil || pending.Pending() || modelErr != nil || model != "" || endErr != nil || end.NextAccount != "beta" || end.NextModel != "other" {
						t.Fatalf("end=%+v pending=%+v model=%q: %v %v %v", end, pending, model, endErr, err, modelErr)
					}
				}
			})
		}
	}
}

func TestKeptMoveRunsAfterTheEndAndClearsIfAlreadyThere(t *testing.T) {
	for _, alreadyThere := range []bool{false, true} {
		t.Run(map[bool]string{false: "move", true: "already there"}[alreadyThere], func(t *testing.T) {
			g, _ := newReserveRig(t)
			g.run.status = "busy"
			if ok, said, err := g.v.ForceMove("a", "beta", "", "human"); err != nil || !ok {
				t.Fatalf("reserve=%v %q: %v", ok, said, err)
			}
			if _, err := g.m.Q.Exec(`INSERT INTO session_ends(agent,id,step,step_at,why,asked_by,next) VALUES('a','end','ending',1,'context','daemon','fresh')`); err != nil {
				t.Fatal(err)
			}
			g.run.status = "idle"
			if runPending(t, g) || pending(t, g) == nil {
				t.Fatal("the end lost the pending move")
			}
			if _, err := g.m.Q.Exec("DELETE FROM session_ends WHERE agent = 'a'"); err != nil {
				t.Fatal(err)
			}
			if alreadyThere {
				if _, err := g.m.Q.Exec("UPDATE agent_state SET account = 'beta' WHERE agent = 'a'"); err != nil {
					t.Fatal(err)
				}
				g.m.Agents = movedAgents{}
			}
			if !runPending(t, g) || pending(t, g) != nil {
				t.Fatal("the pending move was not settled")
			}
			if got := lastPayload(t, g, "move_failed"); got != nil {
				t.Fatalf("move failed: %v", got)
			}
			if alreadyThere && len(g.pane.handles) != 0 {
				t.Fatalf("closed an already moved session: %v", g.pane.handles)
			}
		})
	}
}

func TestRecoveryOfAnOpenStartedSessionKeepsOnlyTheMatchingDecision(t *testing.T) {
	for _, account := range []string{"acct", "beta"} {
		t.Run(account, func(t *testing.T) {
			g := newTermMoveRig(t)
			if err := db.SetAccount(g.m.Q, "a", "acct", ""); err != nil {
				t.Fatal(err)
			}
			end := sessionstate.End{Agent: "a", ID: "end", Step: "starting", StepAt: g.m.now(), Why: "forced", AskedBy: "p1", Next: "fresh", NextAccount: account}
			if inserted, err := sessionstate.InsertEnd(g.m.Q, end); err != nil || !inserted {
				t.Fatalf("insert: %v %v", inserted, err)
			}
			end.Rev = 1
			if err := g.v.ResumeHandoff(end); err != nil {
				t.Fatal(err)
			}
			current, err := sessionstate.CurrentEnd(g.m.Q, "a")
			if err != nil {
				t.Fatal(err)
			}
			if account == "acct" && current != nil {
				t.Fatalf("matching start remains: %+v", current)
			}
			if account == "beta" {
				move, err := db.GetSwitch(g.m.Q, "a")
				if current != nil || err != nil || !move.Pending() || move.To != "beta" || move.From != "acct" {
					t.Fatalf("newer move lost: end=%+v move=%+v %v", current, move, err)
				}
			}
			if len(g.pane.handles) != 0 || len(g.sp.startedIn) != 0 {
				t.Fatalf("recovery acted twice: closed=%v started=%v", g.pane.handles, g.sp.startedIn)
			}
		})
	}
}

func TestStopOfMarkedStartSurvivesARefusedTerminalClose(t *testing.T) {
	g := newTermMoveRig(t)
	g.run.status = ""
	g.pane.refuse = true
	end := sessionstate.End{Agent: "a", ID: "end", Step: "starting", StepAt: g.m.now(), Why: "stop", AskedBy: "p1", Next: "nothing", LaunchRev: 1, Terminal: "t1"}
	if inserted, err := sessionstate.InsertEnd(g.m.Q, end); err != nil || !inserted {
		t.Fatalf("insert: %v %v", inserted, err)
	}
	end.Rev = 1
	if said := g.m.stopStartingEnd("a", end); !strings.Contains(said, "host kept") {
		t.Fatalf("stop: %s", said)
	}
	current, err := sessionstate.CurrentEnd(g.m.Q, "a")
	if err != nil || current == nil || current.Step != "ending" || current.Next != "nothing" || current.LaunchRev == 0 {
		t.Fatalf("stop lost: %+v %v", current, err)
	}
	g.pane.refuse = false
	g.run.status = "idle" // the previously marked launch appeared after the refusal
	if err := g.v.ResumeHandoff(*current); err != nil {
		t.Fatal(err)
	}
	if row := g.row(t); !row.Closed() {
		t.Fatalf("late session still open: %+v", row)
	}
	if current, err := sessionstate.CurrentEnd(g.m.Q, "a"); err != nil || current != nil {
		t.Fatalf("end remains: %+v %v", current, err)
	}
}

type namedSessionStatus string

func (session namedSessionStatus) ReadForAgent(string, string) SessionStatus {
	return SessionStatus{SessionID: string(session)}
}

func TestStopAfterAStartKeepsTheOpenedConversation(t *testing.T) {
	for _, session := range []string{"resumed-session", "fresh-session"} {
		t.Run(session, func(t *testing.T) {
			rig := newTermMoveRig(t)
			rig.m.Status = namedSessionStatus(session)
			if err := sessiontest.Close(rig.m.Q, "a", "old-session"); err != nil {
				t.Fatal(err)
			}
			end, _, err := sessionstate.AskEnd(rig.m.Q, sessionstate.End{Agent: "a", ID: "stop", Step: "starting", Why: "stop", AskedBy: "p1", Next: "nothing"}, sessionstate.EndNow)
			if err != nil || end == nil {
				t.Fatalf("end: %+v %v", end, err)
			}
			if err := sessionstate.Up(rig.m.Q, "a"); err != nil {
				t.Fatal(err)
			}
			if said := rig.m.stopStartingEnd("a", *end); said != "the start was stopped" {
				t.Fatal(said)
			}
			row := rig.row(t)
			if !row.Closed() || row.ResumeSession.String != session {
				t.Fatalf("conversation: %+v", row)
			}
			if current, err := sessionstate.CurrentEnd(rig.m.Q, "a"); err != nil || current != nil {
				t.Fatalf("end: %+v %v", current, err)
			}
		})
	}
}
