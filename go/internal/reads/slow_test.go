package reads

import (
	"testing"

	"github.com/handline/handline/go/data/slowspells"
)

func TestTheSlowNoticeSaysHowLongAndWhy(t *testing.T) {
	const lead = "Some screens take about 4 s to load. "
	for _, c := range []struct {
		causes, programs []string
		want             string
	}{
		{[]string{"busy"}, []string{"go", "node", "XprotectService"}, "mac is busy with go, node and XprotectService"},
		{[]string{"busy"}, nil, "mac is busy"},
		{[]string{"locked"}, []string{"go"}, "Its database was locked"},
		{[]string{"locked", "busy"}, []string{"go", "node"}, "Its database was locked, and mac is busy with go and node"},
		{[]string{"handline"}, []string{"go"}, "The cause is Handline itself, not mac"},
	} {
		if got := slowWords("mac", slowspells.Spell{Seconds: 4.1, Causes: c.causes, Programs: c.programs}); got != lead+c.want {
			t.Errorf("%v: %q", c.causes, got)
		}
	}
}
