package reads

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The counts worktree.diff sends are of the comparison it shows: against base they take in the branch's commits, against head only
// the uncommitted work, and an untracked file counts every line as added (one with no line break at its end too) or is binary.
func TestTheDiffsFileCountsAreOfTheComparisonShown(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	prAgent(t, e, "wc", "")
	dir, git := agentGit(t, e, "wc")
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("a.txt", "one\ntwo\n")
	write("old name.txt", strings.Repeat("kept\n", 20))
	git("add", ".")
	git("commit", "-q", "-m", "base")
	git("checkout", "-q", "-b", "feat")
	write("committed.txt", "x\ny\n")
	git("add", ".")
	git("commit", "-q", "-m", "on the branch")
	write("a.txt", "one\nTWO\nthree\n")
	git("mv", "old name.txt", "new name.txt")
	write("loose.txt", "p\nq\nr")
	write("blob.bin", "a\x00b\n")
	write("empty.txt", "")
	counts := func(against string) map[string]fileCount {
		t.Helper()
		got := diffOf(t, e, dir)(map[string]any{"against": against})
		out := map[string]fileCount{}
		for _, r := range got["files"].([]any) {
			m := r.(map[string]any)
			out[m["path"].(string)] = fileCount{path: m["path"].(string), added: m["added"].(int64), deleted: m["deleted"].(int64), binary: m["binary"].(bool)}
		}
		return out
	}
	head := map[string]fileCount{
		"a.txt":        {path: "a.txt", added: 2, deleted: 1},
		"new name.txt": {path: "new name.txt"},
		"loose.txt":    {path: "loose.txt", added: 3},
		"blob.bin":     {path: "blob.bin", binary: true},
		"empty.txt":    {path: "empty.txt"},
	}
	if got := counts("head"); !reflect.DeepEqual(got, head) {
		t.Fatalf("against head:\n got %v\nwant %v", got, head)
	}
	base := map[string]fileCount{"committed.txt": {path: "committed.txt", added: 2}}
	for k, v := range head {
		base[k] = v
	}
	if got := counts("base"); !reflect.DeepEqual(got, base) {
		t.Fatalf("against base:\n got %v\nwant %v", got, base)
	}
	one := diffOf(t, e, dir)(map[string]any{"file": "loose.txt"})["files"].([]any)
	if len(one) != 1 || one[0].(map[string]any)["added"] != int64(3) {
		t.Fatalf("one untracked file asked for: %v", one)
	}
}

func TestNumstatZReadsARenameUnderItsNewPath(t *testing.T) {
	got := numstatZ("1\t2\ta.txt\x00-\t-\tbin\x000\t0\t\x00old name\x00new name\x00")
	want := []fileCount{{path: "a.txt", added: 1, deleted: 2}, {path: "bin", binary: true}, {path: "new name"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// A file larger than the reader's buffer is counted in pieces, to the same number.
func TestAnUntrackedFileIsCountedPastTheReadersBuffer(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "big.txt"), []byte(strings.Repeat("line of text\n", 50_000)+"tail"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := untrackedCount(dir, "big.txt"); got.added != 50_001 || got.binary {
		t.Fatalf("got %+v", got)
	}
	if err := os.WriteFile(filepath.Join(dir, "huge.txt"), []byte(strings.Repeat("x\n", maxCounted/2+1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := untrackedCount(dir, "huge.txt"); got != (fileCount{path: "huge.txt"}) {
		t.Fatalf("a file over the cap is not read: %+v", got)
	}
	if got := untrackedCount(dir, "missing.txt"); got != (fileCount{path: "missing.txt"}) {
		t.Fatalf("a file gone before it is read counts nothing: %+v", got)
	}
}
