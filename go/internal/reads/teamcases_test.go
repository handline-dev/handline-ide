package reads

import (
	"errors"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

func TestTeamCasesListsEachCaseWithoutItsTextAndShowsOneByName(t *testing.T) {
	e := testEnv(t)
	got, err := e.teamCases(nil, map[string]any{})
	noErr(t, err)
	cases := got.(map[string]any)["cases"].([]any)
	if len(cases) != 1 {
		t.Fatalf("%v", cases)
	}
	c := cases[0].(map[string]any)
	if c["name"] != "product-team" || c["title"] != "One person's product, built by a team of agents" || c["line"] == "" || c["text"] != nil {
		t.Fatalf("listed %v", c)
	}
	got, err = e.teamCases(nil, map[string]any{"name": "product-team"})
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
