package reads

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/taskboard/attachments"
)

// task.get carries the size of each image its brief, evidence, asks and notes name, so a client can size each before it arrives.
func TestATaskServesTheSizesOfTheImagesItsTextsName(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	ref := func(width int) string {
		var b bytes.Buffer
		if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, width, 1))); err != nil {
			t.Fatal(err)
		}
		img, err := attachments.New(e.Home).Add("a.png", "image/png", b.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		return "![](attachment:" + img.ID + ")"
	}
	brief, evidence, note, ask := ref(11), ref(12), ref(13), ref(14)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at, done_evidence) VALUES(1, 'a', ?, 'p1', 10, 40, ?)", bob, evidence)
	run(t, e, "INSERT INTO board_requests(id, ref, ts, requester, target, body, state, kind, edge_ok) VALUES(1, 'aaaaaaaaaaa1', 10, 'p1', ?, ?, 'landed', 'task', 1)", bob, brief)
	run(t, e, "INSERT INTO task_requests(task_id, request_id) VALUES(1, 1)")
	handoff, _ := json.Marshal(map[string]any{"task_id": 1, "from": "p1", "to": bob, "note": note})
	run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(20, 'p1', 'task_handoff', ?)", string(handoff))
	push, _ := json.Marshal(map[string]any{"task_id": 1, "to": "p1", "ask": ask})
	run(t, e, "INSERT INTO events(ts, agent, kind, payload) VALUES(30, ?, 'task_turn_push', ?)", bob, string(push))

	task, err := e.taskGet(nil, map[string]any{"task": json.Number("1")})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(task.(map[string]any)["attachments"])
	for _, width := range []string{`"width":11}`, `"width":12}`, `"width":13}`, `"width":14}`} {
		if strings.Count(string(got), width) != 1 {
			t.Errorf("want one %s in %s", width, got)
		}
	}
}
