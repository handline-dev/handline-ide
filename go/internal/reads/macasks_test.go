package reads

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// A row of macOS windows with one up is an alert in no count of the turn, the agent's open row, and a notice that names the agent and task;
// each window no longer up is a line in the agent's chat, and the row leaves both once none is up.
func TestAMacOSWindowIsNewsOfItsAgentTaskAndMachineUntilItGoes(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	seedNotices(t, e)
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(10806, 1, 'p1', 'A or B?', 'a8', 20)") // a turn on the window's own task counts as before
	_, before := forYou(t, e)
	countsBefore := requestsViewOf(t, e, nil)["counts"]
	ask := db.MacAsk{Node: "n1", Ref: "9.1", Agent: "a8", Command: "find / -name x", Since: 100, Items: []db.MacAskItem{
		{Msg: "9.1", Service: "kTCCServiceSystemPolicyDownloadsFolder", Name: "Downloads folder", State: "denied", At: 101},
		{Msg: "9.2", Service: "kTCCServiceSystemPolicyDesktopFolder", Name: "Desktop folder", State: "waiting", At: 100}}}
	if err := db.KeepMacAsk(e.DB, ask); err != nil {
		t.Fatal(err)
	}
	items, _ := forYou(t, e)
	var it map[string]any
	for k, v := range items {
		if v["kind"] == KindMacAsk {
			it = items[k]
		}
	}
	if it == nil || it["need"] != NeedAlert || it["title"] != "Desktop folder" || it["task"] != int64(10806) || it["agent"] != "a8" {
		t.Fatalf("the item: %v", it)
	}
	m := it["macos"].(map[string]any)
	if m["command"] != "find / -name x" || m["ended"] != false || m["node"] != "n1" || len(m["asks"].([]map[string]any)) != 2 {
		t.Fatalf("its row: %v", m)
	}
	v := requestsViewOf(t, e, nil)
	var alert map[string]any
	for _, r := range v["alerts"].([]map[string]any) {
		if r["source"] == KindMacAsk {
			alert = r
		}
	}
	if alert == nil || alert["agent"] != "a8" || alert["macos"].(map[string]any)["id"] != m["id"] {
		t.Fatalf("its alert: %v", alert)
	}
	_, count := forYou(t, e)
	if turn := v["turn"].([]map[string]any); count != before || len(turn) != before || fmt.Sprint(v["counts"]) != fmt.Sprint(countsBefore) {
		t.Fatalf("it counts as a turn: for_you %d, turn %v, counts %v; before it %d, %v", count, turn, v["counts"], before, countsBefore)
	}
	n := notice(t, e, it)
	if n["kind"] != NoticeAllow || n["title"] != "ui · T10806" || n["body"] != noticeLine("macOS asks for Desktop folder on "+m["machine"].(string)) { // local-ref-ok, the fixture's task
		t.Fatalf("the notice: %v", n)
	}
	if open, err := e.openMacAsk("a8"); err != nil || open == nil {
		t.Fatalf("the agent's open row: %v %v", open, err)
	}

	ask.Items[1].State, ask.Items[1].At = "answered", 200
	if err := db.KeepMacAsk(e.DB, ask); err != nil {
		t.Fatal(err)
	}
	items, _ = forYou(t, e)
	for _, v := range items {
		if v["kind"] == KindMacAsk {
			t.Fatalf("a row with no window up is still an item: %v", v)
		}
	}
	if open, err := e.openMacAsk("a8"); err != nil || open != nil {
		t.Fatalf("the agent's open row after: %v %v", open, err)
	}
	evs, err := query(e.DB, "SELECT * FROM events WHERE kind = ? ORDER BY id", db.MacAskAnswered)
	if err != nil || len(evs) != 2 {
		t.Fatalf("%d lines: %v", len(evs), err)
	}
	line, ok := ownItemOf(evs[1], func(a string) string { return a })
	if !ok || line["kind"] != "macos_answered" || line["macos_answered"].(map[string]any)["state"] != "answered" {
		t.Fatalf("the chat line: %v", line)
	}
}

// A stop that asked for a person is a line of the chat once it ends, with when it began and ended; one that never asked is none.
func TestAnEndedStopIsAChatLineOnlyWhenItAskedForAPerson(t *testing.T) {
	line := func(payload string) (map[string]any, bool) {
		return ownItemOf(row{"id": int64(1), "ts": int64(1000), "kind": "stop_ended", "payload": payload}, func(a string) string { return a })
	}
	got, ok := line(`{"kind":"stuck","needed":true,"since":400,"why":"no output"}`)
	stopped, _ := got["stopped"].(map[string]any)
	if !ok || got["kind"] != "stopped" || stopped["title"] != "Stopped answering" || stopped["since"] != ts(int64(400)) ||
		stopped["ended_at"] != ts(int64(1000)) || stopped["detail"] != "no output" {
		t.Fatalf("the line: %v", got)
	}
	if _, ok := line(`{"kind":"stuck","needed":false,"since":400}`); ok {
		t.Fatal("a stop that never asked for a person is a line")
	}
	if _, ok := line(`{"kind":"handoff","needed":true,"since":400}`); ok {
		t.Fatal("a stop with no card is a line")
	}
}
