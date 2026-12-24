package housekeeping

import (
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

// ScratchCap is the most untracked bytes a landed folder may hold and still be rescued and removed: screenshots, logs and probe output,
// not a second project.
const ScratchCap = int64(50 << 20)

// onlyScratch is whether the folder at path has no tracked change (staged or not) and its untracked files, git's ignored ones apart, take
// at most ScratchCap bytes, none of them a directory (a nested repo) or changed within TempIdle (in use).
func onlyScratch(path string) bool {
	if st := gitrun.Run(path, "status", "--porcelain", "--untracked-files=no"); st.RC != 0 || strings.TrimSpace(st.Stdout) != "" {
		return false
	}
	ls := gitrun.Run(path, "ls-files", "--others", "--exclude-standard", "-z")
	if ls.RC != 0 {
		return false
	}
	var total int64
	for _, name := range strings.Split(ls.Stdout, "\x00") {
		if name == "" {
			continue
		}
		info, err := os.Lstat(filepath.Join(path, name))
		if err != nil {
			continue
		}
		if info.IsDir() || time.Since(info.ModTime()) < time.Duration(TempIdle)*time.Second { // a nested repo, or a file something still writes
			return false
		}
		if total += info.Size(); total > ScratchCap {
			return false
		}
	}
	return true
}
