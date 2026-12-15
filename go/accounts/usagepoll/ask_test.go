package usagepoll

import (
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

// A reading another machine took after the ask's second answers it, and one from that second or before does not.
func TestAReadingTakenSinceTheAskAnswersIt(t *testing.T) {
	q := teamtest.DB(t, t.TempDir())
	if err := AskRead(q, "a", 100); err != nil {
		t.Fatal(err)
	}
	if err := AnsweredBy(q, "a", 100); err != nil || AskedAt(q, "a") != 100 {
		t.Fatalf("an older reading: asked at %d (%v)", AskedAt(q, "a"), err)
	}
	if err := AnsweredBy(q, "a", 101); err != nil || AskedAt(q, "a") != 0 {
		t.Fatalf("a reading since: asked at %d (%v)", AskedAt(q, "a"), err)
	}
}
