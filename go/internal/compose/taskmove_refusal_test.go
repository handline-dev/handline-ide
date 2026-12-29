package compose

import (
	"errors"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestMoveRefusesAnOlderSourceWithItsReason(t *testing.T) {
	p, _, _, _ := wired(t)
	agent := teamtest.Key(t, p.home, "alice")
	task := heldTask(t, p.db, agent, "p1")
	const current = true
	if err := db.SetCurrentTask(p.db, agent, task, current); err != nil {
		t.Fatal(err)
	}
	if _, err := p.db.Exec("UPDATE tasks SET device = 'old' WHERE id = ?", task); err != nil {
		t.Fatal(err)
	}
	ports := taskMovePorts{p: p, reg: &nodes.Registry{Self: "main", DB: p.db}}
	ports.policy = taskmove.Policy{DB: p.db, IsOn: func(string) (bool, error) { return true, nil },
		Offline: func(string) (string, bool) { return "", false },
		ShareOf: func(string) (nodes.Share, error) { return nodes.Share{Mode: config.ShareTeam, Person: "p1"}, nil },
		Takes:   func(string) hold.Reason { return hold.Reason{} }}
	_, err := ports.Prepare(taskmove.Request{Task: task, Person: "p1", From: "old", To: "main"})
	var refused *rpc.Error
	if !errors.As(err, &refused) || refused.Code != "refused" || refused.Data["gate"] != "state" || !strings.Contains(refused.Message, "too old to move a running task") || refused.Data["reason"] != refused.Message {
		t.Fatalf("old source refusal: %v", err)
	}
}
