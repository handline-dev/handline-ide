package sessionrpc

import (
	"bufio"
	"net"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/actioncancel"
	"github.com/handline/handline/go/protocol/rpc"
)

// dialCancel is a connection to a server that serves a workspace's move and action.cancel, as the founder, or as a paired device of member.
func (r *rig) dialCancel(registry *actioncancel.Registry, member string) *conn {
	srv := rpc.NewServer(auth{}, "sha", 1, "local", func(string, ...any) {})
	srv.DB, srv.Names = r.e.DB, teamtest.DB(r.t, r.e.Home)
	hello := map[string]any{"client": "t/1", "protocol": 1, "key": "key"}
	if member != "" {
		srv.Net = memberNet{member}
		hello = map[string]any{"client": "t/1", "protocol": 1, "token": "t"}
	}
	Register(srv, r.e)
	actioncancel.Register(srv, r.e.DB, registry)
	cl, sv := net.Pipe()
	go func() { srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close() }()
	r.t.Cleanup(func() { cl.Close() })
	c := &conn{c: cl, r: bufio.NewReader(cl), t: r.t}
	result(r.t, c.call("hello", hello))
	return c
}

func TestActionCancelOfAMoveIsTheOwnersWorkspaceMoveCancel(t *testing.T) {
	r := newRig(t)
	var cancelled []string
	r.e.CancelWorkspaceMove = func(ws string) error { cancelled = append(cancelled, ws); return nil }
	registry := &actioncancel.Registry{}
	registry.Add(actions.KindMove, r.e.CancelMoveAction)
	row, _, err := actions.Begin(r.e.DB, actions.KindMove, "w7", "", "send", nil, 1, actions.Cancellable())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	member := r.dialCancel(registry, "p2")
	got := member.call("action.cancel", map[string]any{"id": row.ID, "request_id": "m1"})
	if e, _ := got["error"].(map[string]any); e == nil || e["data"].(map[string]any)["gate"] != "role" || len(cancelled) != 0 {
		t.Fatalf("a member cancelled a move: %v %v", got, cancelled)
	}
	owner := r.dialCancel(registry, "")
	if res := result(t, owner.call("action.cancel", map[string]any{"id": row.ID, "request_id": "m2"})); res["accepted"] != true {
		t.Fatalf("the owner's cancel: %v", res)
	}
	if len(cancelled) != 1 || cancelled[0] != "w7" {
		t.Fatalf("the move cancelled was %v", cancelled)
	}
	// Past the point of no return the record says so and the cancel is refused without asking the mover.
	if err := actions.SetCancellable(r.e.DB, row.ID, actions.CannotCancel); err != nil {
		t.Fatal(err)
	}
	got = owner.call("action.cancel", map[string]any{"id": row.ID, "request_id": "m3"})
	if e, _ := got["error"].(map[string]any); e == nil || e["data"].(map[string]any)["gate"] != "state" || len(cancelled) != 1 {
		t.Fatalf("a move past its commit: %v %v", got, cancelled)
	}
}
