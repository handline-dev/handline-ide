package attachments

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// attachment.files lists a folder's files sorted by path, each with its type and size, and attachment.get with path reads one.
func TestAFolderListsItsFilesAndReadsOneByPath(t *testing.T) {
	s, _, q := testStore(t)
	f, err := s.Folder("game")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []struct{ rel, body string }{{"src/main", "package main\n"}, {"README.md", "# hi\n"}, {"src-x", "\x00\x01"}, {"a/b/c.txt", "c"}} {
		if _, err := s.Put(q, PutIn{Name: filepath.Base(x.rel), Mime: "application/octet-stream", Bytes: int64(len(x.body)), Data: []byte(x.body), Folder: f.ID, Rel: x.rel}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.Files(f.ID)
	if err != nil {
		t.Fatal(err)
	}
	want := []FolderFile{
		{"README.md", "README.md", "text/markdown", 5},
		{"a/b/c.txt", "c.txt", "text/plain", 1},
		{"src-x", "src-x", "application/octet-stream", 2},
		{"src/main", "main", "text/plain", 13},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("files:\n%+v\nwant\n%+v", got, want)
	}
	g, err := s.GetFile(f.ID, "src/main", 0)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := base64.StdEncoding.DecodeString(g.Data); string(b) != "package main\n" || g.Bytes != 13 || !g.Done || g.Mime != "text/plain" {
		t.Fatalf("one file: %+v %q", g, b)
	}

	img := putAll(t, s, q, "x.png", "image/png", pngOf(4, 4), 1<<20)
	_, err = s.Files(img.ID)
	wantErr(t, err, "bad_request", "id", "")
	_, err = s.GetFile(img.ID, "x.png", 0)
	wantErr(t, err, "bad_request", "path", "")
	_, err = s.GetFile(f.ID, "nope.txt", 0)
	wantErr(t, err, "not_found", "", "")
	_, err = s.GetFile(f.ID, "a/b", 0)
	wantErr(t, err, "bad_request", "path", "")
	_, err = s.get(nil, map[string]any{"id": f.ID, "path": "README.md", "thumb": true})
	wantErr(t, err, "bad_request", "thumb", "")
	r, err := s.get(nil, map[string]any{"id": f.ID, "path": "README.md"})
	if err != nil || r.(map[string]any)["mime"] != "text/markdown" {
		t.Fatalf("get with path: %v %v", r, err)
	}
}

// A path that leaves the folder is bad_request, field path: a .. or absolute one, or one through a link, to a file or a directory; a
// folder whose own directory is a link holds nothing.
func TestAFolderPathThatEscapesIsRefused(t *testing.T) {
	s, _, q := testStore(t)
	f, err := s.Folder("game")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(q, PutIn{Name: "a.txt", Mime: "text/plain", Bytes: 1, Data: []byte("a"), Folder: f.ID, Rel: "a.txt"}); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("s"), 0o600); err != nil {
		t.Fatal(err)
	}
	dir := s.Path(*f)
	if os.Symlink(outside, filepath.Join(dir, "out")) != nil || os.Symlink(filepath.Join(outside, "secret"), filepath.Join(dir, "s")) != nil {
		t.Fatal("symlink")
	}
	for _, rel := range []string{"../meta/" + f.ID + ".json", "/etc/hosts", filepath.Join(outside, "secret"), "./a.txt", "out/secret", "s", ""} {
		_, err := s.GetFile(f.ID, rel, 0)
		wantErr(t, err, "bad_request", "path", "")
	}
	got, err := s.Files(f.ID)
	if err != nil || len(got) != 1 || got[0].Path != "a.txt" {
		t.Fatalf("links are not listed: %+v %v", got, err)
	}

	if err := os.Rename(dir, dir+".real"); err != nil || os.Symlink(dir+".real", dir) != nil {
		t.Fatal("a linked folder", err)
	}
	_, err = s.GetFile(f.ID, "a.txt", 0)
	wantErr(t, err, "not_found", "", "")
	_, err = s.Files(f.ID)
	wantErr(t, err, "not_found", "", "")
}
