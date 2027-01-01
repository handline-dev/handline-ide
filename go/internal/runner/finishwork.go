package runner

import (
	"path/filepath"

	"github.com/handline/handline/go/kit/gitrun"
)

// finishWork takes a named branch's exact commit once, independently of the worktree's HEAD.
func finishWork(folder, named string, git func(...string) (string, error)) map[string]any {
	if named != "" && gitrun.PlainBranch(named) {
		common, err := git("-C", folder, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if err == nil && common != "" {
			sha, _ := git("-C", folder, "rev-parse", "--verify", "--quiet", "refs/heads/"+named+"^{commit}")
			return map[string]any{"branch": named, "sha": sha, "repo": filepath.Dir(common)}
		}
	}
	sha, err := git("-C", folder, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil || sha == "" {
		return nil
	}
	branch, _ := git("-C", folder, "symbolic-ref", "--short", "-q", "HEAD")
	return map[string]any{"branch": branch, "sha": sha}
}
