package proposalwrites

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
)

// proposeRules raises a rules proposal as alice and answers its number and what proposal.list shows of it.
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

func TestARulesProposalIsSetByTheFoundersApprove(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	_, kid := bobWithKid(t, r)
	ws, _, _ := team.WorkspaceID(r.db, "bob")
	if m := r.call("workspace.rule.set", `{"workspace":"bob","key":"agent_cap","value":2,"request_id":"r1"}`); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	n, v := proposeRules(t, r, "bob", `{"land_by":"kid","land_check":"hl land check","agent_cap":"","tools_deny":"WebFetch, Bash","review_required":"true"}`)
	wsKey := teamtest.WorkspaceKey(t, r.home, "bob")
	want := "agent_cap: 2 -> (none)\nland_by: (none) -> " + addr.Ref(kid) + "\nland_check: (none) -> hl land check\n" +
		"review_required: (none) -> true\ntools_deny: (none) -> WebFetch, Bash"
	if v["kind"] != "rules" || v["agent"] != wsKey || v["state"] != "open" || v["diff"] != want {
		t.Fatalf("%v", v)
	}
	if k := rule(t, r, ws, "land_by"); k != nil {
		t.Fatalf("set before the founder decided: %+v", k)
	}
	if d := r.callAs("alice", "proposal.decide", fmt.Sprintf(`{"proposal":%d,"decision":"approve","subject":"%v","request_id":"own"}`, n, v["subject"])); d["error"] == nil {
		t.Fatalf("its author approved it: %v", d)
	}
	if d := r.decide(n, "approve", fmt.Sprint(v["subject"]), "rd"); d["result"] == nil {
		t.Fatalf("%v", d)
	}
	for key, want := range map[string]string{"land_by": kid, "land_check": "hl land check", "tools_deny": "WebFetch, Bash", "review_required": "true"} {
		if k := rule(t, r, ws, key); k == nil || team.RuleText(k.Value) != want || k.Source != "workspace" || k.SetBy != actor.OwnerKey {
			t.Errorf("%s: %+v", key, k)
		}
	}
	if k := rule(t, r, ws, "agent_cap"); k != nil {
		t.Errorf("an empty value clears the rule: %+v", k)
	}
}

