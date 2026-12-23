package opencode

import (
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
)

func TestChatFrames(t *testing.T) {
	driver := Driver{}
	for _, test := range []struct {
		frame string
		kind  agent.EventKind
	}{
		{`{"type":"init","session":"s"}`, agent.EventInit},
		{`{"type":"command","uuid":"u","state":"started"}`, agent.EventCommand},
		{`{"type":"ask","request":"r","tool":"Bash","input":{"command":"ls"}}`, agent.EventAsk},
		{`{"type":"result","session":"s","subtype":"end_turn"}`, agent.EventResult},
	} {
		if event := driver.Read([]byte(test.frame)); event.Kind != test.kind {
			t.Fatalf("frame %s: %+v", test.frame, event)
		}
	}
	rows := driver.Rows([]byte(`{"type":"tool_result","id":"t","ok":false,"text":"failed"}`))
	if len(rows) != 1 || rows[0].Kind != "tool_result" {
		t.Fatalf("rows: %+v", rows)
	}
}
