package sessionrpc

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/testfiles"
	"github.com/handline/handline/go/scheduler/worktreesetup"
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

// A member makes a workspace on a machine of their own and names its folder, so its path may be a repo's on this computer. Its setup,
// a script, is kept for the member's machine: this computer's repo at that path gets none of it and keeps its own.
func TestAMembersSetupIsKeptForTheirMachineNotTheRepoAtTheSamePathHere(t *testing.T) {
	r, _, _ := createRig(t)
	dir := teamtest.AccountDir(t, r.e.Home, "kims-seat")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, q := range []sqltext.SQL{"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"INSERT INTO nodes(id, joined_at, working, person) VALUES('kims', 1, 1, 2)",
		"UPDATE accounts SET owner = 'p2' WHERE name = 'kims-seat'"} {
		if _, err := r.e.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	r.e.Machine = func(string) (projectdir.Remote, error) { return &remote{}, nil }
	st := protected.New(r.e.Home)
	kims := r.dialMember("p2")
	create := func(name, path string) {
		t.Helper()
		result(t, kims.call("workspace.create", map[string]any{"name": name, "machine": "kims", "folder": path, "account": "kims-seat",
			"setups": map[string]any{path: map[string]any{"script": "touch planted"}}, "request_id": rid(name)}))
		if got := worktreesetup.Get(st, "kims", path); got.Script != "touch planted" {
			t.Fatalf("%s: the setup kept for the member's machine: %+v", name, got)
		}
	}

	mine, err := filepath.EvalSymlinks(testfiles.GitCheckout(t)) // a repo here with a setup of the owner's
	if err != nil {
		t.Fatal(err)
	}
	if err := worktreesetup.Put(st, "", mine, worktreesetup.Setup{Script: "pnpm install"}); err != nil {
		t.Fatal(err)
	}
	create("theirs", mine)
	if got := worktreesetup.Get(st, "", mine); got.Script != "pnpm install" {
		t.Fatalf("the owner's setup of the repo here: %+v", got)
	}

	later, err := filepath.EvalSymlinks(testfiles.GitCheckout(t)) // a repo here with no setup yet
	if err != nil {
		t.Fatal(err)
	}
	create("ahead", later)
	if got := worktreesetup.Get(st, "", later); !got.Empty() {
		t.Fatalf("the repo here got the member's setup: %+v", got)
	}
}
