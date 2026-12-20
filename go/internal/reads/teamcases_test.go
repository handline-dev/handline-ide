package reads

import (
	"errors"
	"os"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestTeamCasesListsEachCaseWithoutItsTextAndShowsOneByName(t *testing.T) {
	t.Cleanup(team.UseCases(os.DirFS("../../data/team/testdata/cases")))
	e := testEnv(t)
	got, err := e.teamCases(nil, map[string]any{})
	noErr(t, err)
	cases := got.(map[string]any)["cases"].([]any)
	if len(cases) != 1 {
		t.Fatalf("%v", cases)
	}
	c := cases[0].(map[string]any)
	if c["name"] != "two-repos" || c["title"] != "Two repos, one reviewer" || c["line"] == "" || c["text"] != nil {
		t.Fatalf("listed %v", c)
	}
	got, err = e.teamCases(nil, map[string]any{"name": "two-repos"})
	noErr(t, err)
	if one := got.(map[string]any)["cases"].([]any)[0].(map[string]any); one["text"] == "" || one["text"] == nil {
		t.Fatalf("shown %v", one)
	}
	_, err = e.teamCases(nil, map[string]any{"name": "nope"})
	var re *rpc.Error
	if !errors.As(err, &re) || re.Code != rpc.NotFoundError("").Code {
		t.Fatalf("an unknown case is not_found: %v", err)
	}
}
