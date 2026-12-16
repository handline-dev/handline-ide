package reads

import (
	"testing"

	"github.com/handline/handline/go/data/db"
)

// A row of macOS windows with one up is a For you item of its own, the agent's open row, and a notice that names the agent and task;
// each window no longer up is a line in the agent's chat, and the row leaves both once none is up.
func TestAMacOSWindowIsNewsOfItsAgentTaskAndMachineUntilItGoes(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	seedNotices(t, e)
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
	if it == nil || it["need"] != NeedPermission || it["title"] != "Desktop folder" || it["task"] != int64(10806) || it["agent"] != "a8" {
		t.Fatalf("the item: %v", it)
	}
	m := it["macos"].(map[string]any)
	if m["command"] != "find / -name x" || m["ended"] != false || m["node"] != "n1" || len(m["asks"].([]map[string]any)) != 2 {
		t.Fatalf("its row: %v", m)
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
	line, ok := ownItemOf(evs[1])
	if !ok || line["kind"] != "macos_answered" || line["macos_answered"].(map[string]any)["state"] != "answered" {
		t.Fatalf("the chat line: %v", line)
	}
}
