package reads

import (
	"encoding/json"
	"fmt"
	"reflect"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// A seat's hire and its leave are lines in the chat of the agent it is of, naming the task and how it ended.
func TestASeatsHireAndLeaveAreLinesInItsAgentsChat(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	for _, q := range []storetest.Stmt{storetest.Q(`INSERT INTO events(id, ts, agent, kind, payload) VALUES(1, 1000, `+"?"+`, 'agent.hired', '{"seat":"a9","task_id":7}')`, bob), storetest.Q(`INSERT INTO events(id, ts, agent, kind, payload) VALUES(2, 1001, `+"?"+`, 'agent.left', '{"seat":"a9","task_id":7,"ended":"handed_off"}')`, bob)} {
		run(t, e, q.Text, q.Args...)
	}
	_, items := chatOf(t, e, bob)
	want := []map[string]any{
		{"task_id": int64(7), "seat": "a9", "phase": "started"},
		{"task_id": int64(7), "seat": "a9", "phase": "ended", "ended": "handed_off"},
	}
	if len(items) != len(want) {
		t.Fatalf("%d items: %v", len(items), items)
	}
	for i, w := range want {
		m := items[i]
		if m["kind"] != "concurrent_work" || !reflect.DeepEqual(m["concurrent_work"], w) {
			t.Fatalf("item %d: %v, want %v", i, m, w)
		}
	}
}

// chat.transcript with a seat and a task reads that hire's items only, from the hire to the leave, or on to now while it is at work.
func TestASeatsTranscriptForATaskIsBoundedByThatHire(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	seat, err := team.NewSeat(e.DB, bob, 1)
	if err != nil {
		t.Fatal(err)
	}
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(2000, ?1, 'agent.hired', '{"seat":"' || ?2 || '","task_id":7}'),
		(3000, ?1, 'agent.left', '{"seat":"' || ?2 || '","task_id":7,"ended":"done"}'), (4000, ?1, 'agent.hired', '{"seat":"' || ?2 || '","task_id":8}')`, bob, seat)
	for i, at := range []int{1500, 2500, 3000, 3500, 4500} {
		run(t, e, `INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen, gone_at)
			VALUES(?, 'permission', 'fp' || ? || '', 't', '[]', '{}', ?, ?, ?)`, seat, i, at, at, at)
	}
	seen := func(params map[string]any) []int64 {
		t.Helper()
		got, err := e.chatTranscript(nil, params)
		if err != nil {
			t.Fatal(err)
		}
		var out []int64
		for _, it := range got.(map[string]any)["items"].([]any) {
			out = append(out, it.(map[string]any)["id"].(int64)/1_000_000)
		}
		return out
	}
	for _, c := range []struct {
		params map[string]any
		want   []int64
	}{
		{map[string]any{"agent": seat, "task": json.Number(fmt.Sprint(7))}, []int64{2500, 3000}},
		{map[string]any{"agent": seat, "task": json.Number(fmt.Sprint(8))}, []int64{4500}},
		{map[string]any{"agent": seat, "task": json.Number("7"), "limit": json.Number("1")}, []int64{3000}},
	} {
		if got := seen(c.params); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%v: %v, want %v", c.params, got, c.want)
		}
	}
	_, err = e.chatTranscript(nil, map[string]any{"agent": seat, "task": json.Number(fmt.Sprint(9))})
	if re, ok := err.(*rpc.Error); !ok || re.Data["what"] != "task" {
		t.Fatalf("a task the seat was never hired for: %v", err)
	}
	if _, err = e.chatTranscript(nil, map[string]any{"agent": seat}); err == nil {
		t.Fatal("a read with no task")
	}
}
