package nodes

import (
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/storetest"
)

// The master takes a runner's word that a session's pane ended, for that pane only.
func TestARunnersEndedSessionIsHeard(t *testing.T) {
	db := storetest.Open(t)
	reg := New(db, t.TempDir())
	reg.Self = "m0"
	storetest.Exec(t, db, "INSERT INTO nodes(id, joined_at) VALUES('n1', 1)")
	reg.Hear("n1", runner.Beat{Sessions: []runner.BeatSession{{Agent: "a", Handle: "%1", Ended: true}, {Agent: "b", Handle: "%2"}}}, time.Now())
	if !reg.SessionEnded("n1", "%1") || reg.SessionEnded("n1", "%2") || reg.SessionEnded("n2", "%1") {
		t.Fatal("the ended pane is not the one the runner named")
	}
}
