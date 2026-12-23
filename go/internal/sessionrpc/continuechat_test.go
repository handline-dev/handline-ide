package sessionrpc

import "testing"

func TestChatsContinueCarriesTheAgentTheChatAndTheMachine(t *testing.T) {
	r := newRig(t)
	var got []string
	r.e.ContinueChat = func(call Call, agent, chat, machine string) (bool, string, error) {
		got = []string{agent, chat, machine}
		return true, "note written from the chat", nil
	}
	c := r.dial(false)
	if m := c.call("chats.continue", map[string]any{"agent": "ann", "request_id": rid("c0")}); m["error"] == nil {
		t.Fatalf("no chat named: %v", m)
	}
	res := result(t, c.call("chats.continue", map[string]any{"agent": "ann", "chat": "abcd1234", "machine": "node-b", "request_id": rid("c1")}))
	if res["said"] != "note written from the chat" || len(got) != 3 || got[0] != r.ann || got[1] != "abcd1234" || got[2] != "node-b" {
		t.Fatalf("res %v got %v", res, got)
	}
}
