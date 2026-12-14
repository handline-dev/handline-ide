package ghlogin

import (
	"os"
	"testing"

	"github.com/handline/handline/go/data/github"
)

// TestLiveGhPrintsItsPageAndCode: the installed gh, run as a login is, answers GitHub's device page and a one-time code, and a cancel
// stops it with no one connected. Nothing is authorized, so no token is made.
// HANDLINE_LIVE=1 go test -run TestLiveGhPrintsItsPageAndCode -v ./ghlogin
func TestLiveGhPrintsItsPageAndCode(t *testing.T) {
	if os.Getenv("HANDLINE_LIVE") != "1" {
		t.Skip("live: HANDLINE_LIVE=1")
	}
	home := t.TempDir()
	m := &Manager{Home: home}
	t.Cleanup(m.Close)
	l, err := m.Start("p2")
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("page %s, a code of %d characters", l.URL, len(l.Code))
	if l.URL != "https://github.com/login/device" || !codeRe.MatchString("one-time code: "+l.Code) {
		t.Fatalf("gh answered %q and a code %q", l.URL, l.Code)
	}
	if err := m.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := github.Connected(home, "p2"); ok {
		t.Fatal("connected with nothing authorized")
	}
}
