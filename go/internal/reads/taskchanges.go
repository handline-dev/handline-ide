package reads

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// maxChangesBytes caps task.changes' diff text; the files past it are named in left_out.
const maxChangesBytes = 2 << 20

var hexSHA = regexp.MustCompile(`^[0-9a-f]{4,64}$`)

// changedFile is one file of a diff with its line counts; a binary file counts 0 and says so.
type changedFile struct {
	repo, path     string
	added, deleted int
	binary         bool
	section        string // its part of the unified diff
	sections       []changeSection
}

type changeSection struct {
	Repo   string `json:"repo"`
	Path   string `json:"path"`
	Commit string `json:"commit"`
}

// taskCommit is one commit of the task's recorded change, as found again (gitrun.Matched).
type taskCommit struct {
	root           string
	sha, subject   string
	parents        []string
	at             int64
	seq            int    // topological place, landed first: the tie-break within one second
	branch         string // the repo's default branch
	landed         bool   // on branch
	agent          string
	files          []changedFile
	added, deleted int
}

// fileKey names a file across the task's repos: a path alone is not unique.
type fileKey struct{ repo, path string }

// taskChanges is task.changes: the task's recorded commits (db.RecordedCommits), landed or on any local branch, and the files of the one
// asked for or of them all, with the diff of the files asked for.
func (e *Env) taskChanges(_ *rpc.Conn, params map[string]any) (any, error) {
	tid, err := optInt(params, "task")
	if err != nil || tid == nil {
		return nil, rpc.BadParam("task is a task number", "task")
	}
	want, err := optStr(params, "commit")
	if err != nil || (want != nil && !hexSHA.MatchString(*want)) {
		return nil, rpc.BadParam("commit is a commit's hex id", "commit")
	}
	asks, err := optFileKeys(params, "files")
	if err != nil {
		return nil, err
	}
	commits, err := e.commitsForTask(*tid)
	if err != nil {
		return nil, err
	}

	var asked any
	shown := commits
	if want != nil {
		shown = nil
		for _, c := range commits {
			if strings.HasPrefix(c.sha, *want) {
				shown = append(shown, c)
			}
		}
		if len(shown) != 1 {
			nf := rpc.NotFoundError(fmt.Sprintf("no commit %s of T%d", *want, *tid))
			nf.Data = map[string]any{"what": "commit", "commit": *want}
			return nil, nf
		}
		asked = shown[0].sha
	}
	files, err := filesOf(shown, asks)
	if err != nil {
		return nil, err
	}

	outCommits := make([]any, len(commits))
	for i, c := range commits {
		var agent any
		if c.agent != "" {
			agent = c.agent
		}
		outCommits[i] = map[string]any{"sha": c.sha, "repo": filepath.Base(c.root), "subject": c.subject, "agent": agent, "at": ts(c.at),
			"branch": c.branch, "landed": c.landed, "files": len(c.files), "added": c.added, "deleted": c.deleted}
	}
	var diff strings.Builder
	outFiles, leftOut := []any{}, []any{}
	sections := []changeSection{}
	for _, f := range files {
		outFiles = append(outFiles, map[string]any{"path": f.path, "repo": f.repo, "added": f.added, "deleted": f.deleted, "binary": f.binary})
		if !asks[fileKey{f.repo, f.path}] {
			continue
		}
		if diff.Len()+len(f.section) > maxChangesBytes {
			leftOut = append(leftOut, f.path)
			continue
		}
		diff.WriteString(f.section)
		sections = append(sections, f.sections...)
	}
	return map[string]any{"task": *tid, "commits": outCommits, "commit": asked, "files": outFiles, "diff": diff.String(),
		"sections": sections, "truncated": len(leftOut) > 0, "left_out": leftOut}, nil
}

