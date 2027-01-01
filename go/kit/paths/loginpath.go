package paths

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var loginPathMu sync.Mutex

// MergeLoginPath places absolute login-shell folders ahead of the current PATH.
func MergeLoginPath(value string) (bool, error) {
	if len(value) > 32768 {
		return false, errors.New("login path is too long")
	}
	loginPathMu.Lock()
	defer loginPathMu.Unlock()
	seen := map[string]bool{}
	var folders []string
	for _, folder := range filepath.SplitList(value) {
		if filepath.IsAbs(folder) && !seen[folder] {
			folders = append(folders, folder)
			seen[folder] = true
		}
	}
	if len(folders) == 0 {
		return false, errors.New("login path has no absolute folders")
	}
	current := os.Getenv("PATH")
	for _, folder := range filepath.SplitList(current) {
		if folder != "" && !seen[folder] {
			folders = append(folders, folder)
			seen[folder] = true
		}
	}
	merged := strings.Join(folders, string(os.PathListSeparator))
	if merged == current {
		return false, nil
	}
	return true, os.Setenv("PATH", merged)
}
