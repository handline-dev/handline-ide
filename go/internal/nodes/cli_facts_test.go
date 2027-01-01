package nodes

import (
	"testing"

	"github.com/handline/handline/go/internal/runner"
)

func TestCLIFactsChangeOnlyWhenAReadingAffectsToolPlacement(t *testing.T) {
	before := runner.Beat{Has: runner.Has{CLIVersions: map[string]string{"codex": "1.0"}, CLIUpdates: map[string]bool{"codex": false}}, Accounts: []runner.BeatAccount{{Name: "a", Vendor: "codex", Models: []string{"model"}}}}
	after := before
	if cliFactsDiffer(before, after) {
		t.Fatal("unchanged facts")
	}
	after.Has.CLIUpdates = map[string]bool{"codex": true}
	if !cliFactsDiffer(before, after) {
		t.Fatal("capability change missed")
	}
	after = before
	after.Has.CLIVersions = map[string]string{"codex": "2.0"}
	if !cliFactsDiffer(before, after) {
		t.Fatal("version change missed")
	}
	after = before
	after.Accounts = []runner.BeatAccount{{Name: "a", Vendor: "codex", Models: []string{"new-model"}}}
	if !cliFactsDiffer(before, after) {
		t.Fatal("model change missed")
	}
	after = before
	after.Accounts = []runner.BeatAccount{{Name: "a", Vendor: "codex", Models: []string{"model"}, Reading: &runner.BeatReading{AgeS: 3}}}
	if cliFactsDiffer(before, after) {
		t.Fatal("usage-only change counted")
	}
}

func TestInstallCapabilityChangeNotifiesReaders(t *testing.T) {
	before := runner.Beat{}
	after := runner.Beat{Has: runner.Has{CLIInstalls: map[string]bool{"claude": true}}}
	if !cliFactsDiffer(before, after) {
		t.Fatal("install capability change was missed")
	}
}
