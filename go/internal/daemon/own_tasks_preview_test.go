package daemon

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestNodeOwnTasksPreviewChecksPersonAndValue(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close()
	storetest.Exec(t, database, "INSERT INTO people(id, role, display_name, created_at) VALUES(2, 'member', 'Member', 1)")
	storetest.Exec(t, database, "INSERT INTO people(id, role, display_name, created_at) VALUES(1, 'owner', 'Owner', 1)")
	storetest.Exec(t, database, "INSERT INTO nodes(id, joined_at, person) VALUES('n1', 1, 2)")
	storetest.Exec(t, database, "INSERT INTO nodes(id, joined_at) VALUES('old', 2)")
	registry := nodes.New(database, t.TempDir())
	registry.Self = "n1"
	d := &Daemon{db: database, nodes: registry, placer: &placement.Placer{DB: database, Reg: registry}}
	own := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: "p2", Role: "member"}}
	other := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: "p3", Role: "member"}}
	params := map[string]any{"node": "n1", "value": "standby"}
	got, err := d.ownTasksPreview(own, params)
	if err != nil || len(got.(map[string]any)["moves"].([]placement.PolicyMove)) != 0 {
		t.Fatalf("preview: %v %v", got, err)
	}
	if _, err := d.ownTasksPreview(other, params); err == nil {
		t.Fatal("another person read the preview")
	}
	if _, err := d.ownTasksPreview(own, map[string]any{"node": "n1", "value": "picked"}); err == nil {
		t.Fatal("old value accepted")
	}
	owner := &rpc.Conn{Caller: rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}}
	if _, err := d.ownTasksPreview(owner, map[string]any{"node": "old", "value": "standby"}); err != nil {
		t.Fatalf("owner's older machine: %v", err)
	}
	if _, err := d.ownTasksPreview(owner, map[string]any{"node": "missing", "value": "standby"}); err == nil {
		t.Fatal("unknown machine was accepted")
	}
}
