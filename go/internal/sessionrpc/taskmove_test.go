package sessionrpc

import (
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/taskmove"
)

func TestOnlyAPersonCanStartATaskMove(t *testing.T) {
	r := newRig(t)
	var got taskmove.Request
	r.e.StartTaskMove = func(in taskmove.Request) (actions.Row, error) {
		got = in
		return actions.Row{ID: 7, Kind: actions.KindTaskMove, State: actions.Running}, nil
	}
	params := map[string]any{"task": 1, "from": "old", "to": "shared", "request_id": "one"}
	if call := r.dial(true).call("task.move", params); call["error"] == nil {
		t.Fatalf("an agent moved the task: %v", call)
	}
	answer := result(t, r.dial(false).call("task.move", params))
	if answer["accepted"] != true || got.Person != "p1" || got.Task != 1 || got.From != "old" || got.To != "shared" {
		t.Fatalf("answer %v, request %+v", answer, got)
	}
}
