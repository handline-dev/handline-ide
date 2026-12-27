package proposalwrites

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/testfiles"
	"github.com/handline/handline/go/scheduler/worktreepool"
)

// raise proposes params as alice and returns the proposal kept, failing the test when it is refused.
func (r *rig) raise(rid, params string) (*Prop, int64) {
	r.t.Helper()
	m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{%s,"why":"w","request_id":%q}`, params, rid))
	res, _ := m["result"].(map[string]any)
	n, ok := res["proposal"].(float64)
	if !ok {
		r.t.Fatalf("not raised: %v", m)
	}
	p, err := r.e.load(fmt.Sprintf("%08x", int64(n)))
	if err != nil || p == nil {
		r.t.Fatalf("%v", err)
	}
	return p, int64(n)
}

func (r *rig) folders(ws string) []string {
	r.t.Helper()
	var id int64
	if err := r.db.QueryRow("SELECT id FROM workspaces WHERE name = ?", ws).Scan(&id); err != nil {
		r.t.Fatal(err)
	}
	fs, err := team.Folders(r.db, id)
	if err != nil {
		r.t.Fatal(err)
	}
	return fs
}

// An add naming a folder its workspace does not have yet adds it on approve, and the new agent works in its own worktree of that folder,
// while the workspace's default stays the lead's.
func TestAnAddInAnotherFolderAddsItToTheWorkspace(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	app, server := testfiles.GitCheckout(t), testfiles.GitCheckout(t)
	for _, c := range [][]string{{"config", "user.email", "t@example.com"}, {"config", "user.name", "t"}, {"commit", "-q", "--allow-empty", "-m", "first"}} {
		if out, err := exec.Command("git", append([]string{"-C", server}, c...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", c, err, out)
		}
	}
	if _, err := team.NewRoster(r.home).Register("eng/lead", team.RegisterOpts{Role: "r", Repo: app}); err != nil {
		t.Fatal(err)
	}
	p, id := r.raise("f1", fmt.Sprintf(`"kind":"add","args":{"name":"eng/srv","repo":%q}`, server))
	if res, _ := r.decide(id, "approve", p.subject(), "f1ok")["result"].(map[string]any); res == nil {
		t.Fatalf("not applied: %s", r.state(p.id()))
	}
	ro := team.NewRoster(r.home)
	if got := r.folders("eng"); len(got) != 2 || got[0] != app || got[1] != server {
		t.Fatalf("the default first, the added one after: %v", got)
	}
	if ro.RepoOf("eng/srv") != server || ro.RepoOf("eng/lead") != app {
		t.Fatalf("srv in %q, lead in %q", ro.RepoOf("eng/srv"), ro.RepoOf("eng/lead"))
	}
	key := paths.WhoKey(r.home, "eng/srv")
	pool := &worktreepool.Pool{DB: r.db,
		Base:   func(gitrun.Git, string, string) (string, string, error) { return "HEAD", "", nil },
		Branch: func(agent string) string { return "srv-work" },
		Now:    time.Now}
	desk, why, err := pool.TakeFrom(key, ro.RepoOf("eng/srv"), "")
	if err != nil || why != "" {
		t.Fatalf("%v %s", err, why)
	}
	if desk.Path == server || !strings.HasPrefix(filepath.Base(filepath.Dir(desk.Path)), filepath.Base(server)) {
		t.Fatalf("a worktree of its own beside the server folder, not %q", desk.Path)
	}
	if _, err := os.Stat(filepath.Join(desk.Path, ".git")); err != nil {
		t.Fatal(err)
	}

	// an add in a folder the workspace has is approved with nothing added
	p, id = r.raise("f2", fmt.Sprintf(`"kind":"add","args":{"name":"eng/api","repo":%q}`, server))
	r.decide(id, "approve", p.subject(), "f2ok")
	if got := r.folders("eng"); len(got) != 2 || ro.RepoOf("eng/api") != server {
		t.Fatalf("%v %q", got, ro.RepoOf("eng/api"))
	}
}

// A team's members may work in other folders than its lead's: the lead's is the workspace's default and the others are added on approve.
func TestATeamWithMembersInOtherFolders(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	app, server := testfiles.GitCheckout(t), testfiles.GitCheckout(t)
	p, id := r.raise("t1", fmt.Sprintf(`"kind":"team","args":{"name":"zed","repo":%q,"members":["sea","sky"],"repos":{"zed/sea":%q}}`, app, server))
	if p.str("repo.zed/sea") != server || p.str("repo.zed/sky") != app {
		t.Fatalf("%q %q", p.str("repo.zed/sea"), p.str("repo.zed/sky"))
	}
	if res, _ := r.decide(id, "approve", p.subject(), "t1ok")["result"].(map[string]any); res == nil {
		t.Fatalf("not applied: %s", r.state(p.id()))
	}
	if got := r.folders("zed"); len(got) != 2 || got[0] != app || got[1] != server {
		t.Fatalf("%v", got)
	}
	ro := team.NewRoster(r.home)
	for n, want := range map[string]string{"zed": app, "zed/sea": server, "zed/sky": app} {
		if got := ro.RepoOf(n); got != want {
			t.Errorf("%s works in %q, not %q", n, got, want)
		}
	}
}

// In a bundle, an add that names no folder works in its workspace's default, not in the folder an add before it named.
func TestABundleAddWithNoFolderTakesTheDefault(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	app, server := testfiles.GitCheckout(t), testfiles.GitCheckout(t)
	if _, err := team.NewRoster(r.home).Register("eng/lead", team.RegisterOpts{Role: "r", Repo: app}); err != nil {
		t.Fatal(err)
	}
	p, _ := r.raise("b1", fmt.Sprintf(`"kind":"bundle","args":{"name":"1","changes":[`+
		`{"kind":"add","name":"eng/srv","repo":%q},{"kind":"add","name":"eng/web"},`+
		`{"kind":"context","name":"eng/srv","sets":{"role":"r"}},{"kind":"context","name":"eng/web","sets":{"role":"r"}}]}`, server))
	if p.str("i1.repo") != server || p.str("i2.repo") != app {
		t.Fatalf("srv in %q, web in %q", p.str("i1.repo"), p.str("i2.repo"))
	}
}

// A pending add, single or in a bundle, kept from when the grouping was called a team puts its agent in that group when approved.
func TestAPendingAddKeptWithATeamKeyStillPutsItsAgentInTheGroup(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	repo := testfiles.GitCheckout(t)
	if _, err := team.NewRoster(r.home).Register("eng/lead", team.RegisterOpts{Role: "r", Repo: repo}); err != nil {
		t.Fatal(err)
	}
	keep := func(id, body string) int64 {
		t.Helper()
		text := "id: \"" + id + "\"\nrequested_by: " + r.who("alice") + "\nwhy: because\ncreated: 1000\nstate: proposed\n" + body
		if err := os.MkdirAll(r.e.dir(), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(r.e.path(id), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		n, _ := hexNum(id)
		return n
	}
	approve := func(id int64, pid, rid string) {
		t.Helper()
		p, err := r.e.load(pid)
		if err != nil || p == nil {
			t.Fatalf("%v", err)
		}
		if res, _ := r.decide(id, "approve", p.subject(), rid)["result"].(map[string]any); res["accepted"] != true {
			t.Fatalf("not approved")
		}
	}
	approve(keep("000000a1", "kind: add\nagent: eng/sea\nteam: Server\n"), "000000a1", "r1")
	approve(keep("000000a2", "kind: bundle\nagent: x\ni1.kind: add\ni1.agent: eng/air\ni1.team: Server\n"), "000000a2", "r2")
	for _, name := range []string{"eng/sea", "eng/air"} {
		var in string
		if err := r.e.DB.QueryRow(`SELECT COALESCE(g.name, '') FROM agents a JOIN workspaces w ON w.id = a.workspace LEFT JOIN agent_groups g ON g.id = a.agent_group
			WHERE w.name || '/' || a.name = ?`, name).Scan(&in); err != nil || in != "Server" {
			t.Fatalf("%s in group %q, %v", name, in, err)
		}
	}
}
