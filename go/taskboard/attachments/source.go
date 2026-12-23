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
	"github.com/handline/handline/go/protocol/rpc"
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

// openUnder opens a regular file through a pinned attachment root. A root's parent may resolve through links, but the root itself
// must be a directory. A nil file with true means the path is inside a root but there is no file to read.
func openUnder(path string, roots []string) (*os.File, bool) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, false
	}
	for _, configured := range roots {
		configured = filepath.Clean(configured)
		parent, err := filepath.EvalSymlinks(filepath.Dir(configured))
		if err != nil {
			continue
		}
		root := filepath.Join(parent, filepath.Base(configured))
		rel, ok := strings.CutPrefix(real, root+string(filepath.Separator))
		if !ok {
			continue
		}
		dir := openDirectory(root)
		if dir == nil {
			continue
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
		return nil, rpc.BadParam("a "+what+" is named by its absolute path: "+p, field)
	}
	var f *os.File
	in := true
	if roots != nil {
		f, in = openUnder(p, roots)
	} else {
		f, _ = os.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0) // a FIFO must not hold the call
	}
	if !in {
		return nil, rpc.BadParam(p+" is outside the places a "+what+" may be taken from: the agent's worktree, its folder and the scratch folder", field)
	}
	if f == nil {
		return nil, rpc.BadParam("cannot read the "+what+" "+p, field)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, rpc.BadParam(p+" is not a file", field)
	}
	if st.Size() > max {
		return nil, rpc.BadParam(fmt.Sprintf("%s is over %d MiB", p, max>>20), field)
	}
	b, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil || int64(len(b)) > max {
		return nil, rpc.BadParam("cannot read the "+what+" "+p, field)
	}
	return b, nil
}
