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
	"strings"
	"sync"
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

// Worktree is a worktree of a moved folder's repository: Inside one of the folders, its files come with that folder; else it is made
// again from the repository and Deleted are the files git tracks that its working tree removed.
type Worktree struct {
	Path    string   `json:"path"`
	Inside  bool     `json:"inside,omitempty"`
	Deleted []string `json:"deleted,omitempty"`
}

// Manifest is what a move carries: the folders, and the worktrees of their repositories.
type Manifest struct {
	Folders   []string   `json:"folders"`
	Worktrees []Worktree `json:"worktrees"`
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

// Ops are the runner.project ops of a move.
var Ops = []string{"pack", "read", "unpack", "write", "unpacked", "abort", "remove"}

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

// Serve runs op of a move on this machine for the master: "pack" starts the source's stream and answers its manifest, "read" is its next
// piece; "unpack" checks the manifest's paths are free here and starts the target's, "write" gives it the next piece, "unpacked" ends it
// and puts what arrived in place; "abort" gives either up; "remove" removes what a move left behind once it is no longer needed. p's
// "machine" is the name of this machine, which a refusal says, as the master that asks it may sit at another one.
func Serve(op string, p map[string]any) (map[string]any, error) {
	id, _ := p["id"].(string)
	machine, _ := p["machine"].(string)
	if machine == "" {
		return nil, refuse("machine", "machine is the runner's own name as the main computer knows it")
	}
	if op != "remove" && !idPattern.MatchString(id) {
		return nil, refuse("id", "id is a move's id, as NewID makes it")
	}
	switch op {
	case "pack":
		folders, err := strs(p, "folders")
		if err != nil {
			return nil, err
		}
		m, err := startPack(id, folders, machine)
		if err != nil {
			return nil, err
		}
		return map[string]any{"manifest": m}, nil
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
	case "abort":
		abort(id)
		return map[string]any{"accepted": true}, nil
	case "remove":
		list, err := strs(p, "paths")
		if err != nil {
			return nil, err
		}
		return map[string]any{"removed": remove(list)}, nil
	}
	return nil, refuse("op", "op is %s, not %s", strings.Join(Ops, ", "), op)
}

// seqOf takes p's seq as the master's own machine passes it (an int) or as a link decodes it (a json.Number).
func seqOf(s *stream, p map[string]any) error {
	n, ok := rpc.AsInt(p["seq"])
	if i, isInt := p["seq"].(int); isInt {
		n, ok = int64(i), true
	}
	if !ok || n != s.next {
		return refuse("seq", "seq is %d, the next piece", s.next)
	}
	s.next++
	return nil
}

func readNext(id, machine string, p map[string]any) (map[string]any, error) {
	s, err := streamOf(id, machine)
	if err != nil {
		return nil, err
	}
	defer touched(s)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pack == nil {
		return nil, refuse("op", "move %s is not packed here", id)
	}
	if err := seqOf(s, p); err != nil {
		return nil, err
	}
	buf := make([]byte, Chunk)
	n, err := io.ReadFull(s.pack.r, buf)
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
	if err := s.un.finish(sum); err != nil {
		return nil, err
	}
	return map[string]any{"made": s.un.m.Paths()}, nil
}

// remove removes each path a move left on its old machine, and then each folder that held one if nothing else is left in it. A
// relative path, the home folder and the folders above it are never removed.
func remove(list []string) int {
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
		if os.RemoveAll(p) == nil {
			n++
		}
		if dir := filepath.Dir(p); strings.HasSuffix(dir, ".worktrees.noindex") || strings.HasSuffix(dir, ".worktrees") {
			os.Remove(dir) // a worktrees folder left empty; Remove takes no folder with anything in it
		}
	}
	return n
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

// How long the master waits on each step of a move's copy: the plan reads git in every worktree, and the last step checks out each
// worktree's files again.
const (
	PackWait     = 5 * time.Minute
	PieceWait    = 2 * time.Minute
	UnpackedWait = 30 * time.Minute
	abortWait    = 30 * time.Second
)

// Carry copies folders from one machine to the other at the same paths, as a move does: each piece of from's stream goes on to to as it
// comes. A failure gives both sides up, which leaves nothing on to, and says why; done, it answers what was carried.
func Carry(from, to Remote, folders []string) (Manifest, error) {
	id := NewID()
	var m Manifest
	got, err := from.Project("pack", map[string]any{"id": id, "folders": folders}, PackWait)
	if err != nil {
		return m, fmt.Errorf("%s could not pack it: %w", from.Name(), err)
	}
	b, _ := json.Marshal(got["manifest"])
	if err := json.Unmarshal(b, &m); err != nil || len(m.Folders) == 0 {
		_, _ = from.Project("abort", map[string]any{"id": id}, abortWait)
		return m, fmt.Errorf("%s answered no manifest", from.Name())
	}
	if _, err := to.Project("unpack", map[string]any{"id": id, "manifest": got["manifest"]}, PieceWait); err != nil {
		_, _ = from.Project("abort", map[string]any{"id": id}, abortWait)
		return m, fmt.Errorf("%s cannot take it: %w", to.Name(), err)
	}
	giveUp := func(err error) (Manifest, error) {
		_, _ = from.Project("abort", map[string]any{"id": id}, abortWait)
		_, _ = to.Project("abort", map[string]any{"id": id}, abortWait)
		return m, err
	}
	for seq := 0; ; seq++ {
		piece, err := from.Project("read", map[string]any{"id": id, "seq": seq}, PieceWait)
		if err != nil {
			return giveUp(fmt.Errorf("reading it on %s failed: %w", from.Name(), err))
		}
		if data, _ := piece["data"].(string); data != "" {
			if _, err := to.Project("write", map[string]any{"id": id, "seq": seq, "data": data}, PieceWait); err != nil {
				return giveUp(fmt.Errorf("writing it on %s failed: %w", to.Name(), err))
			}
		} else if eof, _ := piece["eof"].(bool); !eof {
			return giveUp(fmt.Errorf("%s sent an empty piece", from.Name()))
		}
		if eof, _ := piece["eof"].(bool); eof {
			sum, _ := piece["sha256"].(string)
			if _, err := to.Project("unpacked", map[string]any{"id": id, "sha256": sum}, UnpackedWait); err != nil {
				if !IsRefusal(err) { // unanswered: it may have put the copy in place after all, which the project does not use
					_, _ = to.Project("remove", map[string]any{"paths": m.Paths()}, PieceWait)
				}
				return giveUp(fmt.Errorf("%s could not put it in place: %w", to.Name(), err))
			}
			return m, nil
		}
	}
}

// Here is this machine as a move reaches it, by the name people know it by.
type Here struct{ Label string }

func (h Here) Project(op string, p map[string]any, _ time.Duration) (map[string]any, error) {
	return Serve(op, WithMachine(p, h.Label))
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

func (h Here) Name() string { return h.Label }

// IsRefusal is whether err is a machine's answer that it will not (a Refusal here, an rpc error over a link), not a call that went
// unanswered.
func IsRefusal(err error) bool {
	var r *Refusal
	var e *rpc.Error
	return errors.As(err, &r) || errors.As(err, &e)
}
