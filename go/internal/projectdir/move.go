package projectdir

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// A move copies a project's folders to another machine at the same paths: the source packs them into one stream (each folder whole, and
// each worktree of its repository outside it as git keeps it plus its uncommitted changes), the master carries the stream in pieces, and
// the target unpacks it beside the paths and puts it in place only once all of it arrived. Each machine serves its side for itself
// (runner.project on a runner, Serve on the master's own).

// Chunk bounds the bytes one read or write carries, under the link's message limit once in base64.
const Chunk = 512 << 10

// streamIdle is how long a stream waits for its next call before it is given up and what it staged removed.
const streamIdle = 5 * time.Minute

// IgnoredFolderLimit is the size over which a git-ignored folder is not carried: what it holds (dependencies, build output) is made
// again where the project goes, and a dataset or weights that cannot be stays where it is.
const IgnoredFolderLimit = 100 << 20

// Worktree is a worktree of a moved folder's repository: Inside one of the folders, its files come with that folder; else it is made
// again from the repository (Of, the folder that keeps it) on its Branch, or detached at Head, and Deleted are the files git tracks
// that its working tree removed.
type Worktree struct {
	Path    string   `json:"path"`
	Of      string   `json:"of,omitempty"`
	Branch  string   `json:"branch,omitempty"`
	Head    string   `json:"head,omitempty"`
	Inside  bool     `json:"inside,omitempty"`
	Deleted []string `json:"deleted,omitempty"`
	// Staged are the files whose change was staged in its index, which a clone made again gets back (a checkout keeps no index).
	Staged []string `json:"staged,omitempty"`
}

// Repo is what a move knows of a folder that is a git checkout. Origin is where the target may clone it from, "" when it may not (no
// remote, an unborn branch, or a worktree of it inside it); Cloned says it was cloned there, so only what the remote lacks is carried:
// the commits it does not have, the files its working tree changed or git ignores. Kept are the ignored folders over
// IgnoredFolderLimit, which are not carried and stay where they are.
type Repo struct {
	Folder  string   `json:"folder"`
	Origin  string   `json:"origin,omitempty"`
	Cloned  bool     `json:"cloned,omitempty"`
	Branch  string   `json:"branch,omitempty"`
	Head    string   `json:"head,omitempty"`
	Deleted []string `json:"deleted,omitempty"`
	Staged  []string `json:"staged,omitempty"`
	Kept    []string `json:"kept,omitempty"`
}

// Manifest is what a move carries: the folders, the worktrees of their repositories, and what is known of each folder that is one.
type Manifest struct {
	Folders   []string   `json:"folders"`
	Worktrees []Worktree `json:"worktrees"`
	Repos     []Repo     `json:"repos,omitempty"`
}

// Repo is the entry of folder, nil when it is no git checkout.
func (m Manifest) Repo(folder string) *Repo {
	for i := range m.Repos {
		if m.Repos[i].Folder == folder {
			return &m.Repos[i]
		}
	}
	return nil
}

// Cloned are the folders cloned on the target.
func (m Manifest) Cloned() []string {
	var out []string
	for _, r := range m.Repos {
		if r.Cloned {
			out = append(out, r.Folder)
		}
	}
	return out
}

// Kept are the ignored folders left where they are, over all folders.
func (m Manifest) Kept() []string {
	var out []string
	for _, r := range m.Repos {
		out = append(out, r.Kept...)
	}
	return out
}

// Paths are the paths the manifest makes on the target, outside one another: the folders, then each worktree not inside one.
func (m Manifest) Paths() []string {
	out := append([]string{}, m.Folders...)
	for _, w := range m.Worktrees {
		if !w.Inside {
			out = append(out, w.Path)
		}
	}
	return out
}

