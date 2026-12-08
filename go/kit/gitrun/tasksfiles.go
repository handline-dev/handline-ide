package gitrun

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FilesOfTasks are the paths changed by repo's commits that name each of tids (Names), landed on its default branch (a commit
// on another branch can name any task), read in one git log; a task no commit names is left out.
func FilesOfTasks(repo string, tids []int64) (map[int64][]string, error) {
	out := map[int64][]string{}
	if len(tids) == 0 {
		return out, nil
	}
	args := []string{"--no-optional-locks", "-c", "core.quotePath=false", "log", "--no-merges", "-F", "--format=%x1e%s", "--name-only", "--no-renames"}
	for _, tid := range tids {
		args = append(args, "--grep=T"+strconv.FormatInt(tid, 10))
	}
	b := BaseOf(repo)
	if b.Ref() == "" {
		return nil, fmt.Errorf("%s has no %s branch", repo, b.Branch)
	}
	args = append(args, b.full(b.Ref()), "--")
	r := RunTimeout(repo, 20*time.Second, args...)
	if r.RC != 0 {
		return nil, fmt.Errorf("git log in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	want := map[int64]bool{}
	for _, tid := range tids {
		want[tid] = true
	}
	seen := map[int64]map[string]bool{}
	for _, c := range strings.Split(r.Stdout, "\x1e")[1:] {
		subject, files, _ := strings.Cut(c, "\n")
		for _, tid := range NamedTasks(subject) {
			if !want[tid] {
				continue
			}
			if seen[tid] == nil {
				seen[tid] = map[string]bool{}
			}
			for _, p := range strings.Split(files, "\n") {
				if p = strings.TrimSpace(p); p != "" && !seen[tid][p] {
					seen[tid][p] = true
					out[tid] = append(out[tid], p)
				}
			}
		}
	}
	return out, nil
}
