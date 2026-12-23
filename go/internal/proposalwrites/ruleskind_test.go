package proposalwrites

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
)

// proposeRules raises `hl propose rules` as alice and answers its number and what proposal.list shows of it.
func proposeRules(t *testing.T, r *rig, name, sets string) (int64, map[string]any) {
	t.Helper()
	m := r.callAs("alice", "proposal.propose", `{"kind":"rules","args":{"name":"`+name+`","sets":`+sets+`},"why":"one agent lands","request_id":"p`+name+sets[2:8]+fmt.Sprint(len(sets))+`"}`)
	res, _ := m["result"].(map[string]any)
	if res == nil {
		t.Fatalf("not raised: %v", m)
	}
	n, _ := res["proposal"].(float64)
	return int64(n), r.e.ProposalView(fmt.Sprintf("%08x", int64(n)))
}

// `hl propose rules` drafts a settings proposal at the workspace: an empty value is a reset, and the owner's Allow sets them all.
func TestHlProposeRulesDraftsASettingsProposalAtTheWorkspace(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	_, kid := bobWithKid(t, r)
	ws, _, _ := team.WorkspaceID(r.db, "bob")
	if m := r.call("workspace.rule.set", `{"workspace":"bob","key":"agent_cap","value":2,"request_id":"r1"}`); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	n, v := proposeRules(t, r, "bob", `{"land_by":"kid","land_check":"hl land check","agent_cap":"","review_required":"true"}`)
	want := "land_by: (none) -> kid\nland_check: (none) -> hl land check\nreview_required: (none) -> on\nagent_cap: 2 -> default (none)"
	if v["kind"] != "settings" || v["agent"] != "workspace bob" || v["state"] != "open" || v["diff"] != want {
		t.Fatalf("%v", v)
	}
	if k := rule(t, r, ws, "land_by"); k != nil {
		t.Fatalf("set before the founder decided: %+v", k)
	}
	if d := r.decide(n, "approve", fmt.Sprint(v["subject"]), "rd"); d["result"] == nil {
		t.Fatalf("%v", d)
	}
	for key, want := range map[string]string{"land_by": kid, "land_check": "hl land check", "review_required": "true"} {
		if k := rule(t, r, ws, key); k == nil || team.RuleText(k.Value) != want || k.Source != "workspace" || k.SetBy != actor.OwnerKey {
			t.Errorf("%s: %+v", key, k)
		}
	}
	if k := rule(t, r, ws, "agent_cap"); k != nil {
		t.Errorf("a reset clears the rule: %+v", k)
	}
}

func TestHlProposeRulesOfTheMachineDefaultIsAtTheCluster(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	n, v := proposeRules(t, r, "machine", `{"agent_cap":"4"}`)
	if v["kind"] != "settings" || v["agent"] != "cluster" || v["diff"] != "agent_cap: (none) -> 4" {
		t.Fatalf("%v", v)
	}
	if d := r.decide(n, "approve", fmt.Sprint(v["subject"]), "md"); d["result"] == nil {
		t.Fatalf("%v", d)
	}
	ws, _, _ := team.WorkspaceID(r.db, "bob")
	if k := rule(t, r, ws, "agent_cap"); k == nil || k.Value != int64(4) || k.Source != "machine" {
		t.Fatalf("%+v", k)
	}
}

// What workspace.rule.set would refuse is refused when proposed, and nothing is written down.
func TestHlProposeRulesOfWhatCannotBeSetIsRefused(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	for says, sets := range map[string]string{
		"not a kept rule": `{"land_nope":"x"}`, "agent_cap takes": `{"agent_cap":"x"}`, "review_required takes": `{"review_required":"yes"}`,
		"no account nobody": `{"accounts":"nobody"}`, "no agent nobody": `{"land_by":"nobody"}`, "already so": `{"agent_cap":""}`,
		"name the rules": `{}`, "cannot show": `{"land_check":"a\nb"}`,
	} {
		m := r.callAs("alice", "proposal.propose", `{"kind":"rules","args":{"name":"bob","sets":`+sets+`},"why":"w","request_id":"a`+says+`"}`)
		if !strings.Contains(refusalOf(m), says) {
			t.Errorf("%s: %v", says, m)
		}
	}
	if m := r.callAs("alice", "proposal.propose", `{"kind":"rules","args":{"name":"nope","sets":{"agent_cap":"1"}},"why":"w","request_id":"b1"}`); refusalOf(m) == "" {
		t.Errorf("no workspace: %v", m)
	}
	if props := r.e.listing(); len(props) != 0 {
		t.Fatalf("%d proposals written down", len(props))
	}
}

