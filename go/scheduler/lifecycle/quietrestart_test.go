package lifecycle

import (
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
)

// A quiet restart resumes the conversation with an empty first prompt: a session told nothing starts no turn.
func TestAQuietRestartTellsTheResumedSessionNothing(t *testing.T) {
	for _, quiet := range []bool{false, true} {
		m, d, tm := newManager(t)
		tm.launchOK, d.tookPrompt = true, true
		sp := m.Spawn.(*fakeSpawn)
		sp.ok = true
		check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
		sessionUp(m, tm)
		must(db.AddEvent(m.Q, "a", "Stop"))
		ok, said, err := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{Quiet: quiet, Cause: "cli_updated"})
		if err != nil || !ok || len(sp.cmds) != 1 || !strings.Contains(sp.cmds[0], "--resume sess-1") {
			t.Fatalf("quiet %v: %v %q %v %v", quiet, ok, said, err, sp.cmds)
		}
		_, rest, _ := strings.Cut(sp.cmds[0], "--prompt-file ")
		prompt, err := os.ReadFile(strings.Trim(strings.Fields(rest)[0], "'"))
		if err != nil || (len(prompt) == 0) != quiet {
			t.Fatalf("quiet %v: prompt %q %v", quiet, prompt, err)
		}
	}
}

type noLogin struct{ fakeLaunch }

func (noLogin) CanChoose(string, string) Verdict { return Verdict{Why: "Not logged in"} }

// A quiet restart leaves a session open whose account could not take it back: waking it would move it, which starts a turn.
func TestAQuietRestartLeavesASessionItsAccountCouldNotTakeBack(t *testing.T) {
	m, _, tm := newManager(t)
	m.Launch = noLogin{}
	check(sessionstate.Terminal(m.Q, "a", "t1", "/wt"))
	check(db.SetAccount(m.Q, "a", "alpha", "recorded"))
	sessionUp(m, tm)
	ok, said, err := m.RestartAgent("a", SessionStatus{SessionID: "sess-1"}, RestartOpts{Quiet: true})
	row, _ := db.GetAgentState(m.Q, "a")
	if err != nil || ok || !strings.Contains(said, "Not logged in") || row.Closed() {
		t.Fatalf("%v %q %v %+v", ok, said, err, row)
	}
}
