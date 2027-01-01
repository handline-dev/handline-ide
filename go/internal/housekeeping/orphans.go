package housekeeping

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

const (
	// OrphanEvery is how often the sweep looks, and OrphanMinAge how long a process must have run to be looked at, and how long ago an
	// agent's session must have ended to be over: one closed a moment ago may be coming back (a restart, a move).
	OrphanEvery  = int64(600)
	OrphanMinAge = 30 * time.Minute
)

// Proc is one running process: its parent, how long it has run, and its whole command line.
type Proc struct {
	PID, PPID int
	Age       time.Duration
	Command   string
}

// ours are the commands the agents' work leaves behind when its parent dies; each is stopped only where a session worked (leftOver).
var ours = []struct {
	kind string
	re   *regexp.Regexp
}{
	{"yes", regexp.MustCompile(`^(?:\S*/)?yes(?:\s|$)`)},
	{"headless Chrome", regexp.MustCompile(`--headless\b.*--user-data-dir=|--user-data-dir=.*--headless\b`)},
	{"vitest", regexp.MustCompile(`\bvitest\b`)},
	{"vite", regexp.MustCompile(`(?:^|[/\s])vite(?:\s|$)`)},
	{"go test binary", regexp.MustCompile(`^\S*/go-build[^\s]*\.test(?:\s|$)`)},
	{"Electron", regexp.MustCompile(`Electron\.app/Contents/MacOS/Electron|(?:^|/)electron(?:\s|$)`)},
}

var userDataDir = regexp.MustCompile(`--user-data-dir=(\S+)`)

func under(path, root string) bool {
	return root != "" && (path == root || strings.HasPrefix(path, root+string(filepath.Separator)))
}

// kindOf is which of the commands above a command line is, "" for none.
func kindOf(command string) string {
	for _, o := range ours {
		if o.re.MatchString(command) {
			return o.kind
		}
	}
	return ""
}

// session is what may have started a process, or still use it: an agent's last session, or a Claude Code running now.
type session struct {
	agent   string   // "" for one told by its record alone
	folders []string // where it works: its desk, and the agent's own folder (its browser's profile)
	began   int64    // when its conversation began, a resumed one's first start; 0 when not known
	closed  int64    // 0 while it runs
}

// board is what the sweep knows of the folders the agents work in.
type board struct {
	given    []string // the folders given to agents, and the one that holds the agents' own
	pinned   []string // those kept for someone's own work
	sessions []session
}

// use is a process as the rule sees it: the folders it uses (the one it works in, a browser's profile), when it started, and the agent
// whose detached job it is, "" for none.
type use struct {
	folders []string
	started int64
	job     string
}

// leftOver is whether the session a process served is over: one of its folders' sessions could have started it, and each began after it or
// closed over OrphanMinAge before now. What cannot be told stays: a folder the board gave to no agent, one kept for a person, a process
// started while no session worked there, and a job its agent still has a session for.
func (b board) leftOver(p use, now int64) bool {
	in := func(root string) bool {
		return slices.ContainsFunc(p.folders, func(f string) bool { return under(f, root) })
	}
	if !slices.ContainsFunc(b.given, in) || slices.ContainsFunc(b.pinned, in) {
		return false
	}
	served := false
	for _, s := range b.sessions {
		open := s.closed == 0 || s.closed > now-int64(OrphanMinAge.Seconds())
		if open && p.job != "" && s.agent == p.job {
			return false
		}
		if !slices.ContainsFunc(s.folders, in) {
			continue
		}
		if open && s.began <= p.started {
			return false
		}
		served = served || s.closed == 0 || p.started <= s.closed
	}
	return served
}

// desk is the given folder path lies in, else path: a session started in a folder of its desk works in the whole of it.
func (b board) desk(path string) string {
	path = paths.Resolved(path)
	if i := slices.IndexFunc(b.given, func(g string) bool { return under(path, g) }); i >= 0 {
		return b.given[i]
	}
	return path
}

// boardOf reads the board, and adds the sessions running now: one whose agent is marked closed, or that went back to an older
// conversation, is told by its record alone.
func (o *Orphans) boardOf(q db.Q, running []Running) (board, error) {
	given, pinned, err := db.DeskFolders(q)
	if err != nil {
		return board{}, err
	}
	b := board{given: resolved(given), pinned: resolved(pinned)}
	last, err := db.LastSessions(q)
	if err != nil {
		return b, err
	}
	for _, l := range last {
		s := session{agent: l.Agent, began: l.Began, closed: l.Closed, folders: []string{paths.Resolved(paths.AgentDir(o.Home, l.Agent))}}
		if path := worktreepaths.RecordedPath(l.Worktree); path != "" {
			s.folders = append(s.folders, b.desk(path))
		}
		b.sessions = append(b.sessions, s)
	}
	agents := b.sessions
	for _, r := range running {
		s := session{folders: []string{b.desk(r.Cwd)}}
		for _, a := range agents { // the browser of an agent of that desk is this session's too
			if slices.Contains(a.folders, s.folders[0]) {
				s.folders = append(s.folders, a.folders...)
			}
		}
		if s.began, err = db.ConversationBegan(q, r.SessionID); err != nil {
			return b, err
		}
		b.sessions = append(b.sessions, s)
	}
	b.given = append(b.given, paths.Resolved(filepath.Join(o.Home, "agents")))
	return b, nil
}

func resolved(list []string) []string {
	out := make([]string, len(list))
	for i, p := range list {
		out[i] = paths.Resolved(p)
	}
	return out
}

