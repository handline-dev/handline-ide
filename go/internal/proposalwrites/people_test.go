package proposalwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
)

// A proposal is an owner's to decide: any owner's, not only the first person's, and never a member's.
func TestAProposalIsAnyOwnersToDecide(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	if _, err := r.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0), (3, 'Lee', 'owner', 0)"); err != nil {
		t.Fatal(err)
	}
	if err := owners.Keep(protected.New(r.e.Home), "p3", "owner"); err != nil {
		t.Fatal(err)
	}
	n, v := proposeRules(t, r, "bob", `{"land_by":"kid"}`)
	pid, subject := fmt.Sprintf("%08x", n), fmt.Sprint(v["subject"])
	member := rpc.Caller{Kind: "device", Key: "p2", Person: "p2", Role: "member", Info: map[string]any{"device": "d2"}}
	if ok, said, err := r.e.decide(pid, "approved", member, "", subject, nil, nil, "", tellNobody); ok || err != nil || !strings.Contains(said, "an owner's to decide") {
		t.Fatalf("a member decided: %v %q %v", ok, said, err)
	}
	owner := rpc.Caller{Kind: "device", Key: "p3", Person: "p3", Role: "owner", Info: map[string]any{"device": "d3"}}
	if ok, said, err := r.e.decide(pid, "approved", owner, "", subject, nil, nil, "", tellNobody); !ok || err != nil {
		t.Fatalf("a second owner was refused: %q %v", said, err)
	}
	var by string
	if err := r.db.QueryRow("SELECT set_by FROM workspace_settings WHERE key = 'land_by'").Scan(&by); err != nil || by != "p3" {
		t.Fatalf("the rule names %q as who set it, not the owner who decided: %v", by, err)
	}
}
