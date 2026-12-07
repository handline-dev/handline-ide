package fileon_test

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/fileon"
	"github.com/handline/handline/go/internal/fileon/fileontest"
)

// A folder on another machine is read and written there, in pieces past what one call carries, the same as one here.
func TestAFolderOnAnotherMachineIsReadAndWrittenThere(t *testing.T) {
	dir := t.TempDir()
	away := fileontest.Place(t, dir)
	big := bytes.Repeat([]byte("0123456789abcdef"), fileon.Chunk/16*2+5)
	if err := os.WriteFile(filepath.Join(dir, "big.txt"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	here, err := fileon.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer here.Close()
	there, err := fileon.Open(fileontest.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer there.Close()

	for _, max := range []int64{10, fileon.Chunk, int64(len(big)), int64(len(big)) + 1} {
		want, wantInfo, err := here.Read("big.txt", max)
		got, info, gerr := there.Read("big.txt", max)
		if err != nil || gerr != nil || !bytes.Equal(got, want) || !info.Same(wantInfo) || info.Links != 1 {
			t.Fatalf("max %d: read %d bytes %v, here %d %v", max, len(got), gerr, len(want), err)
		}
	}
	h1, _ := here.Hash("big.txt")
	if h2, err := there.Hash("big.txt"); err != nil || h1 != h2 || h1 == "" {
		t.Fatalf("the hash there: %q %v", h2, err)
	}
	infos, err := there.LstatAll([]string{"big.txt", "missing", "."})
	if err != nil || len(infos) != 3 || infos[0] == nil || infos[0].Size != int64(len(big)) || infos[1] != nil || infos[2] == nil || !infos[2].Mode.IsDir() {
		t.Fatalf("lstat all: %v", infos)
	}
	if real, err := fileon.Real(fileontest.Root + "/big.txt"); err != nil || real != fileontest.Root+"/big.txt" {
		t.Fatalf("real there: %q %v", real, err)
	}
	if _, _, err := there.Read("../outside", 10); err == nil {
		t.Fatal("a path out of the folder is read")
	}
	if away.Files.Load() == 0 {
		t.Fatal("nothing went to the other machine")
	}
	if _, err := fileon.Open(fileontest.Off + "/x"); err == nil || err.Error() != fileontest.Offline {
		t.Fatalf("offline: %v", err)
	}
	if _, err := fileon.Open(fileontest.Root + "/gone"); err == nil || !errors.Is(err, fs.ErrNotExist) || fileon.IsUnreachable(err) {
		t.Fatalf("a folder not there: %v", err)
	}
	away.Silent.Store(true)
	if _, _, err := there.Read("big.txt", 10); !fileon.IsUnreachable(err) {
		t.Fatalf("no answer: %v", err)
	}
}

// A write there goes in pieces to a file beside it, renamed over it at the end; one that fails leaves no piece behind.
func TestAFileOnAnotherMachineIsWrittenThere(t *testing.T) {
	dir := t.TempDir()
	fileontest.Place(t, dir)
	there, err := fileon.Open(fileontest.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer there.Close()

	old := time.Now().Add(-2 * time.Hour)
	for _, n := range []string{".new.md.123.tmp", ".new.md.old.tmp", ".new.md.456.tmp", ".other.md.789.tmp"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if n != ".new.md.456.tmp" {
			if err := os.Chtimes(filepath.Join(dir, n), old, old); err != nil {
				t.Fatal(err)
			}
		}
	}
	body := append(bytes.Repeat([]byte("x"), fileon.Chunk), "tail"...)
	if err := there.Replace("new.md", body, 0o640); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "new.md")); !bytes.Equal(b, body) {
		t.Fatalf("written there: %d bytes", len(b))
	}
	if fi, _ := os.Stat(filepath.Join(dir, "new.md")); fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode %v", fi.Mode())
	}
	for n, kept := range map[string]bool{".new.md.123.tmp": false, ".new.md.old.tmp": true, ".new.md.456.tmp": true, ".other.md.789.tmp": true} {
		if _, err := os.Stat(filepath.Join(dir, n)); (err == nil) != kept {
			t.Fatalf("%s kept %v: only an old piece of a write of the same file goes", n, err == nil)
		}
		if kept {
			os.Remove(filepath.Join(dir, n))
		}
	}
	if err := there.Replace("empty.md", nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(filepath.Join(dir, "empty.md")); err != nil || fi.Size() != 0 {
		t.Fatalf("an empty file: %v", err)
	}
	if err := there.Replace("no/such/dir.md", body, 0o644); err == nil {
		t.Fatal("a write into a folder that is not there")
	}
	if err := os.Mkdir(filepath.Join(dir, "folder.md"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := there.Replace("folder.md", body, 0o644); err == nil {
		t.Fatal("a write over a folder")
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 3 {
		t.Fatalf("a piece left behind: %v", entries)
	}
}

// A file's lines are counted there, as here: a file over the cap is not, and one with a NUL byte is binary.
func TestAFileOnAnotherMachineIsCountedThere(t *testing.T) {
	dir := t.TempDir()
	fileontest.Place(t, dir)
	if err := os.WriteFile(filepath.Join(dir, "nul.bin"), []byte("a\x00b\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	here, err := fileon.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer here.Close()
	there, err := fileon.Open(fileontest.Root)
	if err != nil {
		t.Fatal(err)
	}
	defer there.Close()
	if err := os.WriteFile(filepath.Join(dir, "lines.txt"), []byte("a\nb\nc"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		rel  string
		max  int64
		want fileon.Lines
	}{{"lines.txt", 100, fileon.Lines{Added: 3}}, {"lines.txt", 2, fileon.Lines{}}, {"nul.bin", 100, fileon.Lines{Binary: true}}} {
		got, err := there.Count(c.rel, c.max)
		want, _ := here.Count(c.rel, c.max)
		if err != nil || got != c.want || want != c.want {
			t.Fatalf("count %s up to %d: %+v %v, here %+v", c.rel, c.max, got, err, want)
		}
	}
}
