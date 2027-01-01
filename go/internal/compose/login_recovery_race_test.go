package compose

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/kit/storetest"
)

func TestLoginLiftDoesNotClearANewerStop(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "board.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if _, _, err := sessionstate.Failed(q, "a", sessionstate.Cause{Kind: verdict.StuckLogin, What: "login"}); err != nil {
		t.Fatal(err)
	}
	before, err := db.GetAgentState(q, "a")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("UPDATE agent_state SET stop_since=stop_since+1 WHERE agent='a'"); err != nil {
		t.Fatal(err)
	}
	var actions []string
	finishLift(q, "a", "account", before, &actions)
	after, err := db.GetAgentState(q, "a")
	if err != nil || after.State != "STALLED" || !after.StopKind.Valid || len(actions) != 0 {
		t.Fatalf("row=%+v actions=%v err=%v", after, actions, err)
	}
}
