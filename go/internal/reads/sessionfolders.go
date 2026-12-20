package reads

import (
	"bufio"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	sessionWindow  = 30 * 24 * time.Hour
	sessionPicked  = 3 // sessions in the window that pre-tick a folder
	sessionPickMax = 5 // folders pre-ticked at most
	sessionMax     = 12
	// sessionReadMax is how far into a session file the reader looks for its folder: the line naming it comes first or nearly.
	sessionReadMax = 1 << 20
	sessionLines   = 50
)

type sessionFolder struct {
	path, name string
	sessions   int
	last       time.Time
}

// sessionFolders is the git folders the person ran Claude Code and Codex sessions in over the window before now, most sessions first,
// read from each tool's own session store under home: only a session's folder and its file's time, never what was said.
func sessionFolders(home string, now time.Time) []sessionFolder {
	since := now.Add(-sessionWindow)
	byRoot := map[string]*sessionFolder{}
	roots := map[string]string{}
	count := func(cwd string, at time.Time, _ string) {
		root, ok := roots[cwd]
		if !ok {
			root = gitRootOf(cwd, home)
			roots[cwd] = root
		}
		if root == "" {
			return
		}
		f := byRoot[root]
		if f == nil {
			f = &sessionFolder{path: root, name: filepath.Base(root)}
			byRoot[root] = f
		}
		f.sessions++
		if at.After(f.last) {
			f.last = at
		}
	}
	claudeSessions(filepath.Join(home, ".claude", "projects"), since, count)
	codexSessions(filepath.Join(home, ".codex", "sessions"), since, count)
	out := make([]sessionFolder, 0, len(byRoot))
	for _, f := range byRoot {
		out = append(out, *f)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].sessions != out[j].sessions {
			return out[i].sessions > out[j].sessions
		}
		return out[i].last.After(out[j].last)
	})
	if len(out) > sessionMax {
		out = out[:sessionMax]
	}
	return out
}

// claudeSessions counts each session file of the window under projects: one folder per project, every session in it run in the same
// folder, so the folder is read from its newest session that names one.
func claudeSessions(projects string, since time.Time, count func(cwd string, at time.Time, file string)) {
	dirs, _ := os.ReadDir(projects)
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(projects, d.Name(), "*.jsonl"))
		var times []time.Time
		var paths []string
		for _, p := range files {
			if fi, err := os.Stat(p); err == nil && fi.ModTime().After(since) {
				times, paths = append(times, fi.ModTime()), append(paths, p)
			}
		}
		if len(paths) == 0 {
			continue
		}
		order := make([]int, len(paths))
		for i := range order {
			order[i] = i
		}
		sort.Slice(order, func(a, b int) bool { return times[order[a]].After(times[order[b]]) })
		cwd := ""
		for _, i := range order {
			if cwd = firstCwd(paths[i], func(line []byte) string {
				var l struct {
					Cwd string `json:"cwd"`
				}
				_ = json.Unmarshal(line, &l)
				return l.Cwd
			}); cwd != "" {
				break
			}
		}
		if cwd == "" {
			continue
		}
		for i, at := range times {
			count(cwd, at, paths[i])
		}
	}
}

// codexSessions counts each rollout file of the window under sessions, by the folder its opening session_meta line names.
func codexSessions(sessions string, since time.Time, count func(cwd string, at time.Time, file string)) {
	_ = filepath.WalkDir(sessions, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasPrefix(d.Name(), "rollout-") || !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		fi, err := d.Info()
		if err != nil || !fi.ModTime().After(since) {
			return nil
		}
		cwd := firstCwd(p, func(line []byte) string {
			var l struct {
				Type    string `json:"type"`
				Payload struct {
					Cwd string `json:"cwd"`
				} `json:"payload"`
			}
			if json.Unmarshal(line, &l) != nil || l.Type != "session_meta" {
				return ""
			}
			return l.Payload.Cwd
		})
		if cwd != "" {
			count(cwd, fi.ModTime(), p)
		}
		return nil
	})
}

// firstCwd is the first absolute folder cwdOf finds in a line of the file, within its first lines and bytes.
func firstCwd(path string, cwdOf func(line []byte) string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	r := bufio.NewReader(io.LimitReader(f, sessionReadMax))
	for range sessionLines {
		line, err := r.ReadBytes('\n')
		if cwd := cwdOf(line); filepath.IsAbs(cwd) {
			return filepath.Clean(cwd)
		}
		if err != nil {
			return ""
		}
	}
	return ""
}

// gitRootOf is the repo dir is in below home, "" for none or a folder gone: a linked worktree counts as its main checkout, where its
// setup is kept. home itself is never one: a dotfiles repo there would take every session outside a repo.
func gitRootOf(dir, home string) string {
	dir = realpath(dir)
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return ""
	}
	for d := dir; d != home; d = filepath.Dir(d) {
		g := filepath.Join(d, ".git")
		if fi, err := os.Stat(g); err == nil {
			if fi.IsDir() {
				return d
			}
			return mainOfLinked(d, g)
		}
		if filepath.Dir(d) == d {
			return ""
		}
	}
	return ""
}

// mainOfLinked is the main checkout of the worktree at d, whose .git file is g; a .git file of no linked worktree (a submodule's), or a
// worktree whose common folder is no checkout's .git (a bare repo's), is d's own.
func mainOfLinked(d, g string) string {
	b, err := os.ReadFile(g)
	if err != nil {
		return ""
	}
	gitdir, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir:")
	if !ok {
		return ""
	}
	gitdir = strings.TrimSpace(gitdir)
	if !filepath.IsAbs(gitdir) {
		gitdir = filepath.Join(d, gitdir)
	}
	common, err := os.ReadFile(filepath.Join(gitdir, "commondir"))
	if err != nil {
		return d
	}
	c := strings.TrimSpace(string(common))
	if !filepath.IsAbs(c) {
		c = filepath.Join(gitdir, c)
	}
	if filepath.Base(filepath.Clean(c)) != ".git" {
		return d
	}
	main := filepath.Dir(filepath.Clean(c))
	if fi, err := os.Stat(main); err != nil || !fi.IsDir() {
		return ""
	}
	return realpath(main)
}