// Running is a Claude Code session running on this machine: the folder it works in and its conversation.
type Running struct{ Cwd, SessionID string }

// Orphans stops what an agent's session left running. It reads the process list every OrphanEvery seconds.
type Orphans struct {
	Home string
	Log  func(string)
	// Running is the sessions running now; an error when they cannot all be told, and then nothing is stopped.
	Running func() ([]Running, error)
	// JobOf is the agent whose detached job a process is, "" for none; an error when it cannot be told.
	JobOf func(pid int) (string, error)
	// List, Cwd and Stop are the machine: nil run ps, lsof and a SIGTERM followed by SIGKILL.
	List func() ([]Proc, error)
	Cwd  func(pid int) string
	Stop func(pid int) error
	// Done closes when the daemon stops; process reads must not keep its tick alive after that.
	Done <-chan struct{}

	checked int64
}

// Check runs the sweep at most every OrphanEvery seconds. Each process stopped is an event.
func (o *Orphans) Check(q db.Q, now int64) error {
	if o.checked != 0 && now-o.checked < OrphanEvery {
		return nil
	}
	o.checked = now
	stop := o.Stop
	if stop == nil {
		stop = terminate
	}
	procs, err := orphanRead(o.Done, func(ctx context.Context) ([]Proc, error) {
		if o.List != nil {
			return o.List()
		}
		return psList(ctx)
	})
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil
		}
		return err
	}
	procs = slices.DeleteFunc(procs, func(p Proc) bool {
		return p.PID <= 1 || p.PID == os.Getpid() || p.PID == os.Getppid() || p.PPID != 1 || p.Age < OrphanMinAge || kindOf(p.Command) == ""
	})
	if len(procs) == 0 {
		return nil
	}
	running, err := o.Running()
	if err != nil {
		return err
	}
	b, err := o.boardOf(q, running)
	if err != nil {
		return err
	}
	for _, p := range procs {
		cwd, err := orphanRead(o.Done, func(ctx context.Context) (string, error) {
			if o.Cwd != nil {
				return o.Cwd(p.PID), nil
			}
			return lsofCwd(ctx, p.PID), nil
		})
		if errors.Is(err, context.Canceled) {
			return nil
		}
		kind := kindOf(p.Command)
		job, err := o.JobOf(p.PID)
		if cwd == "" || err != nil {
			continue
		}
		u := use{folders: []string{paths.Resolved(cwd)}, started: now - int64(p.Age.Seconds()), job: job}
		if m := userDataDir.FindStringSubmatch(p.Command); m != nil {
			u.folders = append(u.folders, paths.Resolved(m[1]))
		}
		if !b.leftOver(u, now) {
			continue
		}
		select {
		case <-o.Done:
			return nil
		default:
		}
		if err := stop(p.PID); err != nil {
			o.Log(fmt.Sprintf("orphans: %s %d could not be stopped: %v", kind, p.PID, err))
			continue
		}
		cmd := p.Command
		if len(cmd) > 200 {
			cmd = cmd[:200]
		}
		if _, err := db.AddEvent(q, "", "orphan_stopped", db.KV{K: "pid", V: p.PID}, db.KV{K: "kind", V: kind}, db.KV{K: "age_s", V: int64(p.Age.Seconds())},
			db.KV{K: "cwd", V: cwd}, db.KV{K: "command", V: cmd}); err != nil {
			return err
		}
		o.Log(fmt.Sprintf("orphans: stopped %s %d (%s, up %dm, in %s)", kind, p.PID, filepath.Base(strings.Fields(cmd + " x")[0]), int(p.Age.Minutes()), cwd))
	}
	return nil
}

// psList is every process: pid, ppid, elapsed time and command line.
func psList(ctx context.Context) ([]Proc, error) {
	cmd := exec.CommandContext(ctx, "ps", "-Ao", "pid=,ppid=,etime=,command=")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	return parsePS(string(out)), nil
}

func parsePS(out string) []Proc {
	var procs []Proc
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		pid, e1 := strconv.Atoi(f[0])
		ppid, e2 := strconv.Atoi(f[1])
		age, ok := parseEtime(f[2])
		if e1 != nil || e2 != nil || !ok {
			continue
		}
		procs = append(procs, Proc{PID: pid, PPID: ppid, Age: age, Command: strings.Join(f[3:], " ")})
	}
	return procs
}

// parseEtime reads ps's elapsed time: [[dd-]hh:]mm:ss.
func parseEtime(s string) (time.Duration, bool) {
	var days int
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.Atoi(d)
		if err != nil {
			return 0, false
		}
		days, s = n, rest
	}
	parts := strings.Split(s, ":")
	if len(parts) < 2 || len(parts) > 3 {
		return 0, false
	}
	secs := 0
	for _, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil {
			return 0, false
		}
		secs = secs*60 + n
	}
	return time.Duration(days)*24*time.Hour + time.Duration(secs)*time.Second, true
}

// lsofCwd is the working directory of a process, "" when it cannot be read.
func lsofCwd(ctx context.Context, pid int) string {
	cmd := exec.CommandContext(ctx, "lsof", "-a", "-d", "cwd", "-Fn", "-p", strconv.Itoa(pid))
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "n") {
			return line[1:]
		}
	}
	return ""
}

// terminate asks a process to end and kills it if it is still there a moment later.
func terminate(pid int) error {
	if err := syscall.Kill(pid, syscall.SIGTERM); err != nil {
		return err
	}
	time.Sleep(2 * time.Second)
	if syscall.Kill(pid, 0) == nil {
		return syscall.Kill(pid, syscall.SIGKILL)
	}
	return nil
}