// checkAsked refuses a manifest a source answered that is not of the move asked of it: its folders are not folders, a repository or
// worktree of it is none of theirs, or it calls cloned a folder not in cloned. The target makes every path a manifest names, so a
// source is not taken at its word for them.
func (m Manifest) checkAsked(folders, cloned []string) error {
	if len(m.Folders) != len(folders) {
		return fmt.Errorf("it names %d folders, not the %d asked for", len(m.Folders), len(folders))
	}
	for i, f := range folders {
		if filepath.Clean(m.Folders[i]) != filepath.Clean(f) {
			return fmt.Errorf("it names %s, which was not asked for", m.Folders[i])
		}
	}
	seen := map[string]bool{}
	for _, r := range m.Repos {
		if !slices.Contains(m.Folders, r.Folder) || seen[r.Folder] {
			return fmt.Errorf("it names the repository %s, which is no folder asked for or is named twice", r.Folder)
		}
		seen[r.Folder] = true
		if r.Cloned != slices.Contains(cloned, r.Folder) {
			return fmt.Errorf("it says %s was cloned on the target when it was not, or the other way", r.Folder)
		}
	}
	for _, w := range m.Worktrees {
		inside := insideOne(w.Path, m.Folders)
		if !slices.Contains(m.Folders, w.Of) || w.Inside != inside || !inside && !besideOne(w.Path, m.Folders) {
			return fmt.Errorf("it names the worktree %s, which is not in the folders asked for or their agents' worktrees", w.Path)
		}
	}
	return nil
}

// insideOne is whether path is one of folders or inside one.
func insideOne(path string, folders []string) bool {
	return slices.ContainsFunc(folders, func(f string) bool { return within(path, f) })
}

// besideOne is whether path is in the agents' worktrees beside one of folders.
func besideOne(path string, folders []string) bool {
	return slices.ContainsFunc(folders, func(f string) bool { return within(path, f+".worktrees.noindex") || within(path, f+".worktrees") })
}

// Ops are the runner.project ops of a move.
var Ops = []string{"plan", "have", "pack", "read", "unpack", "write", "unpacked", "status", "abort", "remove"}

var idPattern = regexp.MustCompile(`^[A-Z2-7]{26}$`)

// NewID is a move's stream id.
func NewID() string { return rand.Text() }

// stream is one side of a move under way on this machine.
type stream struct {
	mu    sync.Mutex
	timer *time.Timer
	next  int64 // the seq the next read or write carries
	pack  *packing
	un    *unpacking
}

var (
	streamsMu sync.Mutex
	streams   = map[string]*stream{}
)

func streamOf(id, machine string) (*stream, error) {
	streamsMu.Lock()
	defer streamsMu.Unlock()
	s := streams[id]
	if s == nil {
		return nil, refuse("", "no move %s under way on %s: it ended or was given up", id, machine)
	}
	s.timer.Reset(streamIdle)
	return s, nil
}

// touched starts s's idle wait again once a call on it ended: the time a call waited is no idle time.
func touched(s *stream) { s.timer.Reset(streamIdle) }

func addStream(id string, s *stream) error {
	streamsMu.Lock()
	defer streamsMu.Unlock()
	if streams[id] != nil {
		return refuse("", "move %s is under way already", id)
	}
	s.timer = time.AfterFunc(streamIdle, func() { abort(id) })
	streams[id] = s
	return nil
}

// abort ends stream id, if it is still under way, and removes what it staged.
func abort(id string) {
	streamsMu.Lock()
	s := streams[id]
	delete(streams, id)
	streamsMu.Unlock()
	if s == nil {
		return
	}
	s.timer.Stop()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pack != nil {
		s.pack.stop()
	}
	if s.un != nil {
		s.un.stop()
	}
}

func drop(id string) {
	streamsMu.Lock()
	if s := streams[id]; s != nil {
		s.timer.Stop()
	}
	delete(streams, id)
	streamsMu.Unlock()
}

