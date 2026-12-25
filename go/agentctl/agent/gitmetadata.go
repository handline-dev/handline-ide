package agent

import "path/filepath"

// GitMetadata are the files and folders of the git directories dirs a session may not write, as git reads them later outside it: the
// settings, hooks and info that make it run a program, and the links between a worktree and its repository. A "" names none.
func GitMetadata(dirs ...string) (files, folders []string) {
	for _, dir := range dirs {
		if dir == "" {
			continue
		}
		files = append(files, filepath.Join(dir, "config"), filepath.Join(dir, "config.worktree"), filepath.Join(dir, "commondir"), filepath.Join(dir, "gitdir"))
		folders = append(folders, filepath.Join(dir, "hooks"), filepath.Join(dir, "info"))
	}
	return files, folders
}

// ClaudeSettings is the shared settings file of the home that every claude session reads, whose hooks run outside its sandbox.
func ClaudeSettings(home string) string {
	return filepath.Join(home, "shared", ".claude", "settings.json")
}
