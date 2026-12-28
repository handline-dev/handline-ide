package runner

import (
	"reflect"
	"slices"
	"testing"

	"github.com/handline/handline/go/kit/joined"
)

// A heartbeat's answer carries the master's doors now: they replace the runner's list, in memory and kept, and one the fingerprint
// cannot vouch for is left out.
func TestAHeartbeatAnswerReplacesTheMastersDoors(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	fp := "ab"
	initial := joined.Master{Addrs: []string{"192.168.0.5:7443"}, Fingerprint: fp, Signer: "cd", Token: "test-token"}
	if err := joined.Keep(home, initial); err != nil {
		t.Fatal(err)
	}
	r := &Runner{cfg: Config{Home: home, Master: initial, Log: t.Logf}}

	r.keepMasterDoor(map[string]any{"addrs": []any{"10.0.0.9:7443", "studio.local:7443"}, "fp": fp})
	kept, _ := joined.Of(home)
	if want := []string{"10.0.0.9:7443", "studio.local:7443"}; !slices.Equal(kept.Addrs, want) || !reflect.DeepEqual(r.master(), kept) {
		t.Fatalf("kept %v, in memory %v, want %v", kept.Addrs, r.master().Addrs, want)
	}

	r.keepMasterDoor(nil) // an answer that says none changes none
	r.keepMasterDoor(map[string]any{"addrs": []any{}, "fp": fp})
	if kept, _ = joined.Of(home); len(kept.Addrs) != 2 {
		t.Fatalf("an answer with no door changed them: %v", kept.Addrs)
	}

	// an answer with no fingerprint never makes a pinned door a plain one
	r.keepMasterDoor(map[string]any{"addrs": []any{"studio.tail1.ts.net:7443"}, "fp": ""})
	if kept, _ = joined.Of(home); len(kept.Addrs) != 2 || kept.Fingerprint != fp {
		t.Fatalf("pin dropped: %v %q", kept.Addrs, kept.Fingerprint)
	}

	// a machine that paired before the identity key cannot dial a pinned door, so an answer gives it none
	relayOnly := joined.Master{Token: "test-token", Keys: []string{"k"}}
	r.cfg.Master = relayOnly
	r.keepMasterDoor(map[string]any{"addrs": []any{"10.0.0.9:7443"}, "fp": fp})
	if got := r.master(); len(got.Addrs) != 0 || got.Fingerprint != "" {
		t.Fatalf("no identity key: %v %q", got.Addrs, got.Fingerprint)
	}

	// a master with no certificate: only a Tailscale name can be vouched for
	plain := joined.Master{Addrs: []string{"old.tail1.ts.net:7443"}, Token: "test-token"}
	r.cfg.Master = plain
	r.keepMasterDoor(map[string]any{"addrs": []any{"100.64.0.2:7443", "studio.tail1.ts.net:7443"}, "fp": ""})
	kept, _ = joined.Of(home)
	if want := []string{"studio.tail1.ts.net:7443"}; !slices.Equal(kept.Addrs, want) || kept.Fingerprint != "" {
		t.Fatalf("plain master: %v fp %q", kept.Addrs, kept.Fingerprint)
	}
}
