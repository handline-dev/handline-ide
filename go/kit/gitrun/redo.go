package gitrun

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Redo is a commit of a task that removes or rewrites lines an earlier commit of the same task added in the same range: Lines of them,
// in Path.
type Redo struct {
	Task           int64
	Later, Earlier string
	Path           string
	Lines          int
}

// Line is the redo as a refusal names it.
func (r Redo) Line() string {
	return fmt.Sprintf("%s rewrites %d lines %s added in %s", short(r.Later), r.Lines, short(r.Earlier), r.Path)
}

// everyCommit asks Commits for the commits a merge brings in too.
const everyCommit = true

// TasksOf are the tasks whose recorded change holds each of keys (a commit's AuthorKey); a key no task's change holds is left out.
type TasksOf func(keys []AuthorKey) (map[AuthorKey][]int64, error)

// Redos are the redos of base..tip, by task and then commit, oldest first; a commit is of the tasks tasksOf gives for its author key.
// Merges are skipped, and so is a file no earlier commit of the same task touched: two commits of one task that touch one file in
// different places pass, and so do two tasks that rewrite each other's lines. Whose a line is, is what git blame says of the commit's
// parent.
func Redos(repo, base, tip string, tasksOf TasksOf) ([]Redo, error) {
	commits, err := Commits(repo, base, tip, everyCommit)
	if err != nil {
		return nil, err
	}
	keys := make([]AuthorKey, 0, len(commits))
	for _, c := range commits {
		if !c.Merge {
			keys = append(keys, c.Key)
		}
	}
	of, err := tasksOf(keys)
	if err != nil {
		return nil, err
	}
	var order []int64
	byTask := map[int64][]string{}
	for _, c := range commits {
		if c.Merge {
			continue
		}
		for _, t := range of[c.Key] {
			if _, seen := byTask[t]; !seen {
				order = append(order, t)
			}
			if !slices.Contains(byTask[t], c.SHA) {
				byTask[t] = append(byTask[t], c.SHA)
			}
		}
	}
	touched := map[string][]string{}
	filesOf := func(sha string) ([]string, error) {
		if fs, ok := touched[sha]; ok {
			return fs, nil
		}
		r := RunTimeout(repo, 20*time.Second, "--no-optional-locks", "diff-tree", "-r", "-z", "--no-commit-id", "--no-renames", "--name-only", sha)
		if r.RC != 0 {
			return nil, fmt.Errorf("git diff-tree %s in %s: %s", short(sha), repo, strings.TrimSpace(r.Stderr))
		}
		fs := strings.FieldsFunc(r.Stdout, func(c rune) bool { return c == 0 })
		touched[sha] = fs
		return fs, nil
	}
	var out []Redo
	for _, t := range order {
		shas := byTask[t]
		seen := map[string]bool{}
		for i, sha := range shas {
			fs, err := filesOf(sha)
			if err != nil {
				return nil, err
			}
			for _, f := range fs {
				if !seen[f] {
					continue
				}
				counts, err := blamedTo(repo, base, sha, f, shas[:i])
				if err != nil {
					return nil, err
				}
				for _, earlier := range shas[:i] {
					if n := counts[earlier]; n > 0 {
						out = append(out, Redo{Task: t, Later: sha, Earlier: earlier, Path: f, Lines: n})
					}
				}
			}
			for _, f := range fs {
				seen[f] = true
			}
		}
	}
	return out, nil
}

// blamedTo is how many of the lines commit sha removes or rewrites in path git blame gives to each of earlier. Blame looks no further back
// than base, and path is a name, never a pattern.
func blamedTo(repo, base, sha, path string, earlier []string) (map[string]int, error) {
	d := RunTimeout(repo, 20*time.Second, "--no-optional-locks", "--literal-pathspecs", "diff", "-U0", "--no-renames", "--no-color", "--no-ext-diff", sha+"^", sha, "--", path)
	if d.RC != 0 {
		return nil, fmt.Errorf("git diff %s -- %s in %s: %s", short(sha), path, repo, strings.TrimSpace(d.Stderr))
	}
	args := []string{"--no-optional-locks", "--literal-pathspecs", "blame", "--porcelain", "--ignore-revs-file="}
	for _, l := range strings.Split(d.Stdout, "\n") {
		if start, n, ok := oldRange(l); ok && n > 0 {
			args = append(args, "-L", fmt.Sprintf("%d,+%d", start, n))
		}
	}
	if len(args) == 5 {
		return nil, nil
	}
	b := RunTimeout(repo, 20*time.Second, append(args, base+".."+sha+"^", "--", path)...)
	if b.RC != 0 {
		return nil, fmt.Errorf("git blame %s^ -- %s in %s: %s", short(sha), path, repo, strings.TrimSpace(b.Stderr))
	}
	counts := map[string]int{}
	for _, l := range strings.Split(b.Stdout, "\n") {
		if from, _, ok := strings.Cut(l, " "); ok && len(from) >= 40 && strings.Trim(from, "0123456789abcdef") == "" && slices.Contains(earlier, from) {
			counts[from]++
		}
	}
	return counts, nil
}

// oldRange is the old side of a hunk header "@@ -a,n +b,m @@": its first line and count, a missing count being 1.
func oldRange(header string) (start, n int, ok bool) {
	rest, found := strings.CutPrefix(header, "@@ -")
	if !found {
		return 0, 0, false
	}
	old, _, _ := strings.Cut(rest, " ")
	a, c, hasCount := strings.Cut(old, ",")
	start, err := strconv.Atoi(a)
	if err != nil {
		return 0, 0, false
	}
	n = 1
	if hasCount {
		if n, err = strconv.Atoi(c); err != nil {
			return 0, 0, false
		}
	}
	return start, n, true
}
