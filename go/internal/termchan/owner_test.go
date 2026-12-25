package termchan

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/rpc"
)

// An agent's terminal is its owner's to watch and type into: another person attaching by the agent's key gets their own seat's terminal,
// none while they have no seat, and is refused the agent's own terminal and another person's seat's, its history, its keys and its size.
func TestAnAgentsTerminalIsWatchedByItsOwnerOnly(t *testing.T) {
	r := newRig(t)
	if _, err := r.e.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0), (3, 'Lee', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "person", Key: "p2", Info: map[string]any{"kind": "person", "key": "p2"}}}
	owner := &rpc.Conn{Caller: rpc.Caller{Role: "owner", Kind: "person", Key: "p1", Info: map[string]any{"kind": "person", "key": "p1"}}}
	var missing *rpc.Error
	if _, err := r.e.attach(kim, map[string]any{"agent": r.ann}); !errors.As(err, &missing) || missing.Data["what"] != "terminal" {
		t.Errorf("Kim, with no seat of ann, attached by ann's key: %v", err)
	}
	for person, handle := range map[string]string{"p2": "%2", "p3": "%3"} {
		seat, err := team.SeatFor(r.e.DB, r.ann, person, 1)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := r.e.DB.Exec("INSERT INTO agent_state(agent, state, updated, terminal) VALUES(?, 'IDLE', 0, ?)", seat, handle); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.e.attach(kim, map[string]any{"agent": r.ann})
	if err != nil {
		t.Fatalf("Kim attaches her seat's terminal by ann's key: %v", err)
	}
	if h := got.(map[string]any)["terminal"]; h != "%2" {
		t.Errorf("Kim attached %v by ann's key, want her seat's %%2", h)
	}
	for _, handle := range []string{"%1", "%3"} {
		if _, err := r.e.attach(kim, map[string]any{"terminal": handle}); gate(t, err) != "owner" {
			t.Errorf("Kim attached %s: %v", handle, err)
		}
	}
	page := map[string]any{"terminal": "%1", "before": json.Number("100"), "limit": json.Number("10")}
	if _, err := r.e.history(kim, page); gate(t, err) != "owner" {
		t.Errorf("Kim read ann's terminal history: %v", err)
	}
	if _, err := r.e.history(owner, page); err != nil {
		t.Errorf("the owner reads ann's terminal history: %v", err)
	}
	if _, err := r.e.input(kim, map[string]any{"terminal": "%1", "data": "aGk="}); gate(t, err) != "owner" {
		t.Errorf("Kim typed into ann's terminal: %v", err)
	}
	if _, err := r.e.resize(kim, map[string]any{"terminal": "%1", "cols": json.Number("100"), "rows": json.Number("30")}); gate(t, err) != "owner" {
		t.Errorf("Kim resized ann's terminal: %v", err)
	}
}

// A pane no agent has (a shell, a command window, one an agent left behind) is the owner's alone to watch: a member, as a person or from a
// device, is refused its screen and its scrollback, in every format, and the owner still gets both.
func TestAPaneNoAgentHasIsWatchedByTheOwnerOnly(t *testing.T) {
	r := newRig(t)
	r.e.Backend = func() term.Backend { return strayHost{r.h} }
	owner := &rpc.Conn{Caller: rpc.Caller{Role: "owner", Kind: "person", Key: "p1", Info: map[string]any{"kind": "person", "key": "p1"}}}
	page := func(format string) map[string]any {
		return map[string]any{"terminal": "%9", "before": json.Number("100"), "limit": json.Number("10"), "format": format}
	}
	for _, format := range []string{"text", "styled", "bytes"} {
		for who, c := range map[string]*rpc.Conn{"a member": person("kim"), "a member's device": device("kim-phone")} {
			if _, err := r.e.attach(c, map[string]any{"terminal": "%9", "history": json.Number("50"), "format": format}); gate(t, err) != "role" {
				t.Errorf("%s attached a pane no agent has (%s): %v", who, format, err)
			}
			if _, err := r.e.history(c, page(format)); gate(t, err) != "role" {
				t.Errorf("%s read the scrollback of a pane no agent has (%s): %v", who, format, err)
			}
		}
	}
	got, err := r.e.attach(owner, map[string]any{"terminal": "%9"})
	if err != nil || got.(map[string]any)["terminal"] != "%9" {
		t.Fatalf("the owner attaches a pane no agent has: %v %v", got, err)
	}
	if _, err := r.e.history(owner, page("text")); err != nil {
		t.Errorf("the owner reads its scrollback: %v", err)
	}
}
