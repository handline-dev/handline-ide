// Package filerw is file.read and file.write, where the founder reads and edits a text file in an agent's worktree, doc.*, where editors
// share one copy of a .md file, and files.list, the worktree's files for the chat's @ menu.
package filerw

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/fileon"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// MaxBytes is the most a read returns and a write takes.
const MaxBytes = 1 << 20

// Env is what the two methods read: the board for the agent's worktree, and the log a write is recorded in.
type Env struct {
	DB  db.Q
	Log func(format string, args ...any)
	// Home is the Handline home, Folders the workspaces' folders and worktrees: where a path opens (reach).
	Home    string
	Folders func() ([]string, error)
	// Attachments is the store a path inside it is read from by its attachment's id, nil for none.
	Attachments *Attachments
	locks       fileLocks // one write at a time to a file, so the etag check and the replace are one step
	// beforeReplace runs between the checks and the replace: a test swaps a folder for a link there.
	beforeReplace func()
	docs          docs
	touches       touches
	// Now is the clock edits are timed by; nil is time.Now.
	Now func() time.Time
	// The shared docs' timing, 0 for the default: how often a loaded doc's file is looked at (1 s), how long after the last push it is
	// written (300 ms) and after a failed write tried again (5 s); and how many updates a doc keeps for doc.pull (1000).
	WatchEvery, WriteDelay, RetryDelay time.Duration
	KeepUpdates                        int
	outboxCapacity                     int
}

// Register adds file.read, file.write and the doc.* methods, the founder's (which a paired device is), and files.list, a member's.
func Register(s *rpc.Server, e *Env) {
	s.Register("files.list", rpc.Method{Handler: e.list})
	s.Register("file.read", rpc.Method{Verbatim: true, Handler: e.read})
	s.Register("file.write", rpc.Method{Handler: e.write})
	s.Register("file.get", rpc.Method{Verbatim: true, Handler: e.get})
	s.Register("doc.open", rpc.Method{Verbatim: true, Handler: e.openDoc})
	s.Register("doc.push", rpc.Method{Verbatim: true, Unkept: true, OwnEvent: true, Handler: e.pushDoc}) // a retry is judged again: collab pulls
	s.Register("doc.pull", rpc.Method{Verbatim: true, Handler: e.pullDoc})
	s.Register("doc.close", rpc.Method{Handler: e.closeDocRPC})
}

// deniedDirs and deniedNames are what a write never touches: what an agent's tools run or are allowed by.
var (
	deniedDirs  = []string{".git", ".claude", ".github", ".husky", ".codex", ".cursor", ".vscode", ".devcontainer", "hooks"}
	deniedNames = []string{"settings.json", "settings.local.json", ".mcp.json", "mcp.json", "hooks.json", "package.json", ".claude.json",
		"tsconfig.json", "turbo.json", "deno.json", "composer.json", "lefthook.json"}
)

// single refuses an opened file with a second hard link, whose other name may be a login file, which no name check sees, and one that
// is not the file checked before it was opened: a link put in its place meanwhile.
func single(checked, opened fileon.Info, rel string) error {
	if opened.Links > 1 {
		return denied(rel + " has another hard link: it is not read")
	}
	if checked.Dev != opened.Dev || checked.Ino != opened.Ino {
		return denied(rel + " changed as it was opened: it is not read")
	}
	return nil
}

// fileLocks are the files being written, each held by one write; a write to another file waits for none, so a machine slow to answer
// holds up only the writes of its own files.
type fileLocks struct {
	mu   sync.Mutex
	held map[string]*fileLock
}

type fileLock struct {
	sync.Mutex
	users int
}

// lock holds the file at key until the func it returns is called.
func (f *fileLocks) lock(key string) (unlock func()) {
	f.mu.Lock()
	if f.held == nil {
		f.held = map[string]*fileLock{}
	}
	l := f.held[key]
	if l == nil {
		l = &fileLock{}
		f.held[key] = l
	}
	l.users++
	f.mu.Unlock()
	l.Lock()
	return func() {
		l.Unlock()
		f.mu.Lock()
		if l.users--; l.users == 0 {
			delete(f.held, key)
		}
		f.mu.Unlock()
	}
}

// fileKey is the file an agent's path names, as a write's lock knows it.
func (e *Env) fileKey(agent string, given any) string {
	s, _ := given.(string)
	dir, rel, err := e.place(agent, s)
	if err != nil {
		return agent + "\x00" + s
	}
	return path.Join(realPath(dir), rel) // a folder named through a link is the same file's
}

// failed is otherwise, or the machine's refusal when err is that the machine the file is on did not answer: the file may be there.
func failed(err, otherwise error) error {
	if fileon.IsUnreachable(err) {
		return rpc.Refused(err.Error(), "machine", "")
	}
	return otherwise
}

