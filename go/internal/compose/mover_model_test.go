package compose

import (
	"database/sql"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
)

func TestPendingTempModelRestoresItsRawRows(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	home := t.TempDir()
	q := teamtest.Seed(t, home, "shop")
	teamtest.Set(t, home, "shop", "model", "opus", "effort", "high")
	lead := teamtest.Key(t, home, "shop")
	seat, err := team.NewSeat(q, lead, 1)
	if err != nil {
		t.Fatal(err)
	}
	end, _, err := sessionstate.AskEnd(q, sessionstate.End{Agent: seat, ID: "end", Step: "starting", StepAt: 1, Why: "forced", AskedBy: "p1", Next: "fresh", NextModel: "sonnet"}, sessionstate.EndNow)
	if err != nil || end == nil {
		t.Fatalf("end: %+v %v", end, err)
	}
	end, err = sessionstate.ApplyEndModel(q, *end, func(tx db.Q) ([]sessionstate.EndModelChange, error) {
		changes, why, err := applyEndModel(tx, home, seat, "sonnet", "p1")
		if why != "" {
			t.Fatalf("model refused: %s", why)
		}
		return changes, err
	})
	if err != nil || end == nil || end.Applied == "" {
		t.Fatalf("apply: %+v %v", end, err)
	}
	_, seatID, _ := actor.Parse(seat)
	var model, vendor sql.NullString
	if err := q.QueryRow("SELECT model,vendor FROM agents WHERE id=?", seatID).Scan(&model, &vendor); err != nil || model.String != "sonnet" || !vendor.Valid {
		t.Fatalf("applied seat: %v %v %v", model, vendor, err)
	}
	_, outcome, err := sessionstate.AskEnd(q, sessionstate.End{Agent: seat, ID: "stop", Step: "starting", StepAt: 2, Why: "stop", AskedBy: "p1", Next: "nothing"}, sessionstate.EndNow)
	if err != nil || outcome != sessionstate.EndChanged {
		t.Fatalf("stop: %s %v", outcome, err)
	}
	if err := q.QueryRow("SELECT model,vendor FROM agents WHERE id=?", seatID).Scan(&model, &vendor); err != nil || model.Valid || vendor.Valid {
		t.Fatalf("restored seat: %v %v %v", model, vendor, err)
	}
	cfg, err := team.NewRosterOn(q, home).Read(lead)
	if err != nil || cfg["model"] != "opus" || cfg["effort"] != "high" {
		t.Fatalf("parent changed: %v %v", cfg, err)
	}
}