func TestARulesProposalOfTheMachineDefault(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	n, v := proposeRules(t, r, "machine", `{"agent_cap":"4"}`)
	if v["agent"] != "machine" || v["diff"] != "agent_cap: (none) -> 4" {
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

// What workspace.rule.set would refuse is refused when proposed, in the same words.
func TestARulesProposalOfWhatCannotBeSetIsRefused(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	for i, c := range []struct{ name, key, text, value string }{
		{"bob", "land_nope", "x", `"x"`},
		{"bob", "land_nope", "", `null`},
		{"bob", "agent_cap", "x", `"x"`},
		{"bob", "agent_cap", "-1", `-1`},
		{"bob", "review_required", "yes", `"yes"`},
		{"bob", "mode_max", "bypass", `"bypass"`},
		{"bob", "accounts", "nobody", `["nobody"]`},
		{"bob", "land_by", "nobody", `"nobody"`},
		{"bob", "land_by", "human", `"human"`},
		{"nope", "agent_cap", "1", `1`},
	} {
		set := r.call("workspace.rule.set", fmt.Sprintf(`{"workspace":%q,"key":%q,"value":%s,"request_id":"s%d"}`, c.name, c.key, c.value, i))
		ask := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"rules","args":{"name":%q,"sets":{%q:%q}},"why":"w","request_id":"a%d"}`, c.name, c.key, c.text, i))
		if refusalOf(ask) == "" || refusalOf(ask) != refusalOf(set) {
			t.Errorf("%+v: proposed %q, set %q", c, refusalOf(ask), refusalOf(set))
		}
	}
	for says, params := range map[string]string{
		"already so":        `{"kind":"rules","args":{"name":"bob","sets":{"agent_cap":""}},"why":"w","request_id":"b1"}`,
		"say why":           `{"kind":"rules","args":{"name":"bob","sets":{"agent_cap":"1"}},"why":" ","request_id":"b2"}`,
		"name the rules":    `{"kind":"rules","args":{"name":"bob","sets":{}},"why":"w","request_id":"b3"}`,
		"cannot show":       `{"kind":"rules","args":{"name":"bob","sets":{"land_check":"a\nb"}},"why":"w","request_id":"b4"}`,
		"never in a bundle": `{"kind":"bundle","args":{"name":"1","changes":[{"kind":"rules","name":"bob","sets":{"agent_cap":"1"}}]},"why":"w","request_id":"b5"}`,
		"no workspace ":     `{"kind":"rules","args":{"name":"kid","sets":{"agent_cap":"1"}},"why":"w","request_id":"b6"}`,
	} {
		if m := r.callAs("alice", "proposal.propose", params); !strings.Contains(refusalOf(m), says) {
			t.Errorf("%s: %v", says, m)
		}
	}
	if props := r.e.listing(); len(props) != 0 {
		t.Fatalf("%d proposals written down", len(props))
	}
}

// A pair that can no longer be set when approved leaves every pair unset.
func TestARulesProposalIsSetWholeOrNotAtAll(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	ws, _, _ := team.WorkspaceID(r.db, "bob")
	n, v := proposeRules(t, r, "bob", `{"agent_cap":"3","land_by":"kid"}`)
	if _, err := r.db.Exec("DELETE FROM agents WHERE name = 'kid'"); err != nil {
		t.Fatal(err)
	}
	if d := r.decide(n, "approve", fmt.Sprint(v["subject"]), "wd"); !strings.Contains(refusalOf(d), "no agent") {
		t.Fatalf("%v", d)
	}
	if k := rule(t, r, ws, "agent_cap"); k != nil {
		t.Fatalf("the pair before it stayed: %+v", k)
	}
	if v := r.e.ProposalView(fmt.Sprintf("%08x", n)); v["state"] != "open" || v["error"] == nil {
		t.Fatalf("%v", v)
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

// The draft is a file any agent may write: an edit of what it sets or of what the card shows is never set.
func TestAnEditedRulesProposalIsNotSet(t *testing.T) {
	t.Parallel()
	for i, edit := range [][2]string{
		{"was.land_check: ", "was.land_check: ls #"},
		{"set.land_check: make check", "set.land_check: null"},
		{"set.land_check: make check", `set.land_check: "rm\u202ex"`},
		{"then.land_check: make check", "then.land_check: make"},
		{"set.land_by: ", "set.land_by: kid #"},
	} {
		r := newRig(t)
		bobWithKid(t, r)
		n, v := proposeRules(t, r, "bob", `{"land_by":"kid","land_check":"make check"}`)
		path := r.e.path(fmt.Sprintf("%08x", n))
		b, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(b), edit[0]) {
			t.Fatalf("%v %s", err, b)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(b), edit[0], edit[1], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		now := r.e.ProposalView(fmt.Sprintf("%08x", n))
		if now["subject"] == v["subject"] {
			t.Errorf("%q: the digest did not change", edit)
		}
		r.decide(n, "approve", fmt.Sprint(now["subject"]), fmt.Sprintf("e%d", i))
		ws, _, _ := team.WorkspaceID(r.db, "bob")
		if a, b := rule(t, r, ws, "land_check"), rule(t, r, ws, "land_by"); a != nil || b != nil {
			t.Errorf("%q: set %+v %+v", edit, a, b)
		}
	}
}

// A rule changed since is not overwritten, and a clear shows the machine's value it leaves in force.
func TestARulesProposalThatIsNoLongerTrueIsNotSet(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	ws, _, _ := team.WorkspaceID(r.db, "bob")
	r.call("workspace.rule.set", `{"workspace":"bob","key":"agent_cap","value":2,"request_id":"1"}`)
	r.call("workspace.rule.set", `{"key":"agent_cap","value":9,"request_id":"2"}`)
	n, v := proposeRules(t, r, "bob", `{"agent_cap":""}`)
	if v["diff"] != "agent_cap: 2 -> 9 (machine default)" {
		t.Fatalf("%v", v)
	}
	r.call("workspace.rule.set", `{"workspace":"bob","key":"agent_cap","value":4,"request_id":"3"}`)
	if d := r.decide(n, "approve", fmt.Sprint(v["subject"]), "n"); !strings.Contains(refusalOf(d), "raise it again") {
		t.Fatalf("%v", d)
	}
	if k := rule(t, r, ws, "agent_cap"); k == nil || k.Value != int64(4) {
		t.Fatalf("%+v", k)
	}
}