// offMachine is whether err is failed's refusal for a machine that did not answer.
func offMachine(err error) bool {
	var re *rpc.Error
	return errors.As(err, &re) && re.Data["gate"] == "machine"
}

func denied(message string) error { return rpc.Refused(message, "denied", "") }

// target is the open folder a path is read under (reach), on the machine it is on, and the path inside it. The root refuses, at every
// component and at the moment of use, any path that leaves it, so a folder swapped for a link between a check and a write leads nowhere.
func (e *Env) target(p map[string]any) (agent, rel string, root fileon.Tree, err error) {
	agent, _ = p["agent"].(string)
	given, _ := p["path"].(string)
	dir, rel, err := e.reach(agent, given)
	if err != nil {
		return "", "", nil, err
	}
	if err := gitrun.Reach(dir); err != nil {
		return "", "", nil, rpc.Refused(err.Error(), "machine", "")
	}
	if root, err = fileon.Open(dir); err != nil {
		return "", "", nil, failed(err, rpc.NotFoundError(dir+" is gone"))
	}
	cur := ""
	for _, part := range strings.Split(rel, "/") { // a link inside the root is refused too, not only one that leaves it
		cur = path.Join(cur, part)
		if fi, lerr := root.Lstat(cur); lerr == nil && fi.IsLink() {
			root.Close()
			return "", "", nil, rpc.BadParam("path goes through a link: "+given, "path")
		}
	}
	return agent, rel, root, nil
}

// place is the folder a path is opened under and the path inside it: the worktree for a relative path, the file's folder otherwise.
func (e *Env) place(agent, given string) (dir, rel string, err error) {
	if err := checkPath(given); err != nil {
		return "", "", err
	}
	if abs := e.absolute(given); abs != "" {
		return path.Dir(abs), path.Base(abs), nil
	}
	wt, err := e.worktree(agent)
	return wt, given, err
}

// absolute is the file an absolute or ~/ path names, "" for a path relative to a worktree.
func (e *Env) absolute(given string) string {
	if strings.HasPrefix(given, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return ""
		}
		return path.Join(home, given[2:])
	}
	if strings.HasPrefix(given, "/") {
		return given
	}
	return ""
}

// writable is checkWritable on the path as given and, for an absolute one, as its links resolve, so a linked folder is judged too.
func (e *Env) writable(v any) error {
	given, _ := v.(string)
	if err := checkWritable(given); err != nil {
		return err
	}
	if abs := e.absolute(given); abs != "" {
		dir, err := fileon.Real(path.Dir(abs))
		if err != nil {
			return rpc.NotFoundError(path.Dir(abs) + " is not there")
		}
		return checkWritable(filepath.ToSlash(filepath.Join(dir, path.Base(abs))))
	}
	return nil
}

// checkPath is whether p is a file's path, relative to a worktree, absolute or ~/, with no .., empty or . part.
func checkPath(p string) error {
	rest := strings.TrimPrefix(strings.TrimPrefix(p, "~/"), "/")
	if rest == "" || strings.HasPrefix(rest, "/") || strings.ContainsAny(p, "\x00\\") {
		return rpc.BadParam("path is a file's path", "path")
	}
	for _, part := range strings.Split(rest, "/") {
		if part == ".." || part == "" || part == "." {
			return rpc.BadParam("path has no .., empty or . part", "path")
		}
	}
	return nil
}

// worktree is the path of the agent's worktree, not_found when it records none.
func (e *Env) worktree(agent string) (string, error) {
	st, err := db.GetAgentState(e.DB, agent)
	if err != nil {
		return "", err
	}
	wt := ""
	if st != nil {
		wt = st.Worktree.String
	}
	if i := strings.Index(wt, "::"); i >= 0 { // the column may hold `<repo>::<path>`
		wt = wt[i+2:]
	}
	if wt == "" {
		return "", rpc.NotFoundError("no worktree for " + addr.Ref(agent))
	}
	return wt, nil
}

// text is whether b, cut at a rune boundary when it was cut, is text a person edits.
func text(b []byte, cut bool) (string, bool) {
	if cut {
		for i := 0; i < utf8.UTFMax && len(b) > 0 && !utf8.Valid(b); i++ {
			b = b[:len(b)-1]
		}
	}
	if !utf8.Valid(b) || strings.IndexByte(string(b), 0) >= 0 {
		return "", false
	}
	return string(b), true
}

