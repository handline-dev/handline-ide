package compose

import (
	"errors"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

func TestAMoveThatCannotCloseItsAgentSaysWhyInAPersonsWords(t *testing.T) {
	p, _, _, _ := wired(t)
	ports := taskMovePorts{p: p}
	err := ports.closeForMove(teamtest.Key(t, p.home, "alice"))
	var failed *taskwrites.MoveFailure
	if !errors.As(err, &failed) || failed.Said != "its conversation couldn't be saved" || !strings.Contains(failed.Error(), "no session id on record") {
		t.Fatalf("close: %v", err)
	}
	for cause, want := range map[lifecycle.CloseCause]string{
		lifecycle.CloseWorking:    "it is still working",
		lifecycle.CloseDialog:     "a dialog is open in its terminal",
		lifecycle.CloseBackground: "its background work is still running",
		lifecycle.CloseFailed:     "its session didn't end",
	} {
		if said := closeSaid(cause); said != want {
			t.Errorf("cause %d: %q, want %q", cause, said, want)
		}
	}
}