func (e *Env) commitsForTask(tid int64) ([]*taskCommit, error) {
	t, err := queryOne(e.DB, "SELECT owner FROM tasks WHERE id = ?", tid)
	if err != nil {
		return nil, err
	}
	if t == nil {
		return nil, noTask(tid)
	}
	kn, err := e.knownWorktrees()
	if err != nil {
		return nil, err
	}
	roots, err := e.taskRepos(t.str("owner"))
	if err != nil {
		return nil, err
	}
	recorded, err := db.RecordedCommits(e.DB, []int64{tid})
	if err != nil {
		return nil, err
	}
	var commits []*taskCommit
	for _, root := range roots {
		cs, err := commitsOf(root, recorded[tid], kn)
		if err != nil {
			return nil, err
		}
		commits = append(commits, cs...)
	}
	slices.SortFunc(commits, func(a, b *taskCommit) int { return cmp.Or(cmp.Compare(a.at, b.at), cmp.Compare(a.seq, b.seq)) })

	return commits, nil
}

// optFileKeys is a list of {repo, path} under key; nil when absent.
func optFileKeys(params map[string]any, key string) (map[fileKey]bool, error) {
	v, has := params[key]
	if !has || v == nil {
		return nil, nil
	}
	bad := rpc.BadParam(key+" is a list of {repo, path}", key)
	items, ok := v.([]any)
	if !ok {
		return nil, bad
	}
	out := make(map[fileKey]bool, len(items))
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			return nil, bad
		}
		repo, ok1 := m["repo"].(string)
		path, ok2 := m["path"].(string)
		if !ok1 || !ok2 {
			return nil, bad
		}
		out[fileKey{repo, path}] = true
	}
	return out, nil
}

// taskRepos are the repos a task's commits are looked for in: its owner's workspace folder, or every agent's when the owner is no agent.
func (e *Env) taskRepos(owner string) ([]string, error) {
	if r := e.repoOf(owner); r != "" {
		if err := gitrun.Reach(r); err != nil {
			return nil, rpc.Refused(err.Error(), "machine", "")
		}
		if isDir(r) {
			return []string{r}, nil
		}
	}
	return worktreeprune.Repos(e.Home), nil
}

