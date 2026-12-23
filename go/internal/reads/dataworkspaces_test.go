package reads

import (
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/sqltext"
)

func TestDataRepoReadsGitHubOwnerAndNameFromAnyRemoteForm(t *testing.T) {
	for origin, want := range map[string]string{
		"https://github.com/acme/shop.git": "acme/shop",
		"https://github.com/acme/shop":     "acme/shop",
		"git@github.com:acme/shop.git":     "acme/shop",
		"ssh://git@github.com/acme/shop":   "acme/shop",
		"https://gitlab.com/acme/shop.git": "",
		"git@example.com:acme/shop.git":    "",
		"":                                 "",
	} {
		got := DataRepo(origin)
		if (want == "") != (got == nil) || (got != nil && *got != want) {
			t.Errorf("%q: %v, want %q", origin, got, want)
		}
	}
}

// Each folder says its repo and copies; the branches only on the machine count only where a repo exists, and a runner's workspace
// carries that runner's node. Nothing here runs git.
func TestDataWorkspacesFromWhatMachinesReported(t *testing.T) {
	e := testEnv(t)
	self := joined.NodeIDOf(e.Home)
	for _, q := range []sqltext.SQL{
		"INSERT INTO workspaces(id, name, folder, added_folders, created_at, machine) VALUES(1, 'shop', '/w/shop', '[\"/w/docs\"]', 1, NULL), (2, 'blog', '/w/blog', '[]', 1, 'n2')",
	} {
		if _, err := e.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	if err := team.KeepOrigins(e.DB, self, team.MastersOwn, map[string]string{"/w/shop": "git@github.com:acme/shop.git", "/w/docs": ""}); err != nil {
		t.Fatal(err)
	}
	if err := team.KeepUnpushed(e.DB, self, team.MastersOwn, map[string]int{"/w/shop": 4, "/w/docs": 2}); err != nil {
		t.Fatal(err)
	}
	if err := team.KeepOrigins(e.DB, "n2", team.Lent, map[string]string{"/w/blog": "https://github.com/acme/blog"}); err != nil {
		t.Fatal(err)
	}
	if err := team.KeepUnpushed(e.DB, "n2", team.Lent, map[string]int{"/w/blog": 1}); err != nil {
		t.Fatal(err)
	}
	got, err := e.DataWorkspaces()
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
	shop, blog := got[0], got[1]
	if shop.Node != self || blog.Node != "n2" || len(shop.Folders) != 2 {
		t.Fatalf("%+v %+v", shop, blog)
	}
	if f := shop.Folders[0]; f.Folder != "shop" || f.Copies != 2 || f.Repo == nil || *f.Repo != "acme/shop" || f.BranchesOnlyHere != 4 {
		t.Fatalf("with a repo %+v", f)
	}
	if f := shop.Folders[1]; f.Folder != "docs" || f.Copies != 1 || f.Repo != nil || f.BranchesOnlyHere != 0 {
		t.Fatalf("no repo %+v", f)
	}
	if f := blog.Folders[0]; f.Copies != 2 || f.BranchesOnlyHere != 1 {
		t.Fatalf("a runner's %+v", f)
	}
}
