package reads

import (
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
)

func TestASessionStartedByAChatTakeoverSaysWhichChatAndWhetherANoteWasMade(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "bob", "")
	bob := teamtest.Key(t, e.Home, "bob")
	storetest.ExecAll(t, e.DB,
		storetest.Q(`INSERT INTO events(ts, agent, kind, payload) VALUES(1000, `+"?"+`, 'chat_continued', '{"chat":"abcd1234","outcome":"note","tool":"claude","title":"Fix the login"}')`, bob),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(1, `+"?"+`, 1002, 's1', 'chat_continued', 0, 'the record', '')`, bob),
		storetest.Q(`INSERT INTO events(ts, agent, kind, payload) VALUES(2000, `+"?"+`, 'chat_continued', '{"chat":"ffff0000","outcome":"fallback","tool":"codex","title":"Other"}')`, bob),
		storetest.Q(`INSERT INTO p_7031.session_starts(id, agent, ts, session_id, cause, resumed, text, prompt) VALUES(2, `+"?"+`, 2002, 's2', 'chat_continued', 0, 'the record', '')`, bob))
	_, items := chatOf(t, e, bob)
	if len(items) != 2 {
		t.Fatalf("%v", items)
	}
	first := items[0]["session"].(map[string]any)
	if first["cause"] != "chat_continued" || first["takeover"].(map[string]any)["title"] != "Fix the login" || first["takeover"].(map[string]any)["note"] != true || first["takeover"].(map[string]any)["tool"] != "claude" {
		t.Fatalf("%v", first)
	}
	second := items[1]["session"].(map[string]any)["takeover"].(map[string]any)
	if second["chat"] != "ffff0000" || second["note"] != false || second["tool"] != "codex" {
		t.Fatalf("%v", second)
	}
}
