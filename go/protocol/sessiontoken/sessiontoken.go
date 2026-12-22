// Package sessiontoken is the proof that a request comes from an agent's own session.
// There is no secret. hl launch records its own process id and start time for the agent it becomes in the protected store,
// which no agent session can write; the process it execs keeps that id, so every process the session starts descends from
// it. The daemon asks the kernel who is on the other end of a socket and accepts a verb only when that process descends from
// the recorded one. A name in the request proves nothing. A job a session starts detached (hl detach), whose parent is gone by the
// time it asks, is recorded the same way as one of the agent's jobs, kept apart from the sessions.
package sessiontoken

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"

	"github.com/handline/handline/go/kit/drops"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/secrets"
)

const (
	NS        = "session-tokens" // the store folder keeps its name; renaming it would orphan the records
	JobsNS    = "agent-jobs"     // the detached jobs an agent's session handed its proof to; never read as a running session
	FounderNS = owners.FounderNS // the daemon's key for the founder's own callers; hidden from sessions
	RelayNS   = "relay-keys"     // this home's account server grant and its static key for the relay; hidden from sessions
	maxDepth  = 64
)

// Tokens reads and writes the records of one store. Lookup is the kernel's answer for a pid; tests replace it.
type Tokens struct {
	Store  *protected.Store
	Lookup func(pid int) (peer.Proc, bool)
	Exe    func(pid int) string // a process's program; peer.Exe when nil
}

// New is the tokens kept for home.
func New(home string) *Tokens { return &Tokens{Store: protected.New(home), Lookup: peer.Lookup} }

// Record remembers pid (this process when 0) as one of agent's sessions, beside those recorded before that are still running: two
// launches of one agent can race, and the one that dies must not take the proof from the one that lives. False when the store cannot be
// written, which is what an agent's session gets.
func (t *Tokens) Record(agent string, pid int) bool {
	if pid == 0 {
		pid = os.Getpid()
	}
	info, ok := t.Lookup(pid)
	if !ok {
		return false
	}
	return t.add(NS, agent, session{pid: pid, start: info.Start})
}

// add records s in namespace ns for agent, beside the records there that are still running. False when the store cannot be written.
func (t *Tokens) add(ns, agent string, s session) bool {
	return t.locked(func() bool {
		lines := []string{s.line()}
		for _, r := range t.records(ns, agent) {
			if r.pid != s.pid && t.running(r) {
				lines = append(lines, r.line())
			}
		}
		return t.Store.Put(ns, agent, strings.Join(lines, "\n")) == nil
	})
}

// Forget drops pid from agent's sessions, once that process has exited. False when the store cannot be written.
func (t *Tokens) Forget(agent string, pid int) bool {
	return t.locked(func() bool {
		var lines []string
		for _, s := range t.records(NS, agent) {
			if s.pid != pid {
				lines = append(lines, fmt.Sprintf("%d %s", s.pid, s.start))
			}
		}
		return t.Store.Put(NS, agent, strings.Join(lines, "\n")) == nil
	})
}

// locked runs write holding the store's lock on the sessions, so a Record and a Forget, in this process or another (hl launch), never
// write over what the other just wrote. False when the lock cannot be taken.
func (t *Tokens) locked(write func() bool) bool {
	if t.Store.Ensure(NS) != nil {
		return false
	}
	f, err := os.OpenFile(filepath.Join(t.Store.Root, NS+".lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return false
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX) != nil {
		return false
	}
	return write()
}

// ErrNotChild refuses an adoption of a process that is not the asker's own running child.
var ErrNotChild = errors.New("that process is not a running child of the caller")

// Adopt records pid as one of agent's jobs, beside its jobs recorded before that are still running, when pid is a running child of parent.
// The job, and everything it starts, then proves to be agent as its session does, for as long as it runs.
func (t *Tokens) Adopt(agent string, pid, parent int) error {
	if agent == "" || pid <= 1 || parent <= 1 {
		return ErrNotChild
	}
	info, ok := t.Lookup(pid)
	if !ok || info.PPid != parent {
		return ErrNotChild
	}
	// The Claude Codes above the job now, while its parent lives, stay counted above it once it is reparented: a Claude it runs is
	// still nested.
	if !t.add(JobsNS, agent, session{pid: pid, start: info.Start, claudes: t.ClaudeAncestors(pid)}) {
		return errors.New("the protected store could not be written")
	}
	return nil
}

// ForgetJobs drops every job recorded for agent, as the agent goes. False when the store cannot be written.
func (t *Tokens) ForgetJobs(agent string) bool {
	return t.locked(func() bool { return t.Store.Delete(JobsNS, agent) == nil })
}

// JobAgents is each agent with jobs recorded, by name.
func (t *Tokens) JobAgents() []string {
	entries, _ := os.ReadDir(filepath.Join(t.Store.Root, JobsNS))
	var out []string
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") { // a write in flight
			out = append(out, e.Name())
		}
	}
	return out
}

