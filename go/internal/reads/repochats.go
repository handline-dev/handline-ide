package reads

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	chatsMax = 50
	// chatTail is how much of the end of a chat file is read for its title and branch: the CLI writes a title line again after every
	// turn, so the end of the file has the current one.
	chatTail     = 1 << 20
	chatTitleMax = 120
)

// chatID is what a Claude Code session id looks like: the file's name, which a copy of it goes by.
var chatID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// repoChat is one chat of a folder: only what leaves its file.
type repoChat struct {
	id, title, branch string
	last              time.Time
	carry             bool
}

func (e *Env) reposChats(c *rpc.Conn, params map[string]any) (any, error) {
	if c != nil && !c.Caller.Allows("owner") { // a nil conn is a direct test call
		return nil, rpc.Refused("only the owner lists their own Claude Code chats", "role", "")
	}
	path, _ := params["path"].(string)
	if !filepath.IsAbs(path) {
		return nil, rpc.BadParam("path is a folder, as repos.recent gives it", "path")
	}
	home := realpath(paths.UserHome())
	out := []any{}
	for _, c := range claudeChats(home, realpath(path), time.Now()) {
		row := map[string]any{"id": c.id, "title": c.title, "branch": c.branch, "last_at": ts(c.last.Unix()), "carry": c.carry}
		for _, k := range []string{"title", "branch"} { // null for what the file does not name
			row[k] = orNil(row, k)
		}
		out = append(out, row)
	}
	return map[string]any{"chats": out}, nil
}

// claudeChats is the Claude Code chats run in repo (its git top) or in a linked worktree of it, newest first, at most chatsMax, read from
// the person's own config under home. As sessionFolders reads a project's folder, one project's chats are all run in the folder its
// newest chat naming one gives; a chat whose folder is gone is not listed.
func claudeChats(home, repo string, now time.Time) []repoChat {
	projects := filepath.Join(home, ".claude", "projects")
	dirs, _ := os.ReadDir(projects)
	since := now.Add(-sessionWindow)
	var out []repoChat
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		files, _ := filepath.Glob(filepath.Join(projects, d.Name(), "*.jsonl"))
		type file struct {
			path string
			at   time.Time
		}
		var found []file
		for _, p := range files {
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Size() > 0 {
				found = append(found, file{p, fi.ModTime()})
			}
		}
		sort.Slice(found, func(i, j int) bool { return found[i].at.After(found[j].at) })
		cwd := ""
		for _, f := range found {
			if cwd = firstCwd(f.path, claudeCwd); cwd != "" {
				break
			}
		}
		if cwd == "" || gitRootOf(cwd, home) != repo {
			continue
		}
		for _, f := range found {
			id := strings.TrimSuffix(filepath.Base(f.path), ".jsonl")
			if !chatID.MatchString(id) {
				continue
			}
			title, branch := chatMeta(f.path)
			out = append(out, repoChat{id: id, title: title, branch: branch, last: f.at, carry: f.at.After(since)})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].last.After(out[j].last) })
	if len(out) > chatsMax {
		out = out[:chatsMax]
	}
	return out
}

func claudeCwd(line []byte) string {
	var l struct {
		Cwd string `json:"cwd"`
	}
	_ = json.Unmarshal(line, &l)
	return l.Cwd
}

// chatMeta is a chat file's title (its latest custom-title, else its latest agent-name) and the latest branch it names, from the end of
// the file; "" for what it does not name. Nothing else of a line is kept.
func chatMeta(path string) (title, branch string) {
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return "", ""
	}
	partial := fi.Size() > chatTail
	if partial {
		if _, err := f.Seek(-chatTail, io.SeekEnd); err != nil {
			return "", ""
		}
	}
	var custom, agent string
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if partial { // the first line starts before the part read
			partial = false
		} else if l := chatLine(line); l.GitBranch != "" || l.Type == "custom-title" || l.Type == "agent-name" {
			custom, agent = cmp.Or(l.custom(), custom), cmp.Or(l.agent(), agent)
			branch = cmp.Or(l.GitBranch, branch)
		}
		if err != nil {
			break
		}
	}
	title = strings.TrimSpace(textsafe.Oneline(cmp.Or(custom, agent)))
	if rs := []rune(title); len(rs) > chatTitleMax {
		title = string(rs[:chatTitleMax])
	}
	return title, strings.TrimSpace(textsafe.Oneline(branch))
}

// chatFields are the fields of a chat file's line that leave it.
type chatFields struct {
	Type        string `json:"type"`
	CustomTitle string `json:"customTitle"`
	AgentName   string `json:"agentName"`
	GitBranch   string `json:"gitBranch"`
}

func (l chatFields) custom() string {
	if l.Type == "custom-title" {
		return l.CustomTitle
	}
	return ""
}

func (l chatFields) agent() string {
	if l.Type == "agent-name" {
		return l.AgentName
	}
	return ""
}

// chatLine is the fields of a line that carries any of them, else none: a line is parsed only when it names one.
func chatLine(line []byte) (l chatFields) {
	for _, key := range []string{`"customTitle"`, `"agentName"`, `"gitBranch"`} {
		if bytes.Contains(line, []byte(key)) {
			_ = json.Unmarshal(line, &l)
			return l
		}
	}
	return l
}
