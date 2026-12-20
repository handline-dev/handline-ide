package gitrun

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// FilesOfTasks are the paths changed by repo's commits landed on its default branch that are each task's recorded commits, found by
// their AuthorKey (keys, by task), read in one git log; a task none of whose commits landed is left out.
func FilesOfTasks(repo string, keys map[int64][]AuthorKey) (map[int64][]string, error) {
	out := map[int64][]string{}
	tasksOf := map[AuthorKey][]int64{}
	var all []AuthorKey
	for tid, ks := range keys {
		for _, k := range ks {
			tasksOf[k] = append(tasksOf[k], tid)
			all = append(all, k)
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
	args := []string{"--no-optional-locks", "-c", "core.quotePath=false", "show", "--no-renames", "--name-only", "--format=%x1e%at%x1f%ae"}
	for _, c := range found {
		args = append(args, c.SHA)
	}
	r := RunTimeout(repo, 20*time.Second, args...)
	if r.RC != 0 {
		return nil, fmt.Errorf("git show in %s: %s", repo, strings.TrimSpace(r.Stderr))
	}
	seen := map[int64]map[string]bool{}
	for _, c := range strings.Split(r.Stdout, "\x1e")[1:] {
		head, files, _ := strings.Cut(c, "\n")
		at, email, _ := strings.Cut(head, "\x1f")
		date, _ := strconv.ParseInt(at, 10, 64)
		for _, tid := range tasksOf[AuthorKey{date, email}] {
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
