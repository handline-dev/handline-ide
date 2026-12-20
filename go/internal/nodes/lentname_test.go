package nodes

import (
	"strings"
	"testing"
)

// A machine is named as a person types it: any Unicode space as one plain space, case ignored; other letters still count.
func TestAMachineNameMatchesAsTyped(t *testing.T) {
	for _, typed := range []string{"The MacBook Air", "the macbook air", " The  MacBook Air ", "The MacBook\u2009Air"} {
		if !sameName("The MacBook\u00a0Air", typed) {
			t.Fatalf("%q", typed)
		}
	}
	for _, typed := range []string{"The MacBookAir", "The MacBook Air 2", "The Mac mini", ""} {
		if sameName("The MacBook\u00a0Air", typed) {
			t.Fatalf("%q matched", typed)
		}
	}
}

// A machine the cluster has but no link is to now (asleep, reconnecting) answers home, so the run goes on here after one line; a name
// no machine has is not_found, naming the machines there are.
func TestARunOnAMachineNotLinkedGoesHomeAndOnNoneIsRefused(t *testing.T) {
	r := registry(t)
	got, err := r.notLinked(" BOX")
	if m, _ := got.(map[string]any); err != nil || m["home"] != "on box, it is not linked now" || m["machine"] != "box" {
		t.Fatalf("%v %v", got, err)
	}
	if got, err = r.notLinked("n1"); err != nil || got.(map[string]any)["home"] == nil {
		t.Fatalf("by id: %v %v", got, err)
	}
	if _, err = r.notLinked("Air"); err == nil || !strings.Contains(err.Error(), `no machine of the cluster is named "Air"; it has "box"`) {
		t.Fatalf("%v", err)
	}
}
