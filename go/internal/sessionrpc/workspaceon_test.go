package sessionrpc

import (
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/joined"
)

// remote is another machine that makes a project's folder as asked and records each op.
type remote struct{ ops []string }

func (m *remote) Project(op string, p map[string]any, _ time.Duration) (map[string]any, error) {
	m.ops = append(m.ops, op)
	switch op {
	case "make":
		return map[string]any{"top": "/srv/mini/Handline/" + p["name"].(string), "made": true}, nil
	case "check":
		return map[string]any{"top": p["folder"], "git": true}, nil
	}
	return map[string]any{}, nil
}

func (m *remote) Name() string { return "Mac mini" }

func machineOf(t *testing.T, r *rig, ws string) string {
	t.Helper()
	var m string
	if err := r.e.DB.QueryRow("SELECT COALESCE(machine, '') FROM workspaces WHERE name = ?", ws).Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

// With no machine given a new project is made on this one; with another given, its folder is made, made a checkout and kept there.
func TestWorkspaceCreateOnTheMachineGiven(t *testing.T) {
	r, _, c := createRig(t)
	mini := &remote{}
	r.e.Machine = func(node string) (projectdir.Remote, error) {
		if node != "mini" {
			t.Fatalf("asked for %s", node)
		}
		return mini, nil
	}
	result(t, c.call("workspace.create", map[string]any{"name": "here", "request_id": rid("m1")}))
	if got := machineOf(t, r, "here"); got != joined.NodeIDOf(r.e.Home) {
		t.Fatalf("no machine given is this one: %q", got)
	}
	if len(mini.ops) != 0 {
		t.Fatalf("another machine was asked: %v", mini.ops)
	}
	result(t, c.call("workspace.create", map[string]any{"name": "away", "machine": "mini", "request_id": rid("m2")}))
	if got := machineOf(t, r, "away"); got != "mini" {
		t.Fatalf("machine %q", got)
	}
	if want := "make init"; strings.Join(mini.ops, " ") != want {
		t.Fatalf("ops %q, want %q", strings.Join(mini.ops, " "), want)
	}
	var folder string
	if err := r.e.DB.QueryRow("SELECT folder FROM workspaces WHERE name = 'away'").Scan(&folder); err != nil {
		t.Fatal(err)
	}
	if folder != "/srv/mini/Handline/away" {
		t.Fatalf("folder %q is the one made there", folder)
	}
	mini.ops = nil
	result(t, c.call("workspace.create", map[string]any{"name": "opened", "machine": "mini", "folder": "/srv/mini/code/site", "request_id": rid("m3")}))
	if strings.Join(mini.ops, " ") != "check" || machineOf(t, r, "opened") != "mini" {
		t.Fatalf("a checkout there is checked there only: %v", mini.ops)
	}
}