type session struct {
	pid     int
	start   string
	claudes int // a job's: the Claude Codes above it when it was adopted
}

type proc struct {
	pid   int
	start string
}

func (s session) key() proc { return proc{s.pid, s.start} }

// line is how s is kept: "pid start", and a job's Claude count when it has any.
func (s session) line() string {
	if s.claudes > 0 {
		return fmt.Sprintf("%d %s %d", s.pid, s.start, s.claudes)
	}
	return fmt.Sprintf("%d %s", s.pid, s.start)
}

// sessions is what is recorded for agent: its sessions, then its jobs.
func (t *Tokens) sessions(agent string) []session {
	return append(t.records(NS, agent), t.records(JobsNS, agent)...)
}

// records is what one namespace keeps for agent, a "pid start" line each.
func (t *Tokens) records(ns, agent string) []session {
	kept, _ := t.Store.Get(ns, agent)
	var out []session
	for _, line := range strings.Split(kept, "\n") {
		head, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		started, count, _ := strings.Cut(rest, " ")
		if pid, err := strconv.Atoi(head); err == nil && head == strconv.Itoa(pid) && pid > 0 {
			claudes, _ := strconv.Atoi(count)
			out = append(out, session{pid, started, claudes})
		}
	}
	return out
}

func (t *Tokens) running(s session) bool {
	p, ok := t.Lookup(s.pid)
	return ok && p.Start == s.start // a reused pid has another start time
}

// Live reports whether any recorded session or job of agent still runs.
func (t *Tokens) Live(agent string) bool {
	for _, session := range t.sessions(agent) {
		if t.running(session) {
			return true
		}
	}
	return false
}

// Verify is whether process pid is, or descends from, a session or job recorded for agent.
func (t *Tokens) Verify(agent string, pid int) bool {
	if agent == "" || pid <= 0 {
		return false
	}
	recorded := t.sessions(agent)
	if len(recorded) == 0 {
		return false
	}
	for i := 0; i < maxDepth; i++ {
		p, ok := t.Lookup(pid)
		if !ok || pid <= 1 {
			return false
		}
		for _, s := range recorded {
			if pid == s.pid && p.Start == s.start {
				return true
			}
		}
		pid = p.PPid
	}
	return false
}

// AgentOf is the agent whose recorded session or job process pid is, or descends from; "" for any other process.
func (t *Tokens) AgentOf(pid int) string {
	if pid <= 0 {
		return ""
	}
	recorded := map[proc]string{} // each recorded session and job and its agent, a session first, then the first by name
	for _, ns := range []string{NS, JobsNS} {
		entries, err := os.ReadDir(filepath.Join(t.Store.Root, ns))
		if err != nil && (ns == NS || !errors.Is(err, fs.ErrNotExist)) {
			return ""
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name())
		}
		sort.Strings(names)
		for _, n := range names {
			for _, s := range t.records(ns, n) {
				if _, ok := recorded[s.key()]; !ok {
					recorded[s.key()] = n
				}
			}
		}
	}
	for i := 0; i < maxDepth && pid > 1; i++ { // the nearest recorded session or job above pid
		p, ok := t.Lookup(pid)
		if !ok {
			break
		}
		if n, ok := recorded[proc{pid, p.Start}]; ok {
			return n
		}
		pid = p.PPid
	}
	return ""
}

