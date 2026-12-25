package projectdir

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// The marks a move's temporary folders carry in their names: each is followed by the pid of the process that made it, so a folder whose
// process is gone is known for what it is (tempName).
const (
	stagedMark = ".moving-" // a folder beside a project's path that holds what arrives, renamed into place once whole
	cloneMark  = ".clone-"  // a folder beside a project's path that git clones into
	bundleMark = "handline-move-"
)

// tempName is the pattern of a temporary folder made now: the mark and this process's pid, then the random part os.MkdirTemp adds.
func tempName(prefix, mark string) string {
	return prefix + mark + strconv.Itoa(os.Getpid()) + "-"
}

// tempOwner is the pid in a temporary folder's name, after the mark; 0 for a name from before the pid was written in.
func tempOwner(name, mark string) int {
	_, rest, found := strings.Cut(name, mark)
	if !found {
		return 0
	}
	digits, _, dashed := strings.Cut(rest, "-")
	pid, err := strconv.Atoi(digits)
	if !dashed || err != nil {
		return 0
	}
	return pid
}

// alive says whether process pid exists: this one always does.
func alive(pid int) bool {
	if pid == os.Getpid() {
		return true
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

// Reap removes the temporary folders a move left when the process that made them died: those beside the paths in dirs (a folder staged
// or cloned into) and the move bundles in the machine's temp folder, none younger than idle (what a live stream may still use is
// younger, and a live process's own are never taken). It answers the paths it removed.
func Reap(dirs []string, idle time.Duration, now time.Time) []string {
	var removed []string
	reap := func(dir string, marks ...string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, e := range entries {
			for _, mark := range marks {
				if !strings.Contains(e.Name(), mark) || !e.IsDir() || (mark != bundleMark && !strings.HasPrefix(e.Name(), ".")) {
					continue
				}
				info, err := e.Info()
				if err != nil || now.Sub(info.ModTime()) < idle {
					break
				}
				if pid := tempOwner(e.Name(), mark); pid != 0 && alive(pid) {
					break
				}
				path := filepath.Join(dir, e.Name())
				if os.RemoveAll(path) == nil {
					removed = append(removed, path)
				}
				break
			}
		}
	}
	seen := map[string]bool{}
	for _, d := range dirs {
		if d = filepath.Clean(d); filepath.IsAbs(d) && !seen[d] {
			seen[d] = true
			reap(d, stagedMark, cloneMark)
		}
	}
	reap(os.TempDir(), bundleMark)
	return removed
}

// reapDirs reads the folders reap is asked to look in: a list of absolute paths, possibly empty.
func reapDirs(given any) ([]string, error) {
	switch list := given.(type) {
	case []string:
		return list, nil
	case []any:
		out := make([]string, 0, len(list))
		for _, v := range list {
			s, ok := v.(string)
			if !ok || !filepath.IsAbs(s) {
				return nil, refuse("dirs", "dirs is a list of absolute paths")
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, refuse("dirs", "dirs is a list of absolute paths")
}
