package sessionstate

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/rowstate"
	"github.com/handline/handline/go/kit/storetest"
)

// Dropping a start that was coming takes the word that said so with it, unless a failure keeps the agent waiting.
func TestDeletingAStartingEndTakesBackTheQueuedWord(t *testing.T) {
	for name, c := range map[string]struct {
		state, stopKind, step, want string
	}{
		"queued":                 {rowstate.Queued, "", "starting", rowstate.Idle},
		"retrying after a stop":  {rowstate.Queued, "login", "starting", rowstate.Queued},
		"parked":                 {rowstate.Parked, "", "starting", rowstate.Parked},
		"an end not yet started": {rowstate.Queued, "", "ending", rowstate.Queued},
	} {
		t.Run(name, func(t *testing.T) {
			q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			defer q.Close()
			if _, err := q.Exec("INSERT INTO agent_state(agent,state,stop_kind,closed_at,updated) VALUES('a',?,?,1,1)", c.state, db.NullStr(c.stopKind)); err != nil {
				t.Fatal(err)
			}
			if _, err := InsertEnd(q, End{Agent: "a", ID: "one", Step: c.step, StepAt: 1, Why: "stop", AskedBy: "p1", Next: "nothing"}); err != nil {
				t.Fatal(err)
			}
			end, err := CurrentEnd(q, "a")
			if err != nil {
				t.Fatal(err)
			}
			if deleted, err := DeleteEnd(q, *end); err != nil || !deleted {
				t.Fatalf("deleted=%v err=%v", deleted, err)
			}
			row, err := db.GetAgentState(q, "a")
			if err != nil || row.State != c.want {
				t.Fatalf("state=%+v err=%v, want %s", row, err, c.want)
			}
		})
	}
}
