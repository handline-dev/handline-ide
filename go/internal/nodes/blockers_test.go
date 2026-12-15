package nodes

import (
	"reflect"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
)

// A runner's blockers come from its newest heartbeat: no login, a missing agent CLI, another version. None before its
// first heartbeat, nor for the master's own machine.
func TestBlockersSayWhatStopsAMachineTakingWork(t *testing.T) {
	r := registry(t)
	r.Self = "m0"
	if got := r.Blockers("n1", []string{"claude"}); len(got) != 0 {
		t.Fatalf("not heard yet: %v", got)
	}
	r.Hear("n1", runner.Beat{Version: "v1", Accounts: []runner.BeatAccount{{Name: "cx", Vendor: "codex", Dir: "accounts/cx"}}}, time.Now())
	if got := r.Blockers("n1", nil); !reflect.DeepEqual(got, []Blocker{{BlockLogin, "No Claude login"}}) {
		t.Fatalf("a codex login alone: %v", got)
	}
	r.Hear("n1", runner.Beat{Version: "v0"}, time.Now())
	want := []Blocker{{BlockLogin, "No Claude login"}, {BlockCLI, "codex not installed"},
		{BlockVersion, "Other version"}}
	if got := r.Blockers("n1", []string{"codex"}); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
	r.Hear("n1", runner.Beat{Version: "v1", Has: runner.Has{CLIs: []string{"codex"}},
		Accounts: []runner.BeatAccount{{Name: "k1", Email: "a@x", Dir: "accounts/k1"}}}, time.Now())
	if got := r.Blockers("n1", []string{"codex"}); len(got) != 0 {
		t.Fatalf("logged in, on the master's version, with codex: %v", got)
	}
	r.Hear("n1", runner.Beat{Version: "v1", Has: runner.Has{CLIs: []string{"codex"}},
		Accounts:   []runner.BeatAccount{{Name: "k1", Email: "a@x", Dir: "accounts/k1"}},
		PushFailed: []runner.PushFailure{{Repo: "shop", Reason: "[rejected] (fetch first)"}}}, time.Now())
	if got := r.Blockers("n1", nil); !reflect.DeepEqual(got, []Blocker{{BlockPush, "Can't push to shop: [rejected] (fetch first)"}}) {
		t.Fatalf("a failed push: %v", got)
	}
	if got := r.Blockers("m0", []string{"codex"}); len(got) != 0 {
		t.Fatalf("the master's own: %v", got)
	}
}
