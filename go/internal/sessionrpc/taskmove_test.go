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

func TestTaskMoveAcceptsAnUnplacedSource(t *testing.T) {
	r := newRig(t)
	var got taskmove.Request
	r.e.StartTaskMove = func(in taskmove.Request) (actions.Row, error) {
		got = in
		return actions.Row{ID: 7, Kind: actions.KindTaskMove, State: actions.Running}, nil
	}
	answer := result(t, r.dial(false).call("task.move", map[string]any{"task": 1, "from": "", "to": "shared", "request_id": "one"}))
	if answer["accepted"] != true || got.From != "" || got.To != "shared" {
		t.Fatalf("answer %v, request %+v", answer, got)
	}
	for _, from := range []any{nil, 42} {
		if call := r.dial(false).call("task.move", map[string]any{"task": 1, "from": from, "to": "shared", "request_id": "two"}); call["error"] == nil {
			t.Fatalf("invalid source accepted: %v", call)
		}
	}
}

func TestTaskPlacesPassesTheTaskAndReaderToTheMovePolicy(t *testing.T) {
	r := newRig(t)
	var task int64
	var person string
	r.e.TaskPlaces = func(id int64, who string) (taskmove.Places, error) {
		task, person = id, who
		return taskmove.Places{CanMove: true, Places: []taskmove.Place{{Node: "machine", LoggedIn: true}}}, nil
	}
	c := r.dial(false)
	answer := result(t, c.call("task.places", map[string]any{"task": 4}))
	if task != 4 || person != "p1" || answer["can_move"] != true {
		t.Fatalf("read: %v, task %d person %q", answer, task, person)
	}
	if got := c.call("task.places", map[string]any{"task": 0}); got["error"] == nil {
		t.Fatalf("invalid task accepted: %v", got)
	}
}