// Serve runs op of a move on this machine for the master: "plan" answers the manifest of folders, "have" what the clones at paths hold; "pack" starts the source's stream and answers its manifest, "read" is its next
// piece; "unpack" checks the manifest's paths are free here and starts the target's, "write" gives it the next piece, "unpacked" ends it
// and puts what arrived in place; "abort" gives either up; "remove" removes what a move left behind once it is no longer needed. p's
// "machine" is the name of this machine, which a refusal says, as the master that asks it may sit at another one.
func Serve(op string, p map[string]any) (map[string]any, error) {
	id, _ := p["id"].(string)
	machine, _ := p["machine"].(string)
	if machine == "" {
		return nil, refuse("machine", "machine is the runner's own name as the main computer knows it")
	}
	if op != "remove" && op != "plan" && op != "have" && !idPattern.MatchString(id) {
		return nil, refuse("id", "id is a move's id, as NewID makes it")
	}
	switch op {
	case "plan":
		folders, err := strs(p, "folders")
		if err != nil {
			return nil, err
		}
		m, err := plan(folders, machine, nil)
		if err != nil {
			return nil, err
		}
		return map[string]any{"manifest": m}, nil
	case "have":
		list, err := strs(p, "paths")
		if err != nil {
			return nil, err
		}
		return map[string]any{"have": haveOf(list)}, nil
	case "pack":
		folders, err := strs(p, "folders")
		if err != nil {
			return nil, err
		}
		cloned, have, err := clonedOf(p)
		if err != nil {
			return nil, err
		}
		m, size, err := startPack(id, folders, machine, cloned, have)
		if err != nil {
			return nil, err
		}
		return map[string]any{"manifest": m, "bytes": size}, nil
	case "read":
		return readNext(id, machine, p)
	case "unpack":
		var m Manifest
		b, _ := json.Marshal(p["manifest"])
		if err := json.Unmarshal(b, &m); err != nil || len(m.Folders) == 0 {
			return nil, refuse("manifest", "manifest is what pack answered")
		}
		if err := startUnpack(id, m); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	case "write":
		return writeNext(id, machine, p)
	case "unpacked":
		sum, _ := p["sha256"].(string)
		return finishUnpack(id, sum, machine)
	case "status":
		return map[string]any{"made": placedOf(id)}, nil
	case "abort":
		abort(id)
		return map[string]any{"accepted": true}, nil
	case "remove":
		list, err := strs(p, "paths")
		if err != nil {
			return nil, err
		}
		var keep []string
		if _, has := p["keep"]; has {
			if keep, err = strs(p, "keep"); err != nil {
				return nil, err
			}
		}
		return map[string]any{"removed": remove(list, keep)}, nil
	}
	return nil, refuse("op", "op is %s, not %s", strings.Join(Ops, ", "), op)
}

// placing is, by move id, how many worktrees the target has made again while it puts the copy in place, which the master asks of it
// ("status") since "unpacked" does not answer until all are.
var (
	placingMu sync.Mutex
	placing   = map[string]*atomic.Int64{}
)

// startPlacing keeps n as id's count until the function it answers is called.
func startPlacing(id string, n *atomic.Int64) (done func()) {
	placingMu.Lock()
	placing[id] = n
	placingMu.Unlock()
	return func() {
		placingMu.Lock()
		delete(placing, id)
		placingMu.Unlock()
	}
}

func placedOf(id string) int64 {
	placingMu.Lock()
	defer placingMu.Unlock()
	if n := placing[id]; n != nil {
		return n.Load()
	}
	return 0
}

func readNext(id, machine string, p map[string]any) (map[string]any, error) {
	s, err := streamOf(id, machine)
	if err != nil {
		return nil, err
	}
	defer touched(s)
	s.mu.Lock()
	if s.pack == nil {
		s.mu.Unlock()
		return nil, refuse("op", "move %s is not packed here", id)
	}
	if err := seqOf(s, p); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	buf := make([]byte, Chunk)
	n, err := io.ReadFull(s.pack.r, buf)
	s.mu.Unlock() // abort takes the stream's lock itself
	switch {
	case err == nil:
		return map[string]any{"data": base64.StdEncoding.EncodeToString(buf[:n])}, nil
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		sum := s.pack.sum()
		drop(id)
		return map[string]any{"data": base64.StdEncoding.EncodeToString(buf[:n]), "eof": true, "sha256": sum}, nil
	}
	abort(id)
	return nil, err
}

