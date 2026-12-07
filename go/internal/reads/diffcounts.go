package reads

import (
	"strings"

	"github.com/handline/handline/go/internal/fileon"
)

// fileCount is one file's lines added and removed, as git's numstat counts them; a binary file counts none and says so.
type fileCount struct {
	path           string
	added, deleted int64
	binary         bool
}

func (f fileCount) row() map[string]any {
	return map[string]any{"path": f.path, "added": f.added, "deleted": f.deleted, "binary": f.binary}
}

func countRows(fs []fileCount) []any {
	out := make([]any, len(fs))
	for i, f := range fs {
		out[i] = f.row()
	}
	return out
}

// numstatZ reads `git diff --numstat -z`: each file under the path it has after the change, a rename's too.
func numstatZ(stat string) []fileCount {
	var out []fileCount
	parts := strings.Split(stat, "\x00")
	for i := 0; i < len(parts); i++ {
		head := parts[i]
		if head == "" {
			continue
		}
		a, rest, _ := strings.Cut(head, "\t")
		d, name, _ := strings.Cut(rest, "\t")
		// A rename is "added\tdeleted\t", then the old path and the new one as fields of their own.
		if name == "" && i+2 < len(parts) && strings.Count(head, "\t") == 2 {
			name, i = parts[i+2], i+2
		}
		out = append(out, fileCount{path: name, added: countOf(a), deleted: countOf(d), binary: a == "-"})
	}
	return out
}

// maxCounted is the largest untracked file whose lines are counted: the diff is read again while it is open, and a larger one would be
// read whole each time. It counts none, as it is not drawn either.
const maxCounted = 1 << 20

// untrackedCount is the numstat git gives file, which it does not track, as a new file: every line added, or binary. It is counted on
// the machine the worktree is on rather than by a git run per file; size is its size as listed, and one over maxCounted is not read.
func untrackedCount(t fileon.Tree, file string, size int64) fileCount {
	c := fileCount{path: file}
	if size > maxCounted {
		return c
	}
	n, err := t.Count(file, maxCounted)
	if err != nil {
		return c
	}
	c.added, c.binary = n.Added, n.Binary
	return c
}
