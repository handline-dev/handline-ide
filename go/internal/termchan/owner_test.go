package termchan

import (
	"encoding/json"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

// An agent's terminal is its owner's to watch and type into: another person is refused its attach, its history, its keys and its size.
func TestAnAgentsTerminalIsWatchedByItsOwnerOnly(t *testing.T) {
	r := newRig(t)
	if _, err := r.e.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	kim := &rpc.Conn{Caller: rpc.Caller{Role: "member", Kind: "person", Key: "p2", Info: map[string]any{"kind": "person", "key": "p2"}}}
	owner := &rpc.Conn{Caller: rpc.Caller{Role: "owner", Kind: "person", Key: "p1", Info: map[string]any{"kind": "person", "key": "p1"}}}
	if _, err := r.e.attach(kim, map[string]any{"agent": r.ann}); gate(t, err) != "owner" {
		t.Errorf("Kim attached to ann's terminal: %v", err)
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
