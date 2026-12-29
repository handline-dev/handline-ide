package compose

import (
	"testing"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/kit/storetest"
)

func TestSessionRPCWiresTaskPlacesToTheMovePolicy(t *testing.T) {
	p, _, _, _ := wiredWith(t, newFakeTerminals())
	cfg := cfgOf(p)
	reg := nodes.New(p.db, p.home)
	reg.Self = "main"
	reg.ShareOf = func(string) (nodes.Share, error) { return nodes.Share{}, nil }
	reg.Placer = &placement.Placer{DB: p.db, Reg: reg}
	cfg.Nodes = reg
	storetest.Exec(t, p.db, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'work', 'p1', 'p1', 1)")
	env := p.SessionRPC(cfg)
	if env.TaskPlaces == nil {
		t.Fatal("task.places was not wired")
	}
	got, err := env.TaskPlaces(1, "p1")
	if err != nil || got.CanMove || len(got.Places) != 0 {
		t.Fatalf("a person-held task: %+v %v", got, err)
	}
}
