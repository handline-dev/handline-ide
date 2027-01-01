package team_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
)

// What one account of a plan showed it cannot run, no other account of that plan with usage credits off is picked for; an account with
// credits on, of another plan, or whose plan meters the model's family keeps it, and the refusal ending frees them all.
func TestAPlansRefusalLeavesOutEveryAccountOfThatPlanWithCreditsOff(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	d := teamtest.Seed(t, home, "shop")
	teamtest.Set(t, home, "shop", "model", "claude-fable-5-2")
	agent := teamtest.Key(t, home, "shop")
	now := time.Now().Unix()
	const creditsOn, creditsOff = true, false
	account := func(name, plan string, credits bool, at int64, windows ...string) {
		t.Helper()
		dir := teamtest.AccountDir(t, home, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if plan != "" {
			if err := db.SetMeta(d, "plan_seen:"+name, plan); err != nil {
				t.Fatal(err)
			}
		}
		models := []any{}
		for _, w := range windows {
			models = append(models, map[string]any{"name": w, "minutes": 10080})
		}
		b, _ := json.Marshal(map[string]any{"collected_at": at, "extra": map[string]any{"on": credits}, "model_windows": models})
		if err := os.WriteFile(filepath.Join(paths.AccountDir(home, name), "status.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	account("pro1", "pro", creditsOff, now)
	account("pro2", "pro", creditsOff, now)
	account("procredits", "pro", creditsOn, now)
	account("prostale", "pro", creditsOff, now-2*86400)
	account("prometered", "pro", creditsOff, now, "Fable")
	account("max", "max", creditsOff, now)
	account("noplan", "", creditsOff, now)
	account("max5", "max", creditsOff, now)
	account("max20", "max", creditsOff, now)
	for acct, tier := range map[string]string{"max": "default_claude_max_5x", "max5": "default_claude_max_5x", "max20": "default_claude_max_20x"} {
		b, _ := json.Marshal(map[string]any{"subscriptionType": "max", "rateLimitTier": tier})
		if err := os.WriteFile(filepath.Join(paths.AccountDir(home, acct), "subscription.json"), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	refused := func() map[string]team.Refusal {
		t.Helper()
		got, err := team.RefusedAccounts(d, team.NewRosterOn(d, home), agent)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := refused(); len(got) != 0 {
		t.Fatalf("no refusal yet: %v", got)
	}
	if err := db.RefuseModel(d, "pro1", "claude-fable-5-2", 1); err != nil {
		t.Fatal(err)
	}
	got := refused()
	if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, []string{"pro1", "pro2"}) {
		t.Fatalf("left out: %v", keys)
	}
	pro := team.Refusal{Plan: "Pro", Family: "Fable"}
	if got["pro1"] != pro || got["pro2"] != pro {
		t.Fatalf("why: %+v", got)
	}
	if w, s := pro.Words(), pro.Short(); w != "is on the Pro plan, which can't run Fable without usage credits" || s != "Pro plan: no Fable" {
		t.Fatalf("words %q, short %q", w, s)
	}
	if err := db.ClearRefusals(d, "pro1", "claude-fable-5-2"); err != nil {
		t.Fatal(err)
	}
	if got := refused(); len(got) != 0 {
		t.Fatalf("the refusal ended: %v", got)
	}
	// An account whose plan meters the family refused for its window used up: that says nothing of its plan.
	if err := db.RefuseModel(d, "prometered", "claude-fable-5-2", 1); err != nil {
		t.Fatal(err)
	}
	own := team.Refusal{Family: "Fable"}
	if got := refused(); len(got) != 1 || got["prometered"] != own || own.Words() != "can't run Fable without usage credits" {
		t.Fatalf("a window refusal: %+v", got)
	}
	if err := db.ClearRefusals(d, "prometered", "claude-fable-5-2"); err != nil {
		t.Fatal(err)
	}
	// Max 5x and 20x are both "max" to the vendor's subscription type: the tier keeps them apart.
	if err := db.RefuseModel(d, "max5", "claude-fable-5-2", 1); err != nil {
		t.Fatal(err)
	}
	if keys := slices.Sorted(maps.Keys(refused())); !slices.Equal(keys, []string{"max", "max5"}) {
		t.Fatalf("another tier was left out: %v", keys)
	}
	// A turn of it that ends well on an account left out by its plan disproves the plan's refusals.
	if err := sessiontest.Set(d, agent, "IDLE", 0, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("UPDATE agent_state SET account = 'max' WHERE agent = ?", agent); err != nil {
		t.Fatal(err)
	}
	if err := team.ModelWorked(d, home, agent); err != nil {
		t.Fatal(err)
	}
	if got := refused(); len(got) != 0 {
		t.Fatalf("a turn that worked on the plan: %v", got)
	}
}
