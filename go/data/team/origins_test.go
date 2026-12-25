package team

import (
	"maps"
	"slices"
	"testing"
)

func TestOriginsKeepWhatTheMachineSaidOfItsOwnFolders(t *testing.T) {
	d := boardOf(t, t.TempDir())
	run(t, d, `INSERT INTO workspaces(id, name, folder, added_folders, machine, created_at) VALUES
		(1, 'blog', '/p/blog', '["/p/docs"]', 'mini', 0), (2, 'shop', '/p/shop', '[]', 'air', 0)`)
	folders, err := FoldersOn(d, "mini")
	if err != nil || !slices.Equal(folders, []string{"/p/blog", "/p/docs"}) {
		t.Fatalf("folders on mini: %v %v", folders, err)
	}
	if err := KeepOrigins(d, "mini", map[string]string{"/p/blog": "git@h:o/blog.git", "/p/docs": "", "/p/shop": "x"}); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"/p/blog": "git@h:o/blog.git"}
	if got, _ := OriginsOf(d, 1); !maps.Equal(got, want) {
		t.Fatalf("blog: %v", got)
	}
	if got, _ := OriginsOf(d, 2); len(got) != 0 {
		t.Fatalf("shop is on another machine, which said nothing of it: %v", got)
	}
	if err := KeepOrigins(d, "mini", map[string]string{"/p/docs": "https://h/o/docs"}); err != nil {
		t.Fatal(err)
	}
	want["/p/docs"] = "https://h/o/docs"
	if got, _ := OriginsOf(d, 1); !maps.Equal(got, want) {
		t.Fatalf("a folder not said keeps its origin: %v", got)
	}
	if err := KeepOrigins(d, "mini", map[string]string{"/p/blog": ""}); err != nil {
		t.Fatal(err)
	}
	if got, _ := OriginsOf(d, 1); !maps.Equal(got, map[string]string{"/p/docs": "https://h/o/docs"}) {
		t.Fatalf("a folder said to have none loses it: %v", got)
	}
}
