package reads

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// The app decides a cached list's rows from the contract's state groups, so stateIs must read the same groups.
func TestStateIsFollowsContractGroups(t *testing.T) {
	raw, err := os.ReadFile("../../../contract/spec/core.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Groups struct {
			Groups map[string][]string `json:"groups"`
		} `json:"x-task-state-groups"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	states := []string{"draft", "queued", "doing", "done", "discarded"}
	wants := append([]string{"open", "closed"}, states...)
	if len(spec.Groups.Groups) != 2 {
		t.Fatalf("groups = %v", spec.Groups.Groups)
	}
	for _, want := range wants {
		for _, st := range states {
			in, grouped := spec.Groups.Groups[want]
			expect := st == want
			if grouped {
				expect = slices.Contains(in, st)
			}
			if got := stateIs(want, st); got != expect {
				t.Errorf("stateIs(%q, %q) = %v, contract says %v", want, st, got, expect)
			}
		}
	}
}
