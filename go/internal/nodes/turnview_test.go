package nodes

import (
	"encoding/json"
	"testing"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestUnpromptedViewSurvivesWireAndKeep(t *testing.T) {
	encoded, err := json.Marshal(turns.View{Launch: "launch", Unprompted: true})
	if err != nil {
		t.Fatal(err)
	}
	var view turns.View
	if err := json.Unmarshal(encoded, &view); err != nil {
		t.Fatal(err)
	}
	link := &rpc.Conn{}
	registry := &Registry{links: map[string]*rpc.Conn{"runner": link}, Turns: &turns.Tracker{}}
	registry.Prepared("agent", "launch")
	if _, accepted := registry.keepTurn("runner", "agent", link, view, taggedView); !accepted {
		t.Fatal("view refused")
	}
	if kept, ok := registry.CurrentTurn("runner", "agent"); !ok || !kept.Unprompted {
		t.Fatalf("view lost: %+v, %v", kept, ok)
	}
}

const taggedView = true
const legacyView = false

func TestTurnViewBelongsToTheCurrentLink(t *testing.T) {
	old, current := &rpc.Conn{}, &rpc.Conn{}
	r := &Registry{links: map[string]*rpc.Conn{"runner": old}}
	if _, ok := r.CurrentTurn("runner", "agent"); ok {
		t.Fatal("a link with no report inherited a view")
	}
	if _, accepted := r.keepTurn("runner", "agent", old, turns.View{State: turns.Idle}, taggedView); !accepted {
		t.Fatal("current report was refused")
	}
	if view, ok := r.CurrentTurn("runner", "agent"); !ok || view.State != turns.Idle {
		t.Fatalf("view=%+v known=%v", view, ok)
	}
	r.links["runner"] = current
	if _, ok := r.CurrentTurn("runner", "agent"); ok {
		t.Fatal("a replacement link inherited the old view")
	}
	if current, _ := r.keepTurn("runner", "agent", old, turns.View{State: turns.Idle}, taggedView); current {
		t.Fatal("a replaced link wrote another view")
	}
	if _, accepted := r.keepTurn("runner", "agent", current, turns.View{State: turns.Working}, taggedView); !accepted {
		t.Fatal("the replacement report was refused")
	}
	delete(r.links, "runner")
	if _, ok := r.CurrentTurn("runner", "agent"); ok {
		t.Fatal("a disconnected runner kept its view")
	}
}

func TestTurnViewMustBelongToThePreparedLaunch(t *testing.T) {
	link := &rpc.Conn{}
	r := &Registry{links: map[string]*rpc.Conn{"runner": link}, Turns: &turns.Tracker{}}
	if _, accepted := r.keepTurn("runner", "agent", link, turns.View{Launch: "old", State: turns.Idle}, taggedView); !accepted {
		t.Fatal("initial view refused")
	}
	r.Prepared("agent", "new")
	if _, ok := r.CurrentTurn("runner", "agent"); ok {
		t.Fatal("old view survived Prepare")
	}
	if current, accepted := r.keepTurn("runner", "agent", link, turns.View{Launch: "old", State: turns.Idle}, taggedView); !current || accepted {
		t.Fatal("old launch accepted")
	}
	if _, accepted := r.keepTurn("runner", "agent", link, turns.View{State: turns.Idle}, taggedView); !accepted {
		t.Fatal("untagged view not made unknown")
	}
	if view, ok := r.CurrentTurn("runner", "agent"); !ok || view.State != turns.Unknown {
		t.Fatalf("view=%+v known=%v", view, ok)
	}
	if _, accepted := r.keepTurn("runner", "agent", link, turns.View{State: turns.Idle}, legacyView); accepted {
		t.Fatal("old runner idle accepted before a new turn")
	}
	if _, accepted := r.keepTurn("runner", "agent", link, turns.View{State: turns.Unknown}, legacyView); !accepted {
		t.Fatal("old runner unknown refused")
	}
	if _, accepted := r.keepTurn("runner", "agent", link, turns.View{State: turns.Idle}, legacyView); !accepted {
		t.Fatal("old runner idle refused after unknown")
	}
	if _, accepted := r.keepTurn("runner", "agent", link, turns.View{Launch: "new", State: turns.Working}, taggedView); !accepted {
		t.Fatal("current launch refused")
	}
}
