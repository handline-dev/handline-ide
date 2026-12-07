package reads

import (
	"database/sql"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/fileon"
	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/scheduler/worktreesetup"
)

const (
	maxChanged   = 200
	maxDiffChars = 200_000
)

// git runs git in path read-only, optional locks off.
func git(path string, args ...string) (bool, string) {
	r := gitrun.RunTimeout(path, 20*time.Second, append([]string{"--no-optional-locks"}, args...)...)
	return r.RC == 0, r.Stdout
}

func isDir(p string) bool { return gitrun.IsDir(p) }

func realpath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return p
}

// repoOf is where the agent was told to work.
func (e *Env) repoOf(agent string) string {
	cfg, err := team.NewRoster(e.Home).Read(agent)
	if err != nil {
		return ""
	}
	s, _ := cfg["repo"].(string)
	return s
}

// repos is the repos the agents were told to work in, by path, each with the setup its new worktrees get.
func (e *Env) repos() []any {
	out := []any{}
	st := protected.New(e.Home)
	for _, p := range worktreeprune.Repos(e.Home) {
		setup := worktreesetup.Get(st, p)
		last, _ := worktreesetup.Last(e.DB, p) // a last run that cannot be read is shown as none
		out = append(out, map[string]any{"name": filepath.Base(p), "path": p, "default_branch": gitrun.DefaultBranch(p),
			"setup": map[string]any{"script": setup.Script, "copy": setup.Copy, "last": last}})
	}
	return out
}

func worktreePath(recorded string) string {
	if recorded == "" {
		return ""
	}
	p := recorded
	if i := strings.Index(recorded, "::"); i >= 0 {
		p = recorded[i+2:]
	}
	if isDir(p) {
		return p
	}
	return ""
}

// known is a map that keeps insertion order: a later write to a key keeps its first place.
type known struct {
	who   map[string]string
	order []string
}

func (k *known) put(path, agent string) {
	if _, has := k.who[path]; !has {
		k.order = append(k.order, path)
	}
	k.who[path] = agent
}

