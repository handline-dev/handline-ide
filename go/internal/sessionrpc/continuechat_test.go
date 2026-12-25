package sessionrpc

import (
	"testing"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/protocol/rpc"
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

// Taking a chat over reads it: a caller who may not read the chats of its machine takes none of them over, and nothing is read or
// restarted.
func TestChatsContinueIsRefusedWhereTheChatsAreNotTheCallersToRead(t *testing.T) {
	r := newRig(t)
	took := false
	r.e.ContinueChat = func(Call, string, string, string) (bool, string, error) {
		took = true
		return true, "note written from the chat", nil
	}
	r.e.ChatsRefusal = func(_ *rpc.Conn, machine string) error {
		if machine == "node-b" {
			return rpc.Refused("the chats on that machine are its person's own", "owner", "")
		}
		return nil
	}
	c := r.dial(false)
	m := c.call("chats.continue", map[string]any{"agent": "ann", "chat": "abcd1234", "machine": "node-b", "request_id": rid("c1")})
	if e, _ := m["error"].(map[string]any); e == nil || e["data"].(map[string]any)["gate"] != "owner" || took {
		t.Fatalf("another person's machine's chat: %v, taken over %v", m, took)
	}
	if res := result(t, c.call("chats.continue", map[string]any{"agent": "ann", "chat": "abcd1234", "request_id": rid("c2")})); res["said"] == nil || !took {
		t.Fatalf("a chat the caller may read: %v, taken over %v", res, took)
	}
}
