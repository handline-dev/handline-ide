package gitrun

import (
	"strings"
	"testing"
)

func linesRepo(t *testing.T, name, text string) (dir, sha string) {
	t.Helper()
	dir = repo(t)
	write(t, dir, name, text)
	tgit(t, dir, "commit", "-q", "-m", "seed")
	return dir, tgit(t, dir, "rev-parse", "HEAD")
}

// A page of a committed file is its lines from..to, the file's total, and where the page stopped.
func TestLinesAreAPageOfACommittedFile(t *testing.T) {
	dir, sha := linesRepo(t, "a.txt", "one\ntwo\nthree\nfour")
	got, err := Lines(dir, sha, "a.txt", 2, 3)
	if err != nil || strings.Join(got.Lines, ",") != "two,three" || got.Total != 4 || got.From != 2 || got.To != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	got, err = Lines(dir, sha, "a.txt", 4, 0)
	if err != nil || strings.Join(got.Lines, ",") != "four" || got.Total != 4 || got.To != 4 {
		t.Fatalf("a last line without a newline counts: %+v %v", got, err)
	}
	got, err = Lines(dir, sha, "a.txt", 9, 12)
	if err != nil || len(got.Lines) != 0 || got.Total != 4 || got.To != 8 {
		t.Fatalf("past the end: %+v %v", got, err)
	}
}

// The page stops at 2000 lines and says where, and the total still counts the whole file.
func TestLinesStopAtTheLineCap(t *testing.T) {
	dir, sha := linesRepo(t, "a.txt", lines(2500, "x"))
	got, err := Lines(dir, sha, "a.txt", 1, 0)
	if err != nil || len(got.Lines) != LinesMax || got.To != LinesMax || got.Total != 2500 {
		t.Fatalf("%d %+v %v", len(got.Lines), got, err)
	}
}

// The page stops at 512 KiB of line bytes; one line past that on its own is refused, not cut.
func TestLinesStopAtTheByteCapAndRefuseALongLine(t *testing.T) {
	long := strings.Repeat("y", 100<<10)
	dir, sha := linesRepo(t, "a.txt", strings.Repeat(long+"\n", 8))
	got, err := Lines(dir, sha, "a.txt", 1, 0)
	if err != nil || len(got.Lines) != 5 || got.To != 5 || got.Total != 8 {
		t.Fatalf("%d %+v %v", len(got.Lines), got.To, err)
	}
	dir, sha = linesRepo(t, "b.txt", "a\n"+strings.Repeat("z", LinesMaxBytes+1)+"\nc\n")
	if _, err := Lines(dir, sha, "b.txt", 2, 2); err == nil || !strings.Contains(err.Error(), "line 2 is too long") {
		t.Fatalf("%v", err)
	}
	if got, err := Lines(dir, sha, "b.txt", 3, 3); err != nil || got.Total != 3 || got.Lines[0] != "c" {
		t.Fatalf("a long line outside the page is only counted: %+v %v", got, err)
	}
}

// A commit that is not a full id, a path that is not inside the repository, or a file not there is refused.
func TestLinesRefuseWhatIsNotAFileOfACommit(t *testing.T) {
	dir, sha := linesRepo(t, "a.txt", "a\n")
	for _, c := range []struct{ commit, path string }{{"HEAD", "a.txt"}, {"--help", "a.txt"}, {sha, "../a.txt"}, {sha, "./a.txt"}, {sha, "nope.txt"}} {
		if _, err := Lines(dir, c.commit, c.path, 1, 0); err == nil {
			t.Fatalf("%+v read", c)
		}
	}
}

// On another machine the page is read there.
func TestLinesOnAnotherMachineAreReadThere(t *testing.T) {
	here, sha := linesRepo(t, "a.txt", "a\nb\n")
	there := &away{repo: here}
	defer Place(func(dir string) (Machine, error) {
		if strings.HasPrefix(dir, "/away") {
			return there, nil
		}
		return nil, nil
	})()
	got, err := Lines("/away", sha, "a.txt", 2, 2)
	if err != nil || len(got.Lines) != 1 || got.Lines[0] != "b" || len(there.asked) != 1 {
		t.Fatalf("%+v %v %v", got, err, there.asked)
	}
}
