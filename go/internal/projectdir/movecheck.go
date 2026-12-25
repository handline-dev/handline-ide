package projectdir

import (
	"fmt"
	"path/filepath"
	"slices"
)

// checkAsked refuses a manifest a source answered that is not of the move asked of it: its folders are not folders, a repository or
// worktree of it is none of theirs, or it calls cloned a folder not in cloned. The target makes every path a manifest names, so a
// source is not taken at its word for them.
func (m Manifest) checkAsked(folders, cloned []string) error {
	if len(m.Folders) != len(folders) {
		return fmt.Errorf("it names %d folders, not the %d asked for", len(m.Folders), len(folders))
	}
	for i, f := range folders {
		if filepath.Clean(m.Folders[i]) != filepath.Clean(f) {
			return fmt.Errorf("it names %s, which was not asked for", m.Folders[i])
		}
	}
	seen := map[string]bool{}
	for _, r := range m.Repos {
		if !slices.Contains(m.Folders, r.Folder) || seen[r.Folder] {
			return fmt.Errorf("it names the repository %s, which is no folder asked for or is named twice", r.Folder)
		}
		seen[r.Folder] = true
		if r.Cloned != slices.Contains(cloned, r.Folder) {
			return fmt.Errorf("it says %s was cloned on the target when it was not, or the other way", r.Folder)
		}
	}
	for _, w := range m.Worktrees {
		inside := insideOne(w.Path, m.Folders)
		if !slices.Contains(m.Folders, w.Of) || w.Inside != inside || !inside && !besideOne(w.Path, m.Folders) {
			return fmt.Errorf("it names the worktree %s, which is not in the folders asked for or their agents' worktrees", w.Path)
		}
	}
	return nil
}

// insideOne is whether path is one of folders or inside one.
func insideOne(path string, folders []string) bool {
	return slices.ContainsFunc(folders, func(f string) bool { return Within(path, f) })
}

// besideOne is whether path is in the agents' worktrees beside one of folders.
func besideOne(path string, folders []string) bool {
	return slices.ContainsFunc(folders, func(f string) bool { return Within(path, f+".worktrees.noindex") || Within(path, f+".worktrees") })
}
