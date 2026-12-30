package nodes

import (
	"testing"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/kit/sqltext"
)

func run(t *testing.T, r *Registry, q sqltext.SQL) {
	t.Helper()
	if _, err := r.DB.Exec(string(q)); err != nil {
		t.Fatal(err)
	}
}

// A machine is shared with its own person, and with the whole team under team.
func TestShareAllowsWhoItNames(t *testing.T) {
	for _, c := range []struct {
		share  Share
		person string
		want   bool
	}{
		{Share{Mode: config.ShareOff, Person: "p1"}, "p1", true},
		{Share{Mode: config.ShareOff, Person: "p1"}, "p2", false},
		{Share{Mode: config.ShareTeam, Person: "p1"}, "p2", true},
	} {
		if got := c.share.Allows(c.person); got != c.want {
			t.Errorf("%+v allows %s: %v, want %v", c.share, c.person, got, c.want)
		}
	}
}
