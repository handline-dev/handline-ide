package team

import (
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
