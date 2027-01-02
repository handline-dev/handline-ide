package clustertest

import (
	"strings"
	"testing"
)

func TestARootNamesItsTestWithinTheSocketBudget(t *testing.T) {
	long := "TestAMasterRestartedDuringTheHandoverBecomesARunner/twice"
	for _, c := range []struct{ dir, want string }{
		{"/private/tmp/hlc.w0123abcd/tmp", "hlc-AMasterRestartedDuringTh-"},
		{"/" + strings.Repeat("d", 80), "hlc--"},
	} {
		if got := rootPattern(c.dir, long); got != c.want {
			t.Errorf("rootPattern(%q) = %q, want %q", c.dir, got, c.want)
		}
	}
	if got := rootPattern("/tmp", "TestMove/back"); got != "hlc-Move-back-" {
		t.Errorf("a short name = %q", got)
	}
	if got := rootPattern("/tmp", "TestRows/waiting#01"); got != "hlc-Rows-waiting-01-" {
		t.Errorf("a repeated subtest's name = %q", got)
	}
}
