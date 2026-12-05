package nodes

import (
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
)

func TestNewerComparesReleasesAndNothingElse(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.1.517", "0.1.516+1a2b3c4", true},
		{"0.1.517-canary.1", "0.1.516", true},
		{"0.1.516", "0.1.516+1a2b3c4", false},
		{"0.1.10", "0.1.9", true},
		{"0.2", "0.1.999", true},
		{"0.1.516", "0.1.517", false},
		{"0.1.517", "1a2b3c4", false},
		{"", "0.1.1", false},
		{"0.1.x", "0.1.1", false},
		{"0.1.-1", "0.1.1", false},
		{"1234567", "0.1.1", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestAppVersionsAreEachOnlineLentAppsOnTheChannel(t *testing.T) {
	r := registry(t)
	r.Hear("n1", runner.Beat{App: &runner.App{Version: "0.1.517", Ready: "0.1.518", Channel: "stable"}}, time.Now())
	r.Hear("n2", runner.Beat{}, time.Now())
	r.Hear("n3", runner.Beat{App: &runner.App{Version: "0.1.530", Channel: "canary"}}, time.Now())
	r.Hear("n4", runner.Beat{App: &runner.App{Version: "0.1.540"}}, time.Now().Add(-2*OfflineAfter))
	got := r.AppVersions("stable")
	slices.Sort(got)
	if !slices.Equal(got, []string{"0.1.517", "0.1.518"}) {
		t.Fatalf("app versions: %v", got)
	}
}
