package proposalwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/testfiles"
)

// raised is the proposal a call raised, read back from its file.
func (r *rig) raised(m map[string]any) (*Prop, int64) {
	r.t.Helper()
	out, _ := m["result"].(map[string]any)
	n, ok := out["proposal"].(float64)
	if !ok {
		r.t.Fatalf("not raised: %v", m)
	}
	p, err := r.e.load(fmt.Sprintf("%08x", int64(n)))
	if err != nil || p == nil {
		r.t.Fatalf("%v", err)
	}
	return p, int64(n)
}

// A bare name two workspaces share is the proposer's own; workspace/name names either, for every kind that names an agent there is.
func TestAProposalNamesAnAgentInTheProposersWorkspaceOrByWorkspaceName(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	for _, n := range []string{"alice/cpo", "bob/cpo"} {
		if _, err := team.NewRoster(r.home).Register(n, team.RegisterOpts{Role: "r"}); err != nil {
			t.Fatal(err)
		}
	}
	for i, c := range []struct{ as, params, want string }{
		{"alice", `"kind":"context","args":{"name":"cpo","sets":{"role":"r2"}}`, "alice/cpo"},
		{"bob", `"kind":"context","args":{"name":"cpo","sets":{"role":"r2"}}`, "bob/cpo"},
		{"alice", `"kind":"context","args":{"name":"bob/cpo","sets":{"role":"r2"}}`, "bob/cpo"},
		{"alice", `"kind":"settings","args":{"agent":"cpo","sets":{"effort":"high"}}`, "alice/cpo"},
		{"alice", `"kind":"retire","args":{"name":"bob/cpo"}`, "bob/cpo"},
		{"alice", `"kind":"bundle","args":{"name":"1","changes":[{"kind":"settings","name":"bob/cpo","sets":{"effort":"high"}}]}`, "bob/cpo"},
	} {
		p, _ := r.raised(r.callAs(c.as, "proposal.propose", fmt.Sprintf(`{%s,"why":"w","request_id":"n%d"}`, c.params, i)))
		agent := p.str("agent")
		if p.kind() == bundle {
			agent = p.items()[0].str("agent")
		}
		if agent != r.who(c.want) {
			t.Errorf("%d: names %s, want %s (%s)", i, agent, c.want, r.who(c.want))
		}
	}
	refusedWith(t, r.callAs("alice", "proposal.propose", `{"kind":"context","args":{"name":"carol/cpo","sets":{"role":"r"}},"why":"w","request_id":"nx"}`), "carol/cpo is not an agent")
}

// A bundle adds an agent and sets its role, lines kept, the bare name its own new agent's though another workspace has one so named; an
// add without its own role is refused, since the bundle's why is said of all of it, and so is a rename of it.
func TestABundleAddsAnAgentWithItsOwnRole(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	if _, err := team.NewRoster(r.home).Register("bob/client", team.RegisterOpts{Role: "theirs"}); err != nil {
		t.Fatal(err)
	}
	repo := testfiles.GitCheckout(t)
	add := fmt.Sprintf(`{"kind":"add","name":"alice/client","repo":%q}`, repo)
	for i, name := range []string{"client", "alice/client"} {
		m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"bundle","args":{"name":"2","changes":[%s,{"kind":"context","name":%q,"sets":{"role":"first\n\nsecond"}}]},"why":"three role changes","request_id":"b%d"}`, add, name, i))
		p, n := r.raised(m)
		if it := ordered(p.items()); it[1].str("agent") != "alice/client" {
			t.Fatalf("%s: the role goes to %s", name, it[1].str("agent"))
		}
		if i == 1 {
			if d := r.decide(n, "approve", p.subject(), "d1"); d["result"] == nil {
				t.Fatalf("%v", d)
			}
		}
	}
	if got := r.agentPart("alice/client", db.PartRole).Text; got != "first\n\nsecond" {
		t.Fatalf("role %q", got)
	}
	if got := r.agentPart("bob/client", db.PartRole).Text; !strings.HasSuffix(got, "theirs") {
		t.Fatalf("bob/client's role %q", got)
	}
	m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"bundle","args":{"name":"1","changes":[%s]},"why":"w","request_id":"b3"}`, strings.Replace(add, "client", "other", 1)))
	refusedWith(t, m, "change 1 (add alice/other): give its role in the same bundle")
	m = r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"bundle","args":{"name":"2","changes":[%s,{"kind":"rename","name":"other","to":"x"}]},"why":"w","request_id":"b4"}`, strings.Replace(add, "client", "other", 1)))
	refusedWith(t, m, "alice/other is added by this bundle")
}
