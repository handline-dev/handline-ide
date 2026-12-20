package proposalwrites

import (
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/testfiles"
)

// A bundle keeps the case it follows, what the lead saw and each add's job, and proposal.list shows them as the card reads them; a case
// not shipped, a saw of one line or a job on another kind is refused.
func TestABundleKeepsItsCaseSawAndJobsForTheCard(t *testing.T) {
	t.Cleanup(team.UseCases(os.DirFS("../../data/team/testdata/cases")))
	r := newRig(t)
	repo := testfiles.GitCheckout(t)
	steps := fmt.Sprintf(`[{"kind":"add","name":"shop/web","repo":%q,"job":"Screens in shop-web"},{"kind":"context","name":"shop/web","sets":{"role":"r"}}]`, repo)
	m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"bundle","args":{"name":"2","case":"two-repos","saw":["You ask for a review on most changes","Most asks: fixes in shop-web"],"changes":%s},"why":"w","request_id":"s1"}`, steps))
	p, _ := r.raised(m)
	v := r.e.ProposalView(p.id())
	if want := []any{"You ask for a review on most changes", "Most asks: fixes in shop-web"}; !reflect.DeepEqual(v["saw"], want) {
		t.Errorf("saw %v", v["saw"])
	}
	if want := map[string]any{"name": "two-repos", "title": "Two repos, one reviewer"}; !reflect.DeepEqual(v["follows"], want) {
		t.Errorf("follows %v", v["follows"])
	}
	changes, _ := v["changes"].([]any)
	if c, _ := changes[0].(map[string]any); c["kind"] != "add" || c["job"] != "Screens in shop-web" {
		t.Errorf("the add's job: %v", changes)
	}
	if c, _ := changes[1].(map[string]any); c["job"] != nil {
		t.Errorf("a context step has no job: %v", c)
	}
	if v["subject"] != p.subject() {
		t.Errorf("the card's subject %v is not the proposal's %v", v["subject"], p.subject())
	}
	for i, c := range []struct{ args, want string }{
		{`"case":"nope"`, `no team case "nope"`},
		{`"saw":["one"]`, "saw is two or three lines"},
		{`"saw":["one","two\nthree"]`, "saw line 2 is one line"},
		{`"saw":["a","b","c","d"]`, "saw is two or three lines"},
	} {
		m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"bundle","args":{"name":"2",%s,"changes":%s},"why":"w","request_id":"x%d"}`, c.args, steps, i))
		refusedWith(t, m, c.want)
	}
	m = r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"bundle","args":{"name":"2","changes":%s},"why":"w","request_id":"j1"}`,
		strings.Replace(steps, `"sets":{"role":"r"}`, `"sets":{"role":"r"},"job":"x"`, 1)))
	refusedWith(t, m, "change 2: job is an add's")
}
