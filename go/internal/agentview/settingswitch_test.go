package agentview

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
)

// setting_switch says each step a switch is at and, once one did not happen, why, until it is dismissed.
func TestTheViewSaysTheStepOfASettingsSwitch(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TERMINAL", "")
	r := newRig(t)
	dir, err := team.NewRosterOn(r.env.Q, r.env.Home).Register("t/a", team.RegisterOpts{Role: "r"})
	if err != nil {
		t.Fatal(err)
	}
	a := filepath.Base(dir)
	r.sess.structured[a] = true
	r.env.Agents = func() []string { return []string{a} }
	r.state(t, a, states.Running, "")
	if err := db.SetLaunchParts(r.env.Q, a, `{"values": {"model": "haiku", "effort": "medium"}}`); err != nil {
		t.Fatal(err)
	}
	shown := func() map[string]any {
		t.Helper()
		r.env.RefreshOne(a)
		v, _ := r.stored(t, a)["setting_switch"].(map[string]any)
		return v
	}
	if err := sessionstate.BookSwitch(r.env.Q, a, "p1", nil, 4990); err != nil {
		t.Fatal(err)
	}
	for step, want := range map[string]string{"waiting_turn": "waiting", "stopping_turn": "stopping", "saving_note": "handoff"} {
		if _, err := r.env.Q.Exec("UPDATE session_ends SET step=?", step); err != nil {
			t.Fatal(err)
		}
		if v := shown(); v["step"] != want || v["model"] == nil {
			t.Fatalf("%s: %v", step, v)
		}
	}
	if err := sessionstate.DropSwitch(r.env.Q, a); err != nil {
		t.Fatal(err)
	}
	record, _, err := actions.Begin(r.env.Q, actions.KindSettingSwitch, a, "", "waiting", map[string]any{"model": "opus"}, 4995)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := actions.End(r.env.Q, record.ID, actions.Failed, "no account here has opus", 4996); err != nil {
		t.Fatal(err)
	}
	if v := shown(); v["step"] != "failed" || v["model"] != "opus" || v["why"] != "no account here has opus" || v["action"] == nil {
		t.Fatalf("failed: %v", v)
	}
	if err := actions.DismissFailures(r.env.Q, actions.KindSettingSwitch, a, 5000); err != nil {
		t.Fatal(err)
	}
	if v := shown(); v != nil {
		t.Fatalf("dismissed: %v", v)
	}
}
