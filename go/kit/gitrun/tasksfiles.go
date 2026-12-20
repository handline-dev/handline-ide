package gitrun

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// FilesOfTasks are the paths changed by repo's commits landed on its default branch that are each task's recorded commits (recorded, by
// task; Matched), read in one git log; a task none of whose commits landed is left out.
func FilesOfTasks(repo string, recorded map[int64][]AuthoredCommit) (map[int64][]string, error) {
	out := map[int64][]string{}
	var all []AuthoredCommit
	var taskOf []int64
	for tid, cs := range recorded {
		for _, c := range cs {
			all, taskOf = append(all, c), append(taskOf, tid)
		}
	}
	if len(all) == 0 {
		return out, nil
	}
	b := BaseOf(repo)
	if b.Ref() == "" {
		return nil, fmt.Errorf("%s has no %s branch", repo, b.Branch)
	}
	found, err := Find(repo, all, b.full(b.Ref())) // the commits alone, then the files of those: no file list read for any other
	if err != nil || len(found) == 0 {
		return out, err
	}
	tasksOf := map[string][]int64{}
	args := []string{"--no-optional-locks", "-c", "core.quotePath=false", "show", "--no-renames", "--name-only", "--format=%x1e%H"}
	for _, c := range found {
		args = append(args, c.SHA)
		for _, r := range c.Of {
			if !slices.Contains(tasksOf[c.SHA], taskOf[r]) {
				tasksOf[c.SHA] = append(tasksOf[c.SHA], taskOf[r])
			}
		}
	}
	r := RunTimeout(repo, 20*time.Second, args...)
	if r.RC != 0 {
		return nil, fmt.Errorf("git show in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	seen := map[int64]map[string]bool{}
	for _, c := range strings.Split(r.Stdout, "\x1e")[1:] {
		sha, files, _ := strings.Cut(c, "\n")
		for _, tid := range tasksOf[strings.TrimSpace(sha)] {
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