func writeNext(id, machine string, p map[string]any) (map[string]any, error) {
	s, err := streamOf(id, machine)
	if err != nil {
		return nil, err
	}
	defer touched(s)
	s.mu.Lock()
	if s.un == nil {
		s.mu.Unlock()
		return nil, refuse("op", "move %s is not unpacked here", id)
	}
	if err := seqOf(s, p); err != nil {
		s.mu.Unlock()
		return nil, err
	}
	data, err := base64.StdEncoding.DecodeString(fmt.Sprint(p["data"]))
	if err != nil {
		s.mu.Unlock()
		return nil, refuse("data", "data is base64")
	}
	_, err = s.un.w.Write(data)
	s.mu.Unlock()
	if err != nil {
		abort(id)
		return nil, err
	}
	return map[string]any{"accepted": true}, nil
}

func finishUnpack(id, sum, machine string) (map[string]any, error) {
	s, err := streamOf(id, machine)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.un == nil {
		return nil, refuse("op", "move %s is not unpacked here", id)
	}
	drop(id)
	defer startPlacing(id, s.un.placed)()
	if err := s.un.finish(sum); err != nil {
		return nil, err
	}
	return map[string]any{"made": s.un.m.Paths()}, nil
}

// remove removes each path a move left on its old machine, and then each folder that held one if nothing else is left in it. A
// relative path, the home folder and the folders above it are never removed, nor is a folder of keep or what is in one.
func remove(list, keep []string) int {
	n := 0
	home := paths.UserHome()
	for _, p := range list {
		p = filepath.Clean(p)
		if !filepath.IsAbs(p) || p == "/" || home != "" && isOrAbove(p, home) {
			continue
		}
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		if removeKeeping(p, keep) {
			n++
		}
		if dir := filepath.Dir(p); strings.HasSuffix(dir, ".worktrees.noindex") || strings.HasSuffix(dir, ".worktrees") {
			os.Remove(dir) // a worktrees folder left empty; Remove takes no folder with anything in it
		}
	}
	return n
}

// removeKeeping removes p but each folder of keep, and the folders that lead to one, which stay with what they hold; it says whether
// it removed what it meant to.
func removeKeeping(p string, keep []string) bool {
	var leads bool
	for _, k := range keep {
		if within(p, k) {
			return true // p is a folder to keep, or inside one
		}
		if within(k, p) {
			leads = true
		}
	}
	if !leads {
		return os.RemoveAll(p) == nil
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		return false
	}
	ok := true
	for _, e := range ents {
		ok = removeKeeping(filepath.Join(p, e.Name()), keep) && ok
	}
	return ok
}

func strs(p map[string]any, k string) ([]string, error) {
	list, ok := p[k].([]any)
	if s, isStrs := p[k].([]string); isStrs {
		return s, nil
	}
	if !ok || len(list) == 0 {
		return nil, refuse(k, "%s is a list of absolute paths", k)
	}
	out := make([]string, 0, len(list))
	for _, v := range list {
		s, ok := v.(string)
		if !ok || !filepath.IsAbs(s) {
			return nil, refuse(k, "%s is a list of absolute paths", k)
		}
		out = append(out, filepath.Clean(s))
	}
	return out, nil
}

// within is whether path is dir or inside it.
func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// WithMachine is p naming machine as the one it runs on, for its refusals (Serve), when p names none; p itself is left as it was.
func WithMachine(p map[string]any, machine string) map[string]any {
	if m, _ := p["machine"].(string); m != "" || machine == "" {
		return p
	}
	q := make(map[string]any, len(p)+1)
	maps.Copy(q, p)
	q["machine"] = machine
	return q
}

// IsRefusal is whether err is a machine's answer that it will not (a Refusal here, an rpc error over a link), not a call that went
// unanswered.
func IsRefusal(err error) bool {
	var r *Refusal
	var e *rpc.Error
	return errors.As(err, &r) || errors.As(err, &e)
}
