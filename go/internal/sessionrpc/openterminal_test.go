package sessionrpc

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/opencode"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// Open terminal on a Chat agent asks a terminal for its next session: between turns it is resumed there at once, mid-turn once the turn
// ends (the answer says so); a closed agent is started; one in a terminal is no change.
func TestOpenTerminalMovesAChatSessionToItsTerminal(t *testing.T) {
	r, h, _ := typingRig(t)
	r.ctl.ok = true
	open := func(id string) string {
		t.Helper()
		r.ctl.calls = nil
		said, _ := result(t, r.dial(false).call("agent.open_terminal", map[string]any{"agent": "ann", "request_id": rid(id)}))["said"].(string)
		return said
	}
	hold := func() int64 {
		t.Helper()
		v, err := db.TerminalHold(r.e.DB, r.ann)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	if said := open("t1"); !strings.Contains(said, "already") || len(r.ctl.calls) != 0 || hold() != db.TerminalHoldNone {
		t.Fatalf("a terminal session: %q %v", said, r.ctl.calls)
	}
	chat := &headlessChat{turn: true}
	r.e.Term.Chat, r.e.State = chat, chat.state
	if said := open("t2"); !strings.Contains(said, "when its turn ends") || len(r.ctl.calls) != 0 || hold() != db.TerminalHoldAsked {
		t.Fatalf("mid-turn: %q %v", said, r.ctl.calls)
	}
	chat.turn = false
	if said := open("t3"); !strings.Contains(said, "opened") || len(r.ctl.calls) != 1 || r.ctl.calls[0] != "restart "+r.ann+" false false" || len(h.sent) != 0 {
		t.Fatalf("between turns: %q %v, sent %q", said, r.ctl.calls, h.sent)
	}
	r.e.Term.Chat = nil
	if _, err := r.e.DB.Exec("UPDATE agent_state SET closed_at = 5, terminal_hold = 0 WHERE agent = ?", r.ann); err != nil {
		t.Fatal(err)
	}
	if said := open("t4"); !strings.Contains(said, "started") || len(r.ctl.calls) != 1 || r.ctl.calls[0] != "wake "+r.ann || hold() != db.TerminalHoldAsked {
		t.Fatalf("closed: %q %v", said, r.ctl.calls)
	}
}

func TestOpenTerminalRefusesChatOnlyRuntime(t *testing.T) {
	const vendor = "test-chat-only"
	agent.RegisterAgent(vendor, func(host agent.Host) agent.Agent { return opencode.Driver{Host: host} })
	r, _, _ := typingRig(t)
	r.e.Roster = team.NewRoster(r.e.Home)
	teamtest.Set(t, r.e.Home, "ann", "vendor", vendor)
	response := r.dial(false).call("agent.open_terminal", map[string]any{"agent": "ann", "request_id": rid("chat-only")})
	problem, _ := response["error"].(map[string]any)
	if said, _ := problem["message"].(string); !strings.Contains(said, "only in chat") || len(r.ctl.calls) != 0 {
		t.Fatalf("response %+v, calls %+v", response, r.ctl.calls)
	}
	if hold, err := db.TerminalHold(r.e.DB, r.ann); err != nil || hold != db.TerminalHoldNone {
		t.Fatalf("hold %d, error %v", hold, err)
	}
}
