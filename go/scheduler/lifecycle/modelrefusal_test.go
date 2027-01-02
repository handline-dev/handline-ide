package lifecycle

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
)

// A switch of model asks first whether any account here can start the agent on it, so a session is not ended for nothing.
func TestModelRefusalNamesWhyNoAccountHereRunsTheModel(t *testing.T) {
	r, keys, set := keptRig(t)
	shop := keys["shop"]
	if why, err := team.NewRosterOn(r.l.Q, r.l.Home).SetField(shop, "model", "claude-fable-5-2"); err != nil || why != "" {
		t.Fatal(why, err)
	}
	if why := r.l.ModelRefusal(shop); why != "" {
		t.Fatalf("with accounts that can: %q", why)
	}
	for _, acct := range []string{"a", "b", "c"} {
		if err := db.RefuseModel(r.l.Q, acct, "claude-fable-5-2", db.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if why := r.l.ModelRefusal(shop); !strings.Contains(why, "Fable") {
		t.Fatalf("refused on every account: %q", why)
	}
	// an account the workspace's rule leaves out runs it for no one here
	set("shop", team.RuleAccounts, []string{"a"})
	if err := db.ClearRefusals(r.l.Q, "b", "claude-fable-5-2"); err != nil {
		t.Fatal(err)
	}
	if why := r.l.ModelRefusal(shop); !strings.Contains(why, "Fable") {
		t.Fatalf("the rule's one account refused: %q", why)
	}
}
