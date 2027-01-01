package runner

import (
	"encoding/json"
	"slices"
	"testing"

	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/protocol/rpc"
)

// A runner keeps for itself what the cleaner asks of it: when a conversation was started fresh, and who booted a simulator.
func TestRunnerKeepsFreshStartsAndSimulatorBoots(t *testing.T) {
	r := &Runner{cfg: Config{Home: t.TempDir(), Log: t.Logf}, sessions: map[string]session{"a1": {}}}
	for at, source := range map[int64]string{100: "startup", 200: "resume", 300: "compact"} {
		r.noteStarts("a1", map[string]any{"source": source}, at)
	}
	booted := map[string]any{hooks.Simulator: true}
	r.noteStarts("a1", booted, 1000)
	r.noteStarts("a1", booted, 1000) // sent again
	r.noteStarts("a2", booted, 1100)
	here, err := r.sessionsHere()
	if err != nil || here["a1"].Began != 0 {
		t.Errorf("began %d, %v", here["a1"].Began, err)
	}
	agents, err := r.simulatorAgents(995) // both commands ended after it started
	if err != nil || !slices.Equal(agents, []string{"a1", "a2"}) {
		t.Errorf("booted by %v, %v", agents, err)
	}
	if boots, _ := r.boots(); len(boots) != 2 {
		t.Errorf("kept %v", boots)
	}
}

func TestConversationAgeRequiresMatchingLaunchAndLink(t *testing.T) {
	link := &rpc.Link{}
	r := &Runner{link: link, sessions: map[string]session{"a1": {Launch: "new"}}}
	check := func(want int64) {
		t.Helper()
		here, err := r.sessionsHere()
		if err != nil || here["a1"].Began != want {
			t.Fatalf("began %d, want %d: %v", here["a1"].Began, want, err)
		}
	}
	check(0)
	r.keepConversations(link, map[string]any{"a1": map[string]any{"launch": "old", "age_s": json.Number("50")}}, 1000)
	check(0)
	r.keepConversations(link, map[string]any{"a1": map[string]any{"launch": "new", "age_s": json.Number("50")}}, 1000)
	// Even if the main computer is ten minutes ahead, age is measured on this runner's clock.
	check(950)
	r.sessions["a1"] = session{}
	check(0)
	r.sessions["a1"] = session{Launch: "new"}
	r.link = nil
	check(0)
	r.link = link
	r.keepConversations(link, nil, 1010)
	check(0)
}