func stamp(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

func (e *Env) read(_ *rpc.Conn, p map[string]any) (any, error) {
	_, rel, root, err := e.target(p)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	fi, err := root.Lstat(rel)
	if err != nil {
		return nil, failed(err, rpc.NotFoundError(rel+" is not there"))
	}
	if !fi.Mode.IsRegular() {
		return nil, rpc.BadParam(rel+" is not a file", "path")
	}
	b, opened, err := root.Read(rel, MaxBytes)
	if err != nil {
		return nil, failed(err, rpc.BadParam("cannot read "+rel, "path"))
	}
	if err := single(fi, opened, rel); err != nil {
		return nil, err
	}
	truncated := fi.Size > MaxBytes
	s, ok := text(b, truncated)
	if !ok {
		return nil, rpc.BadParam(rel+" is not text", "path")
	}
	tag, err := root.Hash(rel)
	if err != nil {
		return nil, failed(err, rpc.BadParam("cannot read "+rel, "path"))
	}
	return map[string]any{"text": s, "size": fi.Size, "truncated": truncated, "mtime": stamp(fi.Mod), "etag": tag}, nil
}

func checkWritable(rel string) error {
	parts := strings.Split(fold(rel), "/")
	for _, dir := range parts[:len(parts)-1] {
		for _, d := range deniedDirs {
			if dir == d {
				return denied(fmt.Sprintf("%s is under %s/: a file there changes what an agent may run", rel, d))
			}
		}
	}
	name := parts[len(parts)-1]
	for _, n := range deniedNames {
		if name == n {
			return denied(rel + " is a settings or hooks file an agent's tools read")
		}
	}
	if !strings.HasSuffix(name, ".md") && !strings.HasSuffix(name, ".json") {
		return denied(rel + " is not a .md or .json file: only those are written")
	}
	return nil
}

func (e *Env) write(c *rpc.Conn, p map[string]any) (any, error) {
	agent, rel, root, err := e.target(p)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	body, ok := p["text"].(string)
	if !ok {
		return nil, rpc.BadParam("text is the whole new content", "text")
	}
	etag, ok := p["etag"].(string)
	if !ok {
		return nil, rpc.BadParam("etag is the etag read, or empty for a new file", "etag")
	}
	if len(body) > MaxBytes || !utf8.ValidString(body) || strings.IndexByte(body, 0) >= 0 {
		return nil, rpc.BadParam(fmt.Sprintf("text is UTF-8 text of at most %d bytes", MaxBytes), "text")
	}
	if err := e.writable(p["path"]); err != nil {
		return nil, err
	}
	if strings.HasSuffix(strings.ToLower(rel), ".json") && !json.Valid([]byte(body)) {
		return nil, rpc.BadParam("text is not valid JSON", "text")
	}
	defer e.locks.lock(e.fileKey(agent, p["path"]))()
	mode := os.FileMode(0o644)
	fi, err := root.Lstat(rel)
	switch {
	case fileon.IsUnreachable(err):
		return nil, failed(err, err)
	case err == nil && !fi.Mode.IsRegular():
		return nil, rpc.BadParam(rel+" is not a file", "path")
	case err == nil && fi.Size > MaxBytes:
		return nil, rpc.Refused(rel+" is over 1 MiB: file.read gives only its start, so it is not written back", "too_big", "")
	case err == nil && etag == "":
		return nil, rpc.Refused(rel+" exists: read it and write with its etag", "stale", "")
	case err == nil:
		have, terr := root.Hash(rel)
		if fileon.IsUnreachable(terr) {
			return nil, failed(terr, terr)
		}
		if terr != nil || have != etag {
			return nil, rpc.Refused(rel+" changed since that etag: read it again", "stale", "")
		}
		mode = fi.Mode.Perm()
	case etag != "":
		return nil, rpc.Refused(rel+" is gone since that etag: read it again", "stale", "")
	default:
		if pi, perr := root.Stat(path.Dir(rel)); perr != nil || !pi.Mode.IsDir() {
			return nil, rpc.BadParam("the folder of "+rel+" is not there", "path")
		}
	}
	if e.beforeReplace != nil {
		e.beforeReplace()
	}
	if err := root.Replace(rel, []byte(body), mode); err != nil {
		return nil, failed(err, rpc.BadParam("cannot write "+rel+": "+err.Error(), "path"))
	}
	nfi, err := root.Stat(rel)
	if err != nil {
		return nil, failed(err, err)
	}
	tag, err := root.Hash(rel)
	if err != nil {
		return nil, failed(err, err)
	}
	if e.Log != nil {
		who := c.Caller.Actor()
		if dev, _ := c.Caller.Info["name"].(string); dev != "" {
			who += " (" + dev + ")"
		}
		given, _ := p["path"].(string)
		if agent != "" && e.absolute(given) == "" {
			given += " in the worktree of " + agent
		}
		e.Log("  file.write by %s: %s (%d bytes)", who, given, len(body))
	}
	return map[string]any{"size": nfi.Size, "mtime": stamp(nfi.Mod), "etag": tag}, nil
}
