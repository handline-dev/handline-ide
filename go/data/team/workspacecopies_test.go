package team

import "testing"

func TestWorkspaceFoldersMapBetweenCopiesAndTheirOrigins(t *testing.T) {
	_, q := keptHome(t)
	_, err := q.Exec("INSERT INTO workspaces(id, name, folder, added_folders, created_at, machine) VALUES(91, 'work', '/source', '[\"/added\"]', 1, 'home')")
	must(t, err)
	must(t, KeepCopy(q, 91, "other", map[string]string{"/source": "/copy/source", "/added": "/copy/added"}, 2))
	original, found, err := OriginalFolder(q, 91, "other", "home", "/copy/added")
	if err != nil || !found || original != "/added" {
		t.Fatalf("reverse: %q %v %v", original, found, err)
	}
	local, found, err := LocalFolder(q, 91, "other", "home", original)
	if err != nil || !found || local != "/copy/added" {
		t.Fatalf("forward: %q %v %v", local, found, err)
	}
	local, found, err = LocalFolder(q, 91, "home", "home", original)
	if err != nil || !found || local != "/added" {
		t.Fatalf("home: %q %v %v", local, found, err)
	}
	if _, found, err = OriginalFolder(q, 91, "other", "home", "/unknown"); err != nil || found {
		t.Fatalf("unknown: %v %v", found, err)
	}
}
