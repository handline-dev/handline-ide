package filerw

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/handline/handline/go/internal/fileon"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// listDefault and listMax are files.list's limit when none is given and the most it takes.
const (
	listDefault = 50
	listMax     = 200
)

// list is files.list: what git tracks plus the untracked files it does not ignore, the regular files among them, best matches first.
func (e *Env) list(_ *rpc.Conn, p map[string]any) (any, error) {
	agent, _ := p["agent"].(string)
	if agent == "" {
		return nil, rpc.BadParam("agent is an agent's name", "agent")
	}
	query := ""
	if v, has := p["query"]; has && v != nil {
		s, ok := v.(string)
		if !ok {
			return nil, rpc.BadParam("query is a string", "query")
		}
		query = strings.ToLower(s)
	}
	limit := listDefault
	if v, has := p["limit"]; has && v != nil {
		n, ok := rpc.AsInt(v)
		if !ok || n < 1 || n > listMax {
			return nil, rpc.BadParam(fmt.Sprintf("limit is an integer from 1 to %d", listMax), "limit")
		}
		limit = int(n)
	}
	wt, err := e.worktree(agent)
	if err != nil {
		return nil, err
	}
	if err := gitrun.Reach(wt); err != nil {
		return nil, rpc.Refused(err.Error(), "machine", "")
	}
	root, err := fileon.Open(wt)
	if fileon.IsUnreachable(err) {
		return nil, rpc.Refused(err.Error(), "machine", "")
	}
	if err != nil {
		// gone (deleted by hand, say) while its agent holds it: its files are its branch's
		sizes, ok := e.branchFiles(agent, wt)
		if !ok {
			return nil, rpc.NotFoundError("the worktree of " + addr.Ref(agent) + " is gone")
		}
		return listed(sizes, query, limit, func(paths []string) ([]int64, error) {
			out := make([]int64, len(paths))
			for i, p := range paths {
				out[i] = -1
				if n, ok := sizes[p]; ok {
					out[i] = n
				}
			}
			return out, nil
		})
	}
	defer root.Close()
	r := gitrun.Run(wt, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if r.RC != 0 {
		return nil, fmt.Errorf("git ls-files in %s: %s", wt, strings.TrimSpace(r.Stderr))
	}
	all := map[string]int64{}
	for _, rel := range strings.Split(r.Stdout, "\x00") {
		if rel != "" {
			all[rel] = 0 // a conflicted file is listed once per stage
		}
	}
	return listed(all, query, limit, func(paths []string) ([]int64, error) {
		infos, err := root.LstatAll(paths)
		if err != nil {
			return nil, rpc.Refused(err.Error(), "machine", "")
		}
		out := make([]int64, len(paths))
		for i, fi := range infos {
			out[i] = -1
			if fi != nil && fi.Mode.IsRegular() { // not deleted since it was tracked, a link, or a submodule
				out[i] = fi.Size
			}
		}
		return out, nil
	})
}

// listed is files.list over paths: those matching query, best first, each kept while sizes says it is a regular file (-1 when not), up
// to limit. Only the files returned and one to tell whether more follow are asked of sizes, a page at a time.
func listed(paths map[string]int64, query string, limit int, sizes func(paths []string) ([]int64, error)) (map[string]any, error) {
	type hit struct {
		path string
		tier int
	}
	var hits []hit
	for rel := range paths {
		if tier, ok := match(rel, query); ok {
			hits = append(hits, hit{rel, tier})
		}
	}
	sort.Slice(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if query != "" && a.tier != b.tier {
			return a.tier < b.tier
		}
		if query != "" && len(a.path) != len(b.path) {
			return len(a.path) < len(b.path)
		}
		return a.path < b.path
	})
	files, more := []any{}, false
	for len(hits) > 0 && !more {
		page := hits[:min(len(hits), limit+1-len(files))]
		hits = hits[len(page):]
		names := make([]string, len(page))
		for i, h := range page {
			names[i] = h.path
		}
		got, err := sizes(names)
		if err != nil {
			return nil, err
		}
		for i, n := range got {
			if n < 0 {
				continue
			}
			if len(files) == limit {
				more = true
				break
			}
			files = append(files, map[string]any{"path": page[i].path, "size": n})
		}
	}
	return map[string]any{"files": files, "more": more}, nil
}

// branchFiles is each regular file on the branch of agent's worktree wt, gone (deleted by hand, say), by path with its size; false when its
// repository or branch is not known.
func (e *Env) branchFiles(agent, wt string) (map[string]int64, bool) {
	// the pool records the folder with its parent's links resolved (macOS's /var is /private/var); the parent stays when it is deleted
	canon := wt
	if dir, err := fileon.Real(filepath.Dir(wt)); err == nil {
		canon = filepath.Join(dir, filepath.Base(wt))
	}
	var repo, branch sql.NullString
	if err := e.DB.QueryRow("SELECT (SELECT repo FROM worktree_folders WHERE path IN (?, ?)), (SELECT branch FROM agent_state WHERE agent = ?)",
		wt, canon, agent).Scan(&repo, &branch); err != nil || repo.String == "" || branch.String == "" {
		return nil, false
	}
	r := gitrun.Run(repo.String, "ls-tree", "-r", "-l", "-z", "refs/heads/"+branch.String)
	if r.RC != 0 {
		return nil, false
	}
	out := map[string]int64{}
	for _, line := range strings.Split(r.Stdout, "\x00") {
		meta, path, ok := strings.Cut(line, "\t")
		f := strings.Fields(meta)
		if !ok || len(f) != 4 || f[1] != "blob" || f[0] == "120000" { // a link is no file to open
			continue
		}
		n, _ := strconv.ParseInt(f[3], 10, 64)
		out[path] = n
	}
	return out, true
}

// match is whether the lowercased query q is a subsequence of path, compared lowercased, and how good the match is: 0 inside the file's
// name, 1 elsewhere in the path, 2 spread out. An empty query matches everything.
func match(path, q string) (int, bool) {
	if q == "" {
		return 0, true
	}
	lower := strings.ToLower(path)
	if strings.Contains(lower[strings.LastIndex(lower, "/")+1:], q) {
		return 0, true
	}
	if strings.Contains(lower, q) {
		return 1, true
	}
	rest := []rune(q)
	for _, c := range lower {
		if len(rest) > 0 && c == rest[0] {
			rest = rest[1:]
		}
	}
	return 2, len(rest) == 0
}