// commitsOf are root's commits that are the task's recorded commits (gitrun.Matched, on the base and off it apart, so a landed copy of a
// commit still on its branch is found too) and their copies of the same author key and patch-id, landed or on any local branch, one per
// change: a copy on the base first, else the newest.
func commitsOf(root string, recorded []gitrun.AuthoredCommit, kn known) ([]*taskCommit, error) {
	b := gitrun.BaseOf(root)
	base := b.Ref()
	if base == "" || len(recorded) == 0 {
		return nil, nil
	}
	want := map[gitrun.AuthorKey]bool{}
	oldest := recorded[0].Key.Date
	for _, c := range recorded {
		want[c.Key] = true
		oldest = min(oldest, c.Key.Date)
	}
	// a commit's committer date, which --since reads, is not before its author date but by a clock's skew
	logArgs := []string{"log", "--no-merges", "--topo-order", "--reverse", "--since=" + strconv.FormatInt(oldest-86400, 10),
		"--format=%H%x1f%P%x1f%ct%x1f%at%x1f%ae%x1f%s"}
	var all []*taskCommit // each commit of a recorded key, landed first
	keyOf, matched := map[string]gitrun.AuthorKey{}, map[string]bool{}
	for _, side := range []struct {
		landed bool
		revs   []string
	}{{true, []string{base}}, {false, []string{"--branches", "--not", base}}} {
		ok, out := git(root, append(logArgs, side.revs...)...)
		if !ok {
			return nil, fmt.Errorf("git log in %s failed", root)
		}
		var cs []*taskCommit
		var log []gitrun.AuthoredCommit
		for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
			f := strings.SplitN(line, "\x1f", 6)
			if len(f) != 6 {
				continue
			}
			authored, _ := strconv.ParseInt(f[3], 10, 64)
			key := gitrun.AuthorKey{Date: authored, Email: f[4]}
			if !want[key] {
				continue
			}
			at, _ := strconv.ParseInt(f[2], 10, 64)
			cs = append(cs, &taskCommit{root: root, sha: f[0], parents: strings.Fields(f[1]), at: at, subject: f[5], branch: b.Branch, landed: side.landed})
			log = append(log, gitrun.AuthoredCommit{SHA: f[0], Key: key, Subject: f[5]})
		}
		for i, of := range gitrun.Matched(recorded, log) {
			cs[i].seq = len(all)
			all, keyOf[cs[i].sha], matched[cs[i].sha] = append(all, cs[i]), log[i].Key, len(of) > 0
		}
	}
	if len(all) == 0 {
		return nil, nil
	}
	ids, err := patchIDs(root, all)
	if err != nil {
		return nil, err
	}
	type change struct {
		key gitrun.AuthorKey
		id  string
	}
	ofTask := map[change]bool{}
	for _, c := range all {
		if matched[c.sha] && ids[c.sha] != "" {
			ofTask[change{keyOf[c.sha], ids[c.sha]}] = true
		}
	}
	var mine []*taskCommit // the matched, with their copies of the same key and patch-id: a cherry-pick keeps both
	for _, c := range all {
		if matched[c.sha] || (ids[c.sha] != "" && ofTask[change{keyOf[c.sha], ids[c.sha]}]) {
			mine = append(mine, c)
		}
	}
	kept := map[string]*taskCommit{}
	var out []*taskCommit
	for _, c := range mine {
		id := ids[c.sha]
		if id == "" { // an empty commit has no patch-id: it is its own change
			out = append(out, c)
			continue
		}
		if k := kept[id]; k == nil || (!k.landed && c.at > k.at) { // the landed come first: a landed copy stays
			kept[id] = c
		}
	}
	for _, c := range kept {
		out = append(out, c)
	}
	if err := numstats(root, out); err != nil {
		return nil, err
	}
	agentsOf(root, out, kn)
	return out, nil
}

// patchIDs is each commit's `git patch-id --stable`, the same for a change and its rebased copy.
func patchIDs(root string, cs []*taskCommit) (map[string]string, error) {
	args := []string{"--no-optional-locks", "show", "--no-color", "--no-ext-diff", "--no-textconv", "--format=commit %H"}
	for _, c := range cs {
		args = append(args, c.sha)
	}
	if gitrun.Elsewhere(root) {
		return patchIDsThere(root, args[:len(args)-len(cs)], cs)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	show := gitrun.Command(ctx, args...)
	show.Dir = root
	patch := gitrun.Command(ctx, "patch-id", "--stable")
	patch.Dir = root
	pipe, err := show.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	patch.Stdin, patch.Stdout = pipe, &out
	if err := show.Start(); err != nil {
		return nil, err
	}
	err = patch.Run()
	_ = pipe.Close() // so a show still writing gets EPIPE rather than waiting for the timeout
	if err != nil {
		_ = show.Wait()
		return nil, fmt.Errorf("git patch-id in %s: %w", root, err)
	}
	if err := show.Wait(); err != nil {
		return nil, fmt.Errorf("git show in %s: %w", root, err)
	}
	return idsOf(out.String()), nil
}

// patchIDsThere is patchIDs of a repository on another machine: each commit shown there, one at a time so no answer outgrows the link,
// and counted here, since patch-id reads no repository. A commit that cannot be shown (too large to send) has no id, and so is matched
// to no copy of it.
func patchIDsThere(root string, show []string, cs []*taskCommit) (map[string]string, error) {
	ids := map[string]string{}
	for _, c := range cs {
		r := gitrun.RunTimeout(root, 60*time.Second, append(show, c.sha)...)
		if r.RC != 0 {
			if err := gitrun.Reach(root); err != nil {
				return nil, err
			}
			continue
		}
		out, err := gitrun.PatchID(r.Stdout, "--stable")
		if err != nil {
			return nil, err
		}
		maps.Copy(ids, idsOf(out))
	}
	return ids, nil
}

// idsOf is patch-id's output by commit.
func idsOf(out string) map[string]string {
	ids := map[string]string{}
	for _, line := range strings.Split(out, "\n") {
		if id, sha, ok := strings.Cut(line, " "); ok {
			ids[sha] = id
		}
	}
	return ids
}

// numstats fills each commit's files and line counts, without their patches.
func numstats(root string, cs []*taskCommit) error {
	args := []string{"-c", "core.quotePath=false", "show", "--numstat", "--no-renames", "--no-ext-diff", "--no-textconv", "--format=%x01%H"}
	byID := map[string]*taskCommit{}
	for _, c := range cs {
		args, byID[c.sha] = append(args, c.sha), c
	}
	ok, out := git(root, args...)
	if !ok {
		return fmt.Errorf("git show --numstat in %s failed", root)
	}
	for _, part := range strings.Split(out, "\x01")[1:] {
		sha, stat, _ := strings.Cut(part, "\n")
		if c := byID[strings.TrimSpace(sha)]; c != nil {
			c.files = numstatFiles(root, stat)
			for _, f := range c.files {
				c.added += f.added
				c.deleted += f.deleted
			}
		}
	}
	return nil
}

// numstatFiles are the files of `--numstat` lines; a binary file counts 0 and says so.
func numstatFiles(root, stat string) []changedFile {
	var files []changedFile
	for _, line := range strings.Split(stat, "\n") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 {
			continue
		}
		cf := changedFile{repo: filepath.Base(root), path: f[2], binary: f[0] == "-"}
		cf.added, _ = strconv.Atoi(f[0])
		cf.deleted, _ = strconv.Atoi(f[1])
		files = append(files, cf)
	}
	return files
}

