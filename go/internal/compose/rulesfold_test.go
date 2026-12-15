package compose

import "testing"

// The daily fold runs on the person's account logged in here with room left, and leaves a paused one alone.
func TestTheRulesFoldLeavesAPausedAccountAlone(t *testing.T) {
	p, lc, _, _ := wired(t)
	atPct(t, p.home, "a1", 10)
	model := rulesFold(cfgOf(p), p.db, lc.usage).Model
	if _, ok := model("p1"); !ok {
		t.Fatal("no account for the fold")
	}
	if _, err := p.db.Exec("UPDATE accounts SET paused = 1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := model("p1"); ok {
		t.Fatal("the fold took a paused account")
	}
}
