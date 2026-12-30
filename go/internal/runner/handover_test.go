package runner

import (
	"testing"

	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
)

func TestAHandoverAnswerWithNoApprovalsFieldKeepsTheListHeld(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	home := t.TempDir()
	r := &Runner{cfg: Config{Home: home, Log: t.Logf}}
	r.keepApprovals(map[string]any{"n1": map[string]any{"person": "p1", "state": owners.ShareApproved}})
	r.keepHandover(map[string]any{"number": 2})
	if !owners.Approved(protected.New(home), "n1", "p1") {
		t.Fatal("an older master's answer dropped the approvals held")
	}
}
