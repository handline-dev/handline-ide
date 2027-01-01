package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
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

func TestPersonMoveRefusesEveryEndWithoutChangingItsPendingMove(t *testing.T) {
	for _, step := range []string{"waiting_turn", "stopping_turn", "saving_note", "ending"} {
		for _, call := range []string{"move", "move_now", "refusal"} {
			t.Run(step+"/"+call, func(t *testing.T) {
				g := newTermMoveRig(t)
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
				if err != nil || !strings.Contains(said, "HANDOFF") {
					t.Fatalf("refusal=%q: %v", said, err)
				}
				pending, err := db.GetSwitch(g.m.Q, "a")
				model, _, modelErr := db.Meta(g.m.Q, db.MoveModelMeta("a"))
				if err != nil || !pending.Pending() || pending.To != "beta" || modelErr != nil || model != "kept-model" {
					t.Fatalf("pending=%+v model=%q: %v %v", pending, model, err, modelErr)
				}
				if acted, err := g.v.RunPendingMove("a"); err != nil || acted {
					t.Fatalf("pending move acted=%v: %v", acted, err)
				}
				pending, err = db.GetSwitch(g.m.Q, "a")
				model, _, modelErr = db.Meta(g.m.Q, db.MoveModelMeta("a"))
				if err != nil || !pending.Pending() || pending.To != "beta" || modelErr != nil || model != "kept-model" {
					t.Fatalf("after recovery: pending=%+v model=%q: %v %v", pending, model, err, modelErr)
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
