package proposalwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/testfiles"
	"github.com/handline/handline/go/protocol/rpc"
)

// A roster refusal met while applying is the founder's answer in its own words, typed refused, and the proposal stays open with it;
// nothing of the team is registered.
func TestATeamApproveTheRosterRefusesAnswersItsSentence(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	repo := testfiles.GitCheckout(t)
	// written straight to the store: proposing it now is refused, as the last test shows, but one raised before still meets the roster here
	p, id := r.propose("aaaa0101", "kind", "team", "agent", "keep", "members", "keep/keep", "repo", repo, "repo.keep/keep", repo)
	m := r.decide(id, "approve", p.subject(), "k1")
	if e, _ := m["error"].(map[string]any); e["code"] != float64(rpc.RefusedCode) {
		t.Fatalf("not a refusal: %v", m)
	}
	if msg := refusalOf(m); !strings.Contains(msg, `"keep" is already the name of a workspace`) {
		t.Fatalf("%v", m)
	}
	if got, _ := r.e.load("aaaa0101"); got.str("state") != "proposed" || !strings.Contains(got.str("error"), "already the name") {
		t.Fatalf("%+v", got)
	}
	if strings.Contains(r.rosterText(), "keep") {
		t.Fatalf("registered: %s", r.rosterText())
	}
}

// A team made since it was proposed: approving it with every agent there is done with nothing changed; one missing is refused.
func TestATeamApproveForATeamThereAlready(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	repo := testfiles.GitCheckout(t)
	for _, n := range []string{"eng/lead", "eng/sea"} {
		if _, err := team.NewRoster(r.home).Register(n, team.RegisterOpts{Role: "r", Repo: repo}); err != nil {
			t.Fatal(err)
		}
	}
	before := r.rosterText()
	proposeTeam := func(id, members string) (*Prop, int64) {
		p, n := r.propose(id, "kind", "team", "members", members, "repo", repo)
		p.set("agent", "eng") // the workspace's name, which r.propose would read as its lead
		if err := r.e.save(p); err != nil {
			t.Fatal(err)
		}
		return p, n
	}
	p, id := proposeTeam("aaaa0102", "eng/sea")
	m := r.decide(id, "approve", p.subject(), "e1")
	res, _ := m["result"].(map[string]any)
	if said, _ := res["said"].(string); said != "workspace eng already exists with eng/sea: nothing was changed." {
		t.Fatalf("%v", m)
	}
	if r.state("aaaa0102") != "applied" || r.rosterText() != before {
		t.Fatalf("%s\n%s", r.state("aaaa0102"), r.rosterText())
	}
	p, id = proposeTeam("aaaa0103", "eng/sea,eng/air")
	if msg := refusalOf(r.decide(id, "approve", p.subject(), "e2")); msg != "workspace eng already exists without eng/air: propose adding to it instead" {
		t.Fatalf("%q", msg)
	}
	if strings.Contains(r.rosterText(), "air") {
		t.Fatalf("registered: %s", r.rosterText())
	}
}

// A team whose names the roster would refuse is refused when proposed, not when approved.
func TestProposeATeamChecksItsNamesAsTheRosterWill(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	repo := testfiles.GitCheckout(t)
	for _, c := range []struct{ name, members, want string }{
		{"keep", `["keep"]`, "keep/keep: an agent may not have its workspace's name"},
		{"keep", `["alice"]`, `"alice" is already the name of a workspace`},
		{"keep", `["coordinator"]`, "keep/coordinator: the team's first agent is made with it"},
		{"a12", `["sea"]`, `"a12" reads as a key`},
	} {
		m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"team","args":{"name":%q,"repo":%q,"members":%s},"why":"w","request_id":%q}`, c.name, repo, c.members, c.want[:8]))
		if msg := refusalOf(m); !strings.Contains(msg, c.want) {
			t.Errorf("%s: %v", c.want, m)
		}
	}
}
