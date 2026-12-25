package team

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

func TestOpenFoldersAreEveryWorkspacesFoldersAndEveryWorktree(t *testing.T) {
	home := newHome(t)
	d, _ := store.Shared(paths.DBFile(home))
	for _, s := range []sqltext.SQL{
		`INSERT INTO workspaces(name, folder, added_folders, created_at) VALUES('a', '/w/a', '["~/notes", "/w/more"]', 0), ('b', '', '[]', 0)`,
		`INSERT INTO worktree_folders(path, repo) VALUES('/w/a.worktrees/desk-1', '/w/a')`,
	} {
		if _, err := d.Exec(string(s)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := OpenFolders(d)
	want := []string{"/w/a", filepath.Join(paths.UserHome(), "notes"), "/w/more", "/w/a.worktrees/desk-1"}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("%q %v", got, err)
	}
}

func TestHoldingIsTheInnermostFolderAPathIsInWithLinksFollowed(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	repo, desk, out := filepath.Join(root, "repo"), filepath.Join(root, "repo", "desks", "one"), filepath.Join(root, "out")
	for _, dir := range []string{filepath.Join(desk, "pkg"), filepath.Join(repo, "pkg"), out} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(out, filepath.Join(repo, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(repo, filepath.Join(root, "alias")); err != nil {
		t.Fatal(err)
	}
	folders := []string{"", "relative", repo, desk}
	for dir, want := range map[string]string{
		repo:                                   repo,
		filepath.Join(repo, "pkg"):             repo,
		filepath.Join(repo, "gone", "deeper"):  repo,
		desk:                                   desk,
		filepath.Join(desk, "pkg"):             desk,
		filepath.Join(root, "alias", "pkg"):    repo,
		filepath.Join(repo, "pkg", "..", ".."): "",
		filepath.Join(repo, "link"):            "",
		repo + "-beside":                       "",
		out:                                    "",
		"repo":                                 "",
		"":                                     "",
	} {
		if got := Holding(folders, dir); got != want {
			t.Errorf("%q is held by %q, want %q", dir, got, want)
		}
	}
	if got := Holding([]string{filepath.Join(root, "alias")}, filepath.Join(repo, "pkg")); got != filepath.Join(root, "alias") {
		t.Errorf("a folder listed through a link holds what is in it, as it is listed: %q", got)
	}
}