// diffFiles runs a git diff or show with its numstat, in numstat's order; with paths, also the patch of those paths, split per file.
func diffFiles(root string, paths []string, args ...string) ([]changedFile, error) {
	// precomposeunicode off: a path is given back as git printed it, which may not be in the form macOS turns arguments into
	full := []string{"-c", "core.quotePath=false", "-c", "core.precomposeunicode=false", args[0], "--numstat", "--no-renames", "--no-ext-diff", "--no-textconv"}
	if len(paths) > 0 {
		full = append(full, "-p", "--no-color")
	}
	full = append(full, args[1:]...)
	if len(paths) > 0 {
		full = append(full, "--")
		for _, p := range paths {
			full = append(full, ":(literal)"+p)
		}
	}
	ok, out := git(root, full...)
	if !ok {
		return nil, fmt.Errorf("git %s in %s failed", strings.Join(args, " "), root)
	}
	stat, patch := out, ""
	if i := strings.Index("\n"+out, "\ndiff --git "); i >= 0 {
		stat, patch = out[:i], out[i:]
	}
	files := numstatFiles(root, stat)
	if len(paths) == 0 {
		return files, nil
	}
	var sections []string
	for patch != "" {
		next := strings.Index(patch[1:], "\ndiff --git ")
		if next < 0 {
			sections = append(sections, patch)
			break
		}
		sections, patch = append(sections, patch[:next+2]), patch[next+2:]
	}
	if len(sections) != len(files) {
		return nil, fmt.Errorf("git %s in %s: %d files but %d diff sections", strings.Join(args, " "), root, len(files), len(sections))
	}
	for i := range files {
		files[i].section = sections[i]
	}
	return files, nil
}

// asked are the paths of files that asks names.
func asked(files []changedFile, asks map[fileKey]bool) []string {
	var paths []string
	for _, f := range files {
		if asks[fileKey{f.repo, f.path}] {
			paths = append(paths, pathspec(f.path))
		}
	}
	return paths
}