// A rules proposal raised before `hl propose rules` drafted settings is still set by the owner's Allow.
func TestAPendingRulesProposalIsStillSet(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	wsKey := teamtest.WorkspaceKey(t, r.home, "bob")
	p, n := r.propose("aaaa0001", "kind", "rules", "agent", wsKey, "set.agent_cap", "3", "was.agent_cap", "", "then.agent_cap", "3")
	if d := r.decide(n, "approve", p.subject(), "old"); d["result"] == nil {
		t.Fatalf("%v", d)
	}
	ws, _, _ := team.WorkspaceID(r.db, "bob")
	if k := rule(t, r, ws, "agent_cap"); k == nil || k.Value != int64(3) {
		t.Fatalf("%+v", k)
	}
}

func TestALandByRuleIsKeptAsTheAgentsKey(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	_, kid := bobWithKid(t, r)
	ws, _, _ := team.WorkspaceID(r.db, "bob")
	if m := r.call("workspace.rule.set", `{"workspace":"bob","key":"land_by","value":"kid","request_id":"k1"}`); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	if k := rule(t, r, ws, "land_by"); k == nil || k.Value != kid {
		t.Fatalf("%+v", k)
	}
}

// A rule changed since the ask is not overwritten.
func TestARulesAskThatIsNoLongerTrueIsNotSet(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	ws, _, _ := team.WorkspaceID(r.db, "bob")
	r.call("workspace.rule.set", `{"workspace":"bob","key":"agent_cap","value":2,"request_id":"1"}`)
	n, v := proposeRules(t, r, "bob", `{"agent_cap":""}`)
	r.call("workspace.rule.set", `{"workspace":"bob","key":"agent_cap","value":4,"request_id":"3"}`)
	if d := r.decide(n, "approve", fmt.Sprint(v["subject"]), "n"); !strings.Contains(refusalOf(d), "raise it again") {
		t.Fatalf("%v", d)
	}
	if k := rule(t, r, ws, "agent_cap"); k == nil || k.Value != int64(4) {
		t.Fatalf("%+v", k)
	}
}

// land_by names several agents, each kept as its key; one that is no agent refuses the whole value.
func TestHlProposeRulesLandByNamesSeveralLanders(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	_, kid := bobWithKid(t, r)
	if _, err := team.NewRoster(r.home).Register("bob/pal", team.RegisterOpts{Role: "r"}); err != nil {
		t.Fatal(err)
	}
	pal := r.who("bob/pal")
	ws, _, _ := team.WorkspaceID(r.db, "bob")
	n, v := proposeRules(t, r, "bob", `{"land_by":"kid, pal"}`)
	if want := "land_by: (none) -> kid, pal"; v["diff"] != want {
		t.Fatalf("%v, want %q", v["diff"], want)
	}
	if d := r.decide(n, "approve", fmt.Sprint(v["subject"]), "rd"); d["result"] == nil {
		t.Fatalf("%v", d)
	}
	if k := rule(t, r, ws, "land_by"); k == nil || team.RuleText(k.Value) != kid+","+pal {
		t.Fatalf("%+v", k)
	}
	if m := r.callAs("alice", "proposal.propose", `{"kind":"rules","args":{"name":"bob","sets":{"land_by":"kid,nobody"}},"why":"x","request_id":"pn"}`); m["error"] == nil {
		t.Fatalf("a lander that is no agent was taken: %v", m)
	}
}
