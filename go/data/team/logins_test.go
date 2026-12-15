package team

import (
	"testing"
	"time"
)

// A login on a runner counts as logged in whatever this machine says; with none, this machine's answer stands, unknown included.
func TestALoginOnARunnerIsLoggedInWhateverThisMachineSays(t *testing.T) {
	for _, c := range []struct {
		here, known bool
		runners     []string
		in, isKnown bool
	}{
		{false, true, []string{"box"}, true, true},
		{false, false, []string{"box"}, true, true},
		{false, true, nil, false, true},
		{false, false, nil, false, false},
		{true, true, nil, true, true},
	} {
		l := Logins{Here: func(string) (bool, bool) { return c.here, c.known },
			Runners: func() map[string][]string { return map[string][]string{"a": c.runners} }}
		if in, known := l.State("a"); in != c.in || known != c.isKnown {
			t.Errorf("%+v: State %v %v", c, in, known)
		}
	}
}

// A stalled account is out wherever it is logged in: a runner's login does not lift its stall.
func TestAStalledAccountIsOutThoughARunnerHasItsLogin(t *testing.T) {
	home := t.TempDir()
	if _, err := (Accounts{Home: home}).StallAccount("a", "billing_error", "billing", time.Unix(1, 0)); err != nil {
		t.Fatal(err)
	}
	l := Logins{Home: home, Here: func(string) (bool, bool) { return true, true },
		Runners: func() map[string][]string { return map[string][]string{"a": {"box"}} }}
	if in, known := l.State("a"); in || !known {
		t.Fatalf("State %v %v", in, known)
	}
}
