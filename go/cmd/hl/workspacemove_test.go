package main

import (
	"bufio"
	"fmt"
	"net"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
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

// A daemon whose every call answers hello and then the workspaces list given.
func listClient(listed string) *hlclient.Client {
	return &hlclient.Client{Home: "/h", Dial: func() (net.Conn, error) {
		here, there := net.Pipe()
		go func() {
			defer there.Close()
			in := bufio.NewReader(there)
			for id := 1; ; id++ {
				if _, err := in.ReadString('\n'); err != nil {
					return
				}
				body := "{}"
				if id%2 == 0 {
					body = listed
				}
				if _, err := fmt.Fprintf(there, `{"id":%d,"result":%s}`+"\n", id, body); err != nil {
					return
				}
			}
		}()
		return here, nil
	}}
}

func TestAMoveHlStoppedWaitingForIsFollowedToItsEnd(t *testing.T) {
	t.Parallel()
	since := time.Unix(1_000_000, 0)
	for _, c := range []struct {
		name, last string
		ok         bool
		said       string
		found      bool
	}{
		{"done", `{"state":"done","said":"Moved shop to Studio Mac","started_at":1000000}`, true, "Moved shop to Studio Mac", true},
		{"failed", `{"state":"failed","said":"Studio Mac is offline","started_at":1000001}`, false, "Studio Mac is offline", true},
	} {
		listed := `{"workspaces":[{"key":"other","name":"other"},{"key":"shop","name":"shop","last_action":` + c.last + `}]}`
		ok, said, found := followMove(listClient(listed), map[string]any{"workspace": "shop"}, since)
		if ok != c.ok || said != c.said || found != c.found {
			t.Errorf("%s: %v %q %v", c.name, ok, said, found)
		}
	}
	// the last move is an older one: the call began no move
	old := `{"workspaces":[{"key":"shop","name":"shop","last_action":{"state":"done","said":"old","started_at":999000}}]}`
	if _, found := lastMove(listClient(old), "shop", since); found {
		t.Error("an earlier move read as this one")
	}
}

// A move's call answers at once with its action; hl follows that row to its end and says how it ended.
func TestAMoveHlBeganIsFollowedByItsActionToItsEnd(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, last string
		ok         bool
		said       string
	}{
		{"done", `{"id":7,"state":"done","said":"shop moved to Studio Mac","started_at":1000000}`, true, "shop moved to Studio Mac"},
		{"failed", `{"id":7,"state":"failed","said":"Studio Mac is offline","started_at":1000000}`, false, "Studio Mac is offline"},
		{"cancelled", `{"id":7,"state":"cancelled","said":"The move of shop was cancelled, so it stays where it was.","started_at":1000000}`, false,
			"The move of shop was cancelled, so it stays where it was."},
	} {
		listed := `{"workspaces":[{"key":"other","name":"other"},{"key":"w1","name":"shop","last_action":` + c.last + `}]}`
		ok, said := afterMove(listClient(listed), map[string]any{"workspace": "shop"}, map[string]any{"id": float64(7)})
		if ok != c.ok || said != c.said {
			t.Errorf("%s: %v %q", c.name, ok, said)
		}
	}
}
