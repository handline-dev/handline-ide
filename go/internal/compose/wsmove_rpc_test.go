package compose

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/sessionrpc"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// workspace.move answers the move's action at once; only with wait does it answer once the move has ended, with the refusal as the error.
func TestWorkspaceMoveAnswersItsActionAndWaitsOnlyWhenAsked(t *testing.T) {
	p, _, _, _ := wiredWith(t, newFakeTerminals())
	srv := rpc.NewServer(founder{}, "x", store.LatestVersion(), "local", func(string, ...any) {})
	srv.DB, srv.Names = p.db, teamtest.DB(t, p.home)
	ended := make(chan struct{})
	e := p.SessionRPC(cfgOf(p))
	e.StartMove = func(ws, machine, requestID string) (map[string]any, func() (string, error), error) {
		switch machine {
		case "refused":
			return map[string]any{"id": int64(3), "state": "failed", "said": "m2 is offline."}, nil, errors.New("m2 is offline.")
		case "unknown":
			return nil, nil, rpc.NotFoundError("no machine unknown")
		}
		return map[string]any{"id": int64(2), "state": "running", "said": ""}, func() (string, error) { <-ended; return "shop moved.", nil }, nil
	}
	sessionrpc.Register(srv, e)
	one := func(params string) map[string]any {
		return call(t, srv, `{"jsonrpc":"2.0","id":1,"method":"workspace.move","params":`+params+`}`)[0]
	}
	r := one(`{"workspace":"shop","machine":"m2","request_id":"11111111-1111-4111-8111-111111111111"}`)
	res, _ := r["result"].(map[string]any)
	action, _ := res["action"].(map[string]any)
	if r["error"] != nil || res["accepted"] != true || action["state"] != "running" || res["said"] != "The move has begun." {
		t.Fatalf("at once: %v", r)
	}
	r = one(`{"workspace":"shop","machine":"refused","request_id":"11111111-1111-4111-8111-111111111112"}`)
	res, _ = r["result"].(map[string]any)
	if action, _ = res["action"].(map[string]any); r["error"] != nil || action["state"] != "failed" || res["said"] != "m2 is offline." {
		t.Fatalf("a refusal is a failed action: %v", r)
	}
	if r = one(`{"workspace":"shop","machine":"refused","wait":true,"request_id":"11111111-1111-4111-8111-111111111113"}`); r["error"] == nil {
		t.Fatalf("with wait a refusal is the error: %v", r)
	}
	if r = one(`{"workspace":"shop","machine":"unknown","request_id":"11111111-1111-4111-8111-111111111114"}`); r["error"] == nil {
		t.Fatalf("a machine with no action is the error alone: %v", r)
	}
	close(ended)
	r = one(`{"workspace":"shop","machine":"m2","wait":true,"request_id":"11111111-1111-4111-8111-111111111115"}`)
	if res, _ = r["result"].(map[string]any); r["error"] != nil || res["said"] != "shop moved." {
		t.Fatalf("wait: %v", r)
	}
}

// action.dismiss hides a finished action, and refuses a running one and an unknown id.
func TestActionDismissHidesAFinishedActionOnly(t *testing.T) {
	p, _, _, _ := wiredWith(t, newFakeTerminals())
	srv := rpc.NewServer(founder{}, "x", store.LatestVersion(), "local", func(string, ...any) {})
	srv.DB, srv.Names = p.db, teamtest.DB(t, p.home)
	sessionrpc.Register(srv, p.SessionRPC(cfgOf(p)))
	row, _, err := actions.Begin(p.db, "move", "w1", "", "wait", nil, 10)
	if err != nil {
		t.Fatal(err)
	}
	dismiss := func(id int64, n string) map[string]any {
		return call(t, srv, `{"jsonrpc":"2.0","id":1,"method":"action.dismiss","params":{"action":`+strconv.FormatInt(id, 10)+`,"request_id":"22222222-2222-4222-8222-22222222222`+n+`"}}`)[0]
	}
	if r := dismiss(row.ID, "1"); r["error"] == nil || !strings.Contains(r["error"].(map[string]any)["message"].(string), "still running") {
		t.Fatalf("a running action: %v", r)
	}
	if r := dismiss(999, "2"); r["error"] == nil {
		t.Fatalf("an unknown action: %v", r)
	}
	if _, err := actions.End(p.db, row.ID, actions.Done, "moved", 20); err != nil {
		t.Fatal(err)
	}
	if r := dismiss(row.ID, "3"); r["error"] != nil {
		t.Fatalf("a finished action: %v", r)
	}
	if _, found, _ := actions.Last(p.db, "move", "w1"); found {
		t.Fatal("a dismissed action still shows")
	}
}