// SessionsReadable is nil when the recorded sessions and jobs can be told: each directory is read, or does not exist (no agent
// has one). Any other failure means AgentOf cannot say who a process is, and its "" is not an answer.
func (t *Tokens) SessionsReadable() error {
	for _, ns := range []string{NS, JobsNS} {
		if _, err := os.ReadDir(filepath.Join(t.Store.Root, ns)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// IsClaude is whether a program path is Claude Code: the claude command, or its versioned binary in the folder the
// installer keeps them in. A copy run through node shows up as node and is not told.
func IsClaude(path string) bool {
	if path == "" {
		return false
	}
	return filepath.Base(path) == "claude" || strings.Contains(path, "/claude/versions/") ||
		strings.Contains(path, "/claude-code/") || strings.Contains(path, "/@anthropic-ai/claude")
}

// ClaudeAncestors is how many Claude Code processes sit above pid (this process when 0) in the process tree.
func (t *Tokens) ClaudeAncestors(pid int) int {
	if pid == 0 {
		pid = os.Getpid()
	}
	jobs := t.jobClaudes()
	count := 0
	for i := 0; i < maxDepth; i++ {
		info, ok := t.Lookup(pid)
		if !ok {
			break
		}
		if n, ok := jobs[proc{pid, info.Start}]; ok { // a detached job: its parent is gone, the count above it was kept
			count += n
			break
		}
		if info.PPid <= 1 {
			break
		}
		pid = info.PPid
		if IsClaude(t.exe(pid)) {
			count++
		}
	}
	return count
}

// jobClaudes is each recorded job and the Claude Codes that were above it.
func (t *Tokens) jobClaudes() map[proc]int {
	out := map[proc]int{}
	entries, _ := os.ReadDir(filepath.Join(t.Store.Root, JobsNS))
	for _, e := range entries {
		for _, j := range t.records(JobsNS, e.Name()) {
			out[j.key()] = j.claudes
		}
	}
	return out
}

func (t *Tokens) exe(pid int) string {
	if t.Exe != nil {
		return t.Exe(pid)
	}
	return peer.Exe(pid)
}

// Nested is whether pid runs under a Claude Code that itself runs under another.
func (t *Tokens) Nested(pid int) bool { return t.ClaudeAncestors(pid) >= 2 }

// Ancestor is a process above another: its pid and the base name of its program.
type Ancestor struct {
	PID     int
	Program string
}

// Chain is each process above pid (this process when 0), for a record of who issued a command.
func (t *Tokens) Chain(pid int) []Ancestor {
	if pid == 0 {
		pid = os.Getpid()
	}
	var out []Ancestor
	for i := 0; i < maxDepth; i++ {
		info, ok := t.Lookup(pid)
		if !ok || info.PPid <= 1 {
			break
		}
		pid = info.PPid
		prog := "?"
		if exe := peer.Exe(pid); exe != "" {
			prog = filepath.Base(exe)
		}
		out = append(out, Ancestor{pid, prog})
	}
	return out
}

// HiddenFolders are the key folders a session must not read: the founder's key and the app's device token beside it, the founder's
// secrets, the device tokens a home keeps for its masters, and the files a person dropped on a window here from another machine.
func (t *Tokens) HiddenFolders() []string {
	return []string{filepath.Join(t.Store.Root, FounderNS), filepath.Join(t.Store.Root, secrets.NS), filepath.Join(t.Store.Root, RelayNS), filepath.Join(t.Store.Root, joined.NS),
		filepath.Join(t.Store.Root, drops.NS)}
}

// EnsureKeyFolders makes the folders exist before a launch hides them; quietly nothing when the store is unwritable.
func (t *Tokens) EnsureKeyFolders() {
	_ = t.Store.Ensure(FounderNS)
	_ = t.Store.Ensure(secrets.NS)
	_ = t.Store.Ensure(RelayNS)
	_ = t.Store.Ensure(joined.NS)
	_ = t.Store.Ensure(drops.NS)
}

func newKey() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // no randomness is no key: fail closed
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

func equal(kept, given string) bool {
	return kept != "" && given != "" && subtle.ConstantTimeCompare([]byte(kept), []byte(given)) == 1
}

// EnsureFounderKey makes the founder key when there is none. False when the store cannot be written.
func (t *Tokens) EnsureFounderKey() bool {
	if t.FounderKeyHeld() != "" {
		return true
	}
	return t.Store.Put(FounderNS, "key", newKey()) == nil
}

// FounderKeyHeld is the founder key, for the founder's own client; "" inside a session's sandbox.
func (t *Tokens) FounderKeyHeld() string {
	v, _ := t.Store.Get(FounderNS, "key")
	return strings.TrimSpace(v)
}

// FounderKeyOK is whether key is the founder's.
func (t *Tokens) FounderKeyOK(key string) bool { return equal(t.FounderKeyHeld(), key) }
