package attachments

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadUnderRequiresDirectoryRoot(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "files")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	const name, contents = "note.txt", "attachment fixture"
	if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}

	aliases := t.TempDir()
	parentAlias := filepath.Join(aliases, "parent")
	if err := os.Symlink(parent, parentAlias); err != nil {
		t.Fatal(err)
	}
	rootThroughParent := filepath.Join(parentAlias, "files")
	got, err := ReadUnder(filepath.Join(rootThroughParent, name), []string{rootThroughParent}, 1024, "file", "files")
	if err != nil || string(got) != contents {
		t.Fatalf("read through parent alias: got %q, err %v", got, err)
	}

	rootAlias := filepath.Join(aliases, "files")
	if err := os.Symlink(root, rootAlias); err != nil {
		t.Fatal(err)
	}
	got, err = ReadUnder(filepath.Join(rootAlias, name), []string{rootAlias}, 1024, "file", "files")
	wantErr(t, err, "bad_request", "files", "")
	if got != nil {
		t.Fatal("read returned bytes for a symlink root")
	}
}
