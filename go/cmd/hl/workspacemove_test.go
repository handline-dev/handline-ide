package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestAMovesStageIsPrintedWithItsTrueCount(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		m    obj
		want string
	}{
		{obj{"stage": "wait", "done": float64(3), "total": float64(5), "waiting": []any{"bob", "kid"}}, "wait: agents 3 of 5 (still in a turn: bob, kid)"},
		{obj{"stage": "send", "done": float64(1_200_000_000), "total": float64(4_000_000_000), "waiting": []any{}}, "send: 1.2 of 4.0 GB"},
		{obj{"stage": "place", "done": float64(6), "total": float64(9), "waiting": []any{}}, "place: worktrees 6 of 9"},
		{obj{"stage": "clone", "done": float64(0), "total": float64(0), "waiting": []any{}}, "clone"},
	} {
		if got := stageLine(c.m); got != c.want {
			t.Errorf("%v: %q, want %q", c.m, got, c.want)
		}
	}
}

func TestAMoveNamesItsMachineByNameAndSendsTheReason(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{
		"node.status":    `{"master":{"id":"node_a","number":1},"nodes":[{"id":"node_a","name":"Studio Mac"},{"id":"node_b","name":"MacBook Air"},{"id":"node_c","name":"macbook air"}]}`,
		"workspace.move": `{"accepted":false,"proposal":4,"said":"Waiting for the owner: Move workspace shop to node_a"}`,
	})
	if out, errs, code := r.run(asAgent, "workspace", "move", "shop", "studio mac", "--why", "the build is slow here"); code != 0 || errs != "" || !strings.Contains(out, "card 4") {
		t.Errorf("move: %d %q %q", code, out, errs)
	}
	got := sent(calls())
	if want := []string{"node.status {}", `workspace.move {"machine":"node_a","why":"the build is slow here","workspace":"shop"}`}; !reflect.DeepEqual(got, want) {
		t.Errorf("calls %v", got)
	}
	if _, errs, code := r.run(asAgent, "workspace", "move", "shop", "macbook air"); code == 0 || !strings.Contains(errs, "more than one machine") || !strings.Contains(errs, "Studio Mac (node_a)") {
		t.Errorf("an ambiguous name: %d %q", code, errs)
	}
	if _, errs, code := r.run(asAgent, "workspace", "move", "shop", "nowhere"); code == 0 || !strings.Contains(errs, "no machine called nowhere") {
		t.Errorf("an unknown name: %d %q", code, errs)
	}
}
