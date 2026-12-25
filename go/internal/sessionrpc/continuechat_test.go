package sessionrpc

import (
	"testing"

	"github.com/handline/handline/go/data/actions"
)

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

// A takeover is kept on the agent as running while it is made and then as how it ended, with why when it failed, so its screen can say
// so after the window that began it is closed.
func TestChatsContinueIsKeptOnTheAgentAsDoneOrFailedWithWhy(t *testing.T) {
	r := newRig(t)
	ok, said := true, "note written from the chat"
	var during actions.Row
	r.e.ContinueChat = func(call Call, agent, chat, machine string) (bool, string, error) {
		during, _, _ = actions.Last(r.e.DB, actions.KindContinueChat, agent)
		return ok, said, nil
	}
	c := r.dial(false)
	result(t, c.call("chats.continue", map[string]any{"agent": "ann", "chat": "abcd1234", "request_id": rid("k1")}))
	if during.State != actions.Running {
		t.Fatalf("running while the note is made: %+v", during)
	}
	if last, found, _ := actions.Last(r.e.DB, actions.KindContinueChat, r.ann); !found || last.State != actions.Done || last.Said != said {
		t.Fatalf("done with what was said: %+v", last)
	}
	ok, said = false, "ann is in a turn it may not end"
	c.call("chats.continue", map[string]any{"agent": "ann", "chat": "abcd1234", "request_id": rid("k2")})
	if last, _, _ := actions.Last(r.e.DB, actions.KindContinueChat, r.ann); last.State != actions.Failed || last.Said != said {
		t.Fatalf("a refused takeover ends failed with why, the next one replacing the screen's last: %+v", last)
	}
}
