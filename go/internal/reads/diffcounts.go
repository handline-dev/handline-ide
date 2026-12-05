package reads

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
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

const (
	// binarySniff is how much of a file git reads to call it binary, as it does when a NUL byte is in it.
	binarySniff = 8000
	// maxCounted is the largest untracked file whose lines are counted: the diff is read again while it is open, and a larger one
	// would be read whole each time. It counts none, as it is not drawn either.
	maxCounted = 1 << 20
)

// untrackedCount is the numstat git gives file, which it does not track, as a new file: every line added, or binary. It is read here in
// pieces rather than by a git run per file.
func untrackedCount(root, file string) fileCount {
	c := fileCount{path: file}
	f, err := os.Open(filepath.Join(root, file))
	if err != nil {
		return c
	}
	if st, err := f.Stat(); err != nil || st.Size() > maxCounted {
		f.Close()
		return c
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 64<<10)
	if head, _ := r.Peek(binarySniff); bytes.IndexByte(head, 0) >= 0 {
		c.binary = true
		return c
	}
	buf := make([]byte, 64<<10)
	last := byte('\n') // an empty file has no last line to count
	for {
		n, err := r.Read(buf)
		if n > 0 {
			c.added += int64(bytes.Count(buf[:n], []byte{'\n'}))
			last = buf[n-1]
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return fileCount{path: file}
		}
	}
	if last != '\n' { // a last line with no line break after it is a line too
		c.added++
	}
	return c
}
