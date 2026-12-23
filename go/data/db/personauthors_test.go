package db

import (
	"testing"

	"github.com/handline/handline/go/kit/storetest"
)

// A person's author is kept once, the last told wins, and telling the same again changes nothing.
func TestAPersonsAuthorIsKeptOnceTheLastToldWinning(t *testing.T) {
	d := storetest.Open(t)
	if _, _, ok, err := PersonAuthor(d, "p2"); err != nil || ok {
		t.Fatalf("none told: %v %v", ok, err)
	}
	for i, c := range []struct {
		name, email string
		changed     bool
	}{{"Kim", "kim@example.com", true}, {"Kim", "kim@example.com", false}, {"Kim L", "kim@example.org", true}} {
		changed, err := SetPersonAuthor(d, "p2", c.name, c.email, int64(i))
		if err != nil || changed != c.changed {
			t.Fatalf("%d: changed %v, %v", i, changed, err)
		}
	}
	if name, email, ok, err := PersonAuthor(d, "p2"); err != nil || !ok || name != "Kim L" || email != "kim@example.org" {
		t.Fatalf("%q %q %v %v", name, email, ok, err)
	}
}