// pathspec is the file's name as git keeps it: a path git printed C-quoted (a quote, backslash or control letter in it) unquoted.
func pathspec(path string) string {
	if strings.HasPrefix(path, `"`) {
		if p, err := strconv.Unquote(path); err == nil {
			return p
		}
	}
	return path
}

// withSections gives each file of files its section from patched, by path.
func withSections(files, patched []changedFile, commit string) {
	byPath := make(map[string]string, len(patched))
	for _, p := range patched {
		byPath[p.path] += p.section
	}
	for i := range files {
		section := byPath[files[i].path]
		files[i].section += section
		if section != "" {
			files[i].sections = append(files[i].sections, changeSection{Repo: files[i].repo, Path: files[i].path, Commit: commit})
		}
	}
}

// filesOf is the files of the commits shown, with the diff of those asks names: one range for a run of commits that follow each
// other in one repo, else each file's sections from each commit in commit order, the files in path order.
func filesOf(cs []*taskCommit, asks map[fileKey]bool) ([]changedFile, error) {
	if len(cs) == 0 {
		return nil, nil
	}
	if contiguous(cs) {
		from := ""
		if p := cs[0].parents; len(p) == 1 {
			from = p[0]
		} else if ok, out := git(cs[0].root, "hash-object", "-t", "tree", "/dev/null"); ok { // a root commit: against the empty tree
			from = strings.TrimSpace(out)
		}
		root, to := cs[0].root, cs[len(cs)-1].sha
		files, err := diffFiles(root, nil, "diff", from, to)
		if err != nil {
			return nil, err
		}
		if paths := asked(files, asks); len(paths) > 0 {
			patched, err := diffFiles(root, paths, "diff", from, to)
			if err != nil {
				return nil, err
			}
			withSections(files, patched, to)
		}
		return files, nil
	}
	byKey := map[fileKey]*changedFile{}
	var keys []fileKey
	for _, c := range cs {
		files := slices.Clone(c.files)
		if paths := asked(files, asks); len(paths) > 0 {
			patched, err := diffFiles(c.root, paths, "show", "--format=", c.sha)
			if err != nil {
				return nil, err
			}
			withSections(files, patched, c.sha)
		}
		for _, f := range files {
			k := fileKey{f.repo, f.path}
			if have := byKey[k]; have != nil {
				have.added += f.added
				have.deleted += f.deleted
				have.binary = have.binary || f.binary
				have.section += f.section
				have.sections = append(have.sections, f.sections...)
				continue
			}
			cp := f
			byKey[k] = &cp
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, func(a, b fileKey) int { return cmp.Or(cmp.Compare(a.repo, b.repo), cmp.Compare(a.path, b.path)) })
	out := make([]changedFile, len(keys))
	for i, k := range keys {
		out[i] = *byKey[k]
	}
	return out, nil
}

// contiguous is whether the commits are one chain in one repo, each the only parent of the next.
func contiguous(cs []*taskCommit) bool {
	for i, c := range cs {
		if len(c.parents) > 1 || c.root != cs[0].root {
			return false
		}
		if i > 0 && (len(c.parents) != 1 || c.parents[0] != cs[i-1].sha) {
			return false
		}
	}
	return true
}

// agentsOf names the agent of each commit not on the base: the one whose worktree has a branch that holds it checked out.
func agentsOf(root string, cs []*taskCommit, kn known) {
	byBranch := map[string]string{}
	for _, wt := range worktreeprune.List(root) {
		if who := kn.who[realpath(wt.Path)]; who != "" && wt.Branch != "" {
			byBranch[strings.TrimPrefix(wt.Branch, "refs/heads/")] = who
		}
	}
	if len(byBranch) == 0 {
		return
	}
	for _, c := range cs {
		if c.landed {
			continue
		}
		_, out := git(root, "for-each-ref", "--contains", c.sha, "--format=%(refname:short)", "refs/heads")
		for _, b := range strings.Fields(out) {
			if who := byBranch[b]; who != "" {
				c.agent = who
				break
			}
		}
	}
}