// knownWorktrees is path -> the agent that works there, for every agent whose recorded worktree exists, then each desk pinned to an
// agent (the folders kept for it).
func (e *Env) knownWorktrees() (known, error) {
	out := known{who: map[string]string{}}
	for _, name := range paths.ListAgents(e.Home) {
		row, err := queryOne(e.DB, "SELECT worktree FROM agent_state WHERE agent = ?", name)
		if err != nil {
			return known{}, err
		}
		if p := worktreePath(row.str("worktree")); p != "" {
			out.put(realpath(p), name)
		}
	}
	rows, err := e.DB.Query("SELECT path, pinned_to FROM worktree_folders WHERE pinned_to IS NOT NULL AND pinned_to != ? ORDER BY path", worktreepool.Founder)
	if err != nil {
		return known{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var path, agent string
		if err := rows.Scan(&path, &agent); err != nil {
			return known{}, err
		}
		if p := realpath(path); isDir(p) {
			if _, has := out.who[p]; !has {
				out.put(p, agent)
			}
		}
	}
	return out, rows.Err()
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func countOf(s string) int64 {
	if !isDigits(s) {
		return 0
	}
	n, _ := strconv.ParseInt(s, 10, 64)
	return n
}

// changed is the changed files with git's status letter and line counts, up to maxChanged, and how many there are.
func changed(path string) ([]any, int) {
	ok, status := git(path, "status", "--porcelain=v1", "-z", "-uall")
	if !ok {
		return []any{}, 0
	}
	counts := map[string][2]int64{}
	if ok, stat := git(path, "diff", "--numstat", "-z", "--no-ext-diff", "HEAD"); ok {
		for _, f := range numstatZ(stat) {
			counts[f.path] = [2]int64{f.added, f.deleted}
		}
	}
	rows, total := []any{}, 0
	entries := strings.Split(status, "\x00")
	for i := 0; i < len(entries); i++ {
		entry := entries[i]
		if len([]rune(entry)) < 4 {
			continue
		}
		code, name := entry[:2], entry[3:]
		if strings.ContainsAny(code, "RC") {
			i++
		}
		if total++; len(rows) >= maxChanged {
			continue
		}
		mark := "M"
		if code == "??" {
			mark = "?"
		} else {
			for _, c := range "RAD" {
				if strings.ContainsRune(code, c) {
					mark = string(c)
					break
				}
			}
		}
		n := counts[name]
		rows = append(rows, map[string]any{"path": name, "status": mark, "added": n[0], "deleted": n[1]})
	}
	return rows, total
}

// StatusLabelPrefix starts the meta name a worktree's status label is kept under: the prefix, then the worktree's real path.
const StatusLabelPrefix = "worktree_status:"

// LabelKey is the meta name of the label of the worktree at path, and whether an agent works there; false is not a worktree to label.
func (e *Env) LabelKey(path string) (string, bool, error) {
	kn, err := e.knownWorktrees()
	if err != nil {
		return "", false, err
	}
	root := realpath(path)
	_, ok := kn.who[root]
	return StatusLabelPrefix + root, ok, nil
}

// labels is the status labels people set, by worktree path.
func (e *Env) labels() (map[string]string, error) {
	rows, err := e.DB.Query("SELECT name, value FROM meta WHERE name LIKE ?", StatusLabelPrefix+"%")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name string
		var value sql.NullString
		if err := rows.Scan(&name, &value); err != nil {
			return nil, err
		}
		if value.String != "" {
			out[strings.TrimPrefix(name, StatusLabelPrefix)] = value.String
		}
	}
	return out, rows.Err()
}

// facts are what every worktree carries besides its changed files: the branch it merges into, its commits not on it, its changed and
// untracked files and the size housekeeping last measured (nil until it has). The pull request is set later, by attachPRs.
func (e *Env) facts(path string, files int) (map[string]any, error) {
	var size any
	if v, ok, err := db.Meta(e.DB, worktreeprune.SizePrefix+worktreeprune.Real(path)); err != nil {
		return nil, err
	} else if n, err := strconv.ParseInt(v, 10, 64); ok && err == nil {
		size = n
	}
	base := gitrun.BaseOf(path)
	_, ahead := worktreeprune.AheadOf(path, base)
	return map[string]any{"base": base.Branch, "commits_ahead": ahead, "files_changed": files, "size_bytes": size, "pr": nil}, nil
}

func (e *Env) worktree(path, owner string, labels map[string]string) (map[string]any, error) {
	ok, branch := git(path, "rev-parse", "--abbrev-ref", "HEAD")
	ch, files := changed(path)
	facts, err := e.facts(path, files)
	if err != nil {
		return nil, err
	}
	repo := e.repoOf(owner)
	repoName := ""
	if repo != "" {
		repoName = filepath.Base(repo)
	}
	status := "clean"
	if len(ch) > 0 {
		status = "dirty"
	}
	if label := labels[path]; label != "" { // the label a person set stands in for the daemon's own word
		status = label
	}
	b := ""
	if ok {
		b = strings.TrimSpace(branch)
	}
	facts["path"], facts["repo"], facts["branch"], facts["owner"], facts["parent"] = path, repoName, b, owner, nil // agents are peers: no worktree hangs under another
	facts["children"], facts["status"], facts["changed"] = []string{}, status, ch
	return facts, nil
}

// throughALink is whether file is, or passes through, a symbolic link under root, or resolves outside it, on the machine root is on; a
// root that cannot be looked at counts as one.
func throughALink(t fileon.Tree, root, file string) bool {
	cur := ""
	for _, part := range strings.Split(file, "/") {
		if part == "" || part == "." {
			continue
		}
		cur = path.Join(cur, part)
		if st, err := t.Lstat(cur); err == nil && st.IsLink() {
			return true
		}
	}
	top, err := fileon.Real(root)
	if err != nil {
		return true
	}
	real, err := fileon.Real(filepath.Join(root, cur))
	if err != nil {
		real = filepath.Join(top, cur) // not there yet: nothing on its way is a link
	}
	return real != top && !strings.HasPrefix(real, top+"/")
}

// plainPaths is the git setting that writes a path with bytes above ASCII as it is, not in quotes with octal escapes: the app reads a
// file's path from the diff's own lines.
const plainPaths = "core.quotePath=false"

// untrackedDiff is the git run that shows file, which git does not track, as a new file.
func untrackedDiff(file string) []string {
	return []string{"-c", plainPaths, "diff", "--no-index", "--no-ext-diff", "--no-textconv", "--no-color", "--", os.DevNull, file}
}

// untrackedDiffs are the new-file diffs of the files git does not track and does not ignore, as the per-file diff shows one, and each
// one's counts; past the size cap a file is counted but no longer diffed.
func untrackedDiffs(t fileon.Tree, root string) (string, []fileCount, error) {
	ok, list := git(root, "ls-files", "--others", "--exclude-standard", "-z")
	if !ok {
		return "", nil, nil
	}
	var files []string
	for _, file := range strings.Split(list, "\x00") {
		if file == "" || len(files) >= maxChanged {
			break
		}
		files = append(files, file)
	}
	var out strings.Builder
	var counts []fileCount
	infos, err := t.LstatAll(files)
	if err != nil {
		return "", nil, err
	}
	for i, st := range infos {
		file := files[i]
		if st == nil || !st.Mode.IsRegular() {
			continue
		}
		counts = append(counts, untrackedCount(t, file, st.Size))
		if out.Len() > maxDiffChars {
			continue
		}
		if left := maxDiffChars - out.Len(); st.Size > int64(left) { // git would read all of it before the cap cuts in
			fmt.Fprintf(&out, "diff --git a/%[1]s b/%[1]s\nnew file mode 100644\n(new file, %d bytes: not shown)\n", file, st.Size)
			continue
		}
		_, d := git(root, untrackedDiff(file)...)
		out.WriteString(d)
	}
	return out.String(), counts, nil
}

// numstatOf is the counts of the files `git diff` with args shows, in its order.
func numstatOf(root string, args ...string) []fileCount {
	_, stat := git(root, append([]string{"-c", plainPaths, "diff", "--numstat", "-z", "--no-ext-diff", "--no-textconv"}, args...)...)
	return numstatZ(stat)
}

func (e *Env) reposList(_ *rpc.Conn, _ map[string]any) (any, error) {
	return map[string]any{"repos": e.repos()}, nil
}

func (e *Env) worktreesList(_ *rpc.Conn, params map[string]any) (any, error) {
	var repo, owner *string
	for _, f := range []struct {
		k string
		p **string
	}{{"repo", &repo}, {"owner", &owner}} {
		v, err := optStr(params, f.k)
		if err != nil {
			return nil, badParam(f.k+" is a string", f.k)
		}
		*f.p = v
	}
	kn, err := e.knownWorktrees()
	if err != nil {
		return nil, err
	}
	labels, err := e.labels()
	if err != nil {
		return nil, err
	}
	keys := append([]string(nil), kn.order...)
	sort.Strings(keys)
	out := []any{}
	for _, p := range keys {
		who := kn.who[p]
		if owner != nil && who != *owner {
			continue
		}
		if repo != nil {
			if r := e.repoOf(who); *repo != r && (r == "" || *repo != filepath.Base(r)) {
				continue
			}
		}
		wt, err := e.worktree(p, who, labels)
		if err != nil {
			return nil, err
		}
		out = append(out, wt)
	}
	rows := make([]map[string]any, len(out))
	for i, wt := range out {
		rows[i] = wt.(map[string]any)
	}
	res := map[string]any{"worktrees": out, "prs_unavailable": nil}
	if reason, why := e.attachPRs(rows); reason != "" {
		res["prs_unavailable"] = unavailable(reason, why)
	}
	return res, nil
}

func (e *Env) worktreeDiff(_ *rpc.Conn, params map[string]any) (any, error) {
	path, _ := params["path"].(string)
	if path == "" {
		return nil, badParam("path is a worktree path", "path")
	}
	var file string
	hasFile := false
	if v, has := params["file"]; has && v != nil {
		s, ok := v.(string)
		if !ok || s == "" || strings.HasPrefix(s, "/") || strings.HasPrefix(s, "-") || strings.ContainsRune(s, 0) {
			return nil, badParam("file is a path inside the worktree", "file")
		}
		for _, part := range strings.Split(s, "/") {
			if part == ".." {
				return nil, badParam("file is a path inside the worktree", "file")
			}
		}
		file, hasFile = s, true
	}
	against := "head"
	if v, has := params["against"]; has && v != nil {
		s, _ := v.(string)
		if s != "head" && s != "base" {
			return nil, badParam(`against is "head" or "base"`, "against")
		}
		against = s
	}
	if err := gitrun.Reach(path); err != nil {
		return nil, rpc.Refused(err.Error(), "machine", "")
	}
	kn, err := e.knownWorktrees()
	if err != nil {
		return nil, err
	}
	root := realpath(path)
	if !isDir(root) {
		root = filepath.Join(realpath(filepath.Dir(path)), filepath.Base(path)) // its parent stays when it is deleted
		if agent := e.sleeper(root); agent != "" {
			// deleted while its agent sleeps (worktreepool.RemoveOnSleepKey): its work is all on its branch, read from the repository
			return e.branchDiff(path, root, agent, file, hasFile, against)
		}
	}
	if _, ok := kn.who[root]; !ok {
		nf := rpc.NotFoundError(path + " is not a worktree an agent works in")
		nf.Data = map[string]any{"what": "worktree", "path": path}
		return nil, nf
	}
	t, err := fileon.Open(root)
	if fileon.IsUnreachable(err) {
		return nil, rpc.Refused(err.Error(), "machine", "")
	}
	if err != nil {
		nf := rpc.NotFoundError(path + " is gone")
		nf.Data = map[string]any{"what": "worktree", "path": path}
		return nil, nf
	}
	defer t.Close()
	if hasFile && throughALink(t, root, file) {
		return nil, badParam("file goes through a link: only what lies inside the worktree is read", "file")
	}
	from, baseRef := "HEAD", any(nil)
	args := []string{"-c", plainPaths, "diff", "--no-ext-diff", "--no-textconv", "--no-color"}
	if against == "base" {
		if ref, mb := baseMergeBase(root, "HEAD"); mb != "" {
			from, baseRef = mb, ref
		} else {
			against = "head"
		}
	}
	args = append(args, from)
	pick := []string{from}
	if hasFile {
		args = append(args, "--", file)
		pick = append(pick, "--", file)
	}
	_, out := git(root, args...)
	files := numstatOf(root, pick...)
	if hasFile && out == "" {
		if st, err := t.Lstat(file); err == nil && st.Mode.IsRegular() {
			if tracked, _ := git(root, "ls-files", "--error-unmatch", "--", file); !tracked {
				_, out = git(root, untrackedDiff(file)...)
				files = append(files, untrackedCount(t, file, st.Size))
			}
		}
	}
	if !hasFile {
		d, counts, err := untrackedDiffs(t, root)
		if err != nil {
			return nil, rpc.Refused(err.Error(), "machine", "")
		}
		out += d
		files = append(files, counts...)
	}
	shown, truncated := out, false
	if len(out) > maxDiffChars {
		if r := []rune(out); len(r) > maxDiffChars {
			shown, truncated = string(r[:maxDiffChars]), true
		}
	}
	var fileOut any
	if hasFile {
		fileOut = file
	}
	return map[string]any{"path": path, "file": fileOut, "diff": shown, "truncated": truncated, "against": against, "base_ref": baseRef,
		"files": countRows(files)}, nil
}

// branchDiff is worktree.diff of a worktree deleted while its agent sleeps: nothing is uncommitted, so against head is empty, and
// against base is its branch from the merge-base, read in its repository.
func (e *Env) branchDiff(path, root, agent, file string, hasFile bool, against string) (any, error) {
	repo, branch, err := e.goneFolder(root, agent)
	if err != nil {
		return nil, err
	}
	var fileOut any
	if hasFile {
		fileOut = file
	}
	out, baseRef, files := "", any(nil), []fileCount(nil)
	if against == "base" {
		if ref, mb := baseMergeBase(repo, branch); mb != "" {
			pick := []string{mb, branch}
			if hasFile {
				pick = append(pick, "--", file)
			}
			_, out = git(repo, append([]string{"-c", plainPaths, "diff", "--no-ext-diff", "--no-textconv", "--no-color"}, pick...)...)
			files = numstatOf(repo, pick...)
			baseRef = ref
		} else {
			against = "head"
		}
	}
	truncated := false
	if r := []rune(out); len(r) > maxDiffChars {
		out, truncated = string(r[:maxDiffChars]), true
	}
	return map[string]any{"path": path, "file": fileOut, "diff": out, "truncated": truncated, "against": against, "base_ref": baseRef,
		"files": countRows(files)}, nil
}

// sleeper is the agent whose worktree root is, as the pool records it; "" for none.
func (e *Env) sleeper(root string) string {
	var agent string
	e.DB.QueryRow("SELECT COALESCE(holder, '') FROM worktree_folders WHERE path = ?", root).Scan(&agent)
	return agent
}

// goneFolder is the repository and the branch of agent's worktree root, deleted while it sleeps; not_found when either is unknown.
func (e *Env) goneFolder(root, agent string) (repo, branch string, err error) {
	var r, b sql.NullString
	err = e.DB.QueryRow("SELECT (SELECT repo FROM worktree_folders WHERE path = ?), (SELECT branch FROM agent_state WHERE agent = ?)",
		root, agent).Scan(&r, &b)
	if err != nil {
		return "", "", err
	}
	if r.String == "" || b.String == "" || !isDir(r.String) {
		nf := rpc.NotFoundError(root + " is gone and its branch is not known")
		nf.Data = map[string]any{"what": "worktree", "path": root}
		return "", "", nf
	}
	return r.String, "refs/heads/" + b.String, nil
}

// baseMergeBase is the ref the branch is measured against (origin/<default branch> when that exists, else the local branch, so a
// stale local main still shows what has not reached the remote) and its merge-base with tip; "" when there is none.
func baseMergeBase(root, tip string) (ref, mergeBase string) {
	for _, r := range gitrun.BaseOf(root).Refs {
		if ok, out := git(root, "merge-base", tip, r); ok && strings.TrimSpace(out) != "" {
			return r, strings.TrimSpace(out)
		}
	}
	return "", ""
}
