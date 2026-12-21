package attachments

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

// Roots are where an agent's named files may be read from (nil: anywhere, for the founder), since the daemon reads outside its sandbox.
func Roots(q db.Q, home, agent string, founder bool) ([]string, error) {
	if founder {
		return nil, nil
	}
	roots := []string{paths.AgentDir(home, agent), paths.ScratchRoot()}
	st, err := db.GetAgentState(q, agent)
	if err != nil {
		return nil, err
	}
	if st != nil && st.Worktree.String != "" {
		wt := st.Worktree.String
		if i := strings.Index(wt, "::"); i >= 0 { // the column may hold `<repo>::<path>`
			wt = wt[i+2:]
		}
		roots = append(roots, wt)
	}
	return roots, nil
}

// openUnder opens the regular file at path inside one of roots, false when it is in none. Links are resolved on both sides and the file is
// opened through its root, so neither a link nor one swapped in meanwhile leads outside. A nil file: in a root, but no file to read.
func openUnder(path string, roots []string) (*os.File, bool) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, false
	}
	for _, r := range roots {
		root, err := filepath.EvalSymlinks(r)
		if err != nil {
			continue
		}
		rel, ok := strings.CutPrefix(real, root+string(filepath.Separator))
		if !ok {
			continue
		}
		dir, err := os.OpenRoot(root)
		if err != nil {
			return nil, true
		}
		defer dir.Close()
		f, _ := openRegular(dir, rel)
		return f, true
	}
	return nil, false
}

// ReadUnder refuses a relative path, since the daemon's working folder is not the agent's.
func ReadUnder(p string, roots []string, max int64, what, field string) ([]byte, error) {
	if !filepath.IsAbs(p) {
		return nil, badParam("a "+what+" is named by its absolute path: "+p, field)
	}
	var f *os.File
	in := true
	if roots != nil {
		f, in = openUnder(p, roots)
	} else {
		f, _ = os.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0) // a FIFO must not hold the call
	}
	if !in {
		return nil, badParam(p+" is outside the places a "+what+" may be taken from: the agent's worktree, its folder and the scratch folder", field)
	}
	if f == nil {
		return nil, badParam("cannot read the "+what+" "+p, field)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, badParam(p+" is not a file", field)
	}
	if st.Size() > max {
		return nil, badParam(fmt.Sprintf("%s is over %d MiB", p, max>>20), field)
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(b)) > max {
		return nil, badParam("cannot read the "+what+" "+p, field)
	}
	return b, nil
}
