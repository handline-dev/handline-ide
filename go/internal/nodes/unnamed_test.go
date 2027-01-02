package nodes

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

// A runner reboots, its terminal is found gone and the agent starts on the main computer: nothing says it is on the runner, so no
// handed-off branch is sent there (DeviceOf).
func TestAnAgentStartedOnTheMainComputerAfterARebootIsOnNoRunner(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	r.Hear("n1", runner.Beat{Version: "v1"}, now)
	r.SetClock(func() time.Time { return now.Add(OfflineAfter + time.Minute) })
	for _, terminal := range []string{"n1:%1", "", "%7"} {
		if err := sessionstate.Terminal(r.DB, "bob", terminal, "/w"); err != nil {
			t.Fatal(err)
		}
		on, err := r.SessionNode("bob")
		if want := map[string]string{"n1:%1": "n1"}[terminal]; err != nil || on != want {
			t.Fatalf("with terminal %q it is on %q, want %q (%v)", terminal, on, want, err)
		}
	}
	if _, offline := r.Offline("bob"); offline {
		t.Fatal("it works on the main computer and reads offline")
	}
	if node := r.DeviceOf("bob"); node != "" {
		t.Fatalf("a branch handed to it would be sent to %q", node)
	}
}

func TestAHeartbeatEndsOnlyTheSessionsItCouldHaveNamed(t *testing.T) {
	const closedThere, clearedBefore, openThere = "closed at its terminal there", "no terminal left", "still open there"
	for name, test := range map[string]struct {
		state                       string
		openedAfter, opening, ended bool
	}{
		"left out after its end was recorded": {state: closedThere, ended: true},
		"a row left behind":                   {state: clearedBefore, ended: true},
		"left out before its end is recorded": {state: openThere},
		"opened after the beat was made":      {state: closedThere, openedAfter: true},
		"being opened as the beat arrives":    {state: closedThere, opening: true},
	} {
		t.Run(name, func(t *testing.T) {
			r := registry(t)
			link := &rpc.Conn{}
			r.links["n1"] = link
			now := time.Unix(1000, 0)
			r.SetClock(func() time.Time { return now })
			if test.state != clearedBefore {
				if err := sessionstate.Terminal(r.DB, "bob", "n1:%1", "/w"); err != nil {
					t.Fatal(err)
				}
			}
			if test.state == closedThere {
				if err := sessionstate.Ended(r.DB, "bob", "conversation", "session gone"); err != nil {
					t.Fatal(err)
				}
			}
			beat := func() {
				t.Helper()
				if _, err := r.heartbeat(link, map[string]any{"version": "v1", "platform": runner.Platform()}); err != nil {
					t.Fatal(err)
				}
			}
			beat()
			if on, _ := r.SessionNode("bob"); on != "n1" {
				t.Fatalf("a first beat cannot be told from one made before the session opened: on %q", on)
			}
			if test.openedAfter {
				if _, err := r.DB.Exec("UPDATE node_sessions SET opened_at = ?", now.Unix()); err != nil {
					t.Fatal(err)
				}
			}
			if test.opening {
				r.opening["n1"] = map[string]openClaim{"bob": {}}
			}
			now = now.Add(runner.BeatEvery)
			beat()
			on, err := r.SessionNode("bob")
			if err != nil || (on == "") != test.ended {
				t.Fatalf("on %q, ended %v (%v)", on, test.ended, err)
			}
			row, err := db.GetAgentState(r.DB, "bob")
			if err != nil || row == nil {
				t.Fatal(row, err)
			}
			if test.state == closedThere && (!row.Closed() || row.ResumeSession.String != "conversation" || (row.Terminal.String == "") != test.ended) {
				t.Fatalf("terminal %q, closed %v, resume %q", row.Terminal.String, row.Closed(), row.ResumeSession.String)
			}
		})
	}
}
