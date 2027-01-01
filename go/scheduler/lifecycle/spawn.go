package lifecycle

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/scheduler/worktreesetup"
)

const (
	// StartedTimeoutS is how long to wait for a launched agent to show up in the process table before saying it did not: `hl launch`
	// execs claude, which takes a few seconds to be visible.
	StartedTimeoutS = 20
)

// gitTimeout is how long a git command may run; a var so a test can shorten it.
var gitTimeout = 120 * time.Second

// Host is the terminal host's worktree and terminal calls that the daemon's terminal channel does not carry.
type Host interface {
	Available() bool
	Missing() string
	// OpenTerminal runs cmd in a new terminal in cwd; handle "" with why "" is a terminal started whose handle could not be read.
	OpenTerminal(cmd, cwd, title, agent string) (handle, why string)
}

// Spawns starts an agent in a desk it takes from its project's worktree pool (Desks). A new desk and a new branch
// start from the fetched origin/<base>: work lands by push, so the checkout's local <base> may be stale or even another history.
type Spawns struct {
	Q        db.Q
	Host     Host
	Launch   Launch
	Delivery Delivery
	Roster   *team.Roster
	// Desks is the project's worktree pool a spawn takes its desk from; nil refuses every spawn.
	Desks Desks
	// Disk is the machine agent's project is on, or why it cannot be reached now (worktreepool.Pool.Disk); nil is this machine.
	Disk  func(agent string) (worktreepool.Disk, string)
	Now   func() time.Time
	Locks *AgentLocks
	// TrustFolder marks folder trusted in every account agent's vendor may start it on, so the session opens without the folder-trust
	// dialog. nil: nothing is marked.
	TrustFolder func(agent, folder string)
	// OnLaunch is told each time a launch has begun (NoteLaunch); nil tells no one.
	OnLaunch func(agent string)
}

var _ Spawner = (*Spawns)(nil)

// NoteLaunch records that the daemon has begun a launch for agent (the "launching" event, which the view reads as starting) and tells
// on, so the view shows it now: hl launch keeps its own start only once it runs, which under load can be many seconds later.
func NoteLaunch(q db.Q, on func(agent string), agent string, preparedBefore int64) error {
	if _, err := db.AddEvent(q, agent, "launching", db.KV{K: "prepared_before", V: preparedBefore}); err != nil {
		return err
	}
	if on != nil {
		on(agent)
	}
	return nil
}

// NoteMaking records that agent's worktree is being made (db.MakingWorktree) and tells on, so the view shows it now.
func NoteMaking(q db.Q, on func(agent string), agent string) error {
	if _, err := db.AddEvent(q, agent, db.MakingWorktree); err != nil {
		return err
	}
	if on != nil {
		on(agent)
	}
	return nil
}

// took records that agent's launch went into terminal handle at dir and has begun; an unknown handle ("") records nothing.
func (s *Spawns) took(agent, handle, dir string, preparedBefore int64) error {
	if handle == "" {
		return nil
	}
	if err := sessionstate.Terminal(s.Q, agent, handle, dir); err != nil {
		return err
	}
	return NoteLaunch(s.Q, s.OnLaunch, agent, preparedBefore)
}

// disk is the machine agent's project is on, or why it cannot be reached now.
func (s *Spawns) disk(agent string) (worktreepool.Disk, string) {
	if s.Disk != nil {
		if d, why := s.Disk(agent); d != nil || why != "" {
			return d, why
		}
	}
	return worktreepool.Local{}, ""
}

func (s *Spawns) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// confirmSession is "" once a session is actually running for agent; otherwise the warning StartIn and Spawn return instead of
// "started": a terminal handle back from the host is not a session - oh-my-zsh's own update prompt once ate a launch command whole and
// left a bare shell, "started" regardless.
func (s *Spawns) confirmSession(agent, handle string) string {
	if _, _, onRunner := term.OnRunner(handle); onRunner {
		return "" // the session is on the runner: this machine's process table cannot show it, so waiting for it only runs the wait out
	}
	if s.Delivery.WaitForSession(agent, StartedTimeoutS, "") {
		return ""
	}
	return fmt.Sprintf("no session is running in it after %ds - the terminal is there and claude is not. Go and look (t): whatever it printed is on that shell.", StartedTimeoutS)
}

// git runs git as (exit code, stdout), stdout cleaned at the source so a caller that embeds it in a message it returns need not
// sanitise it first. The error is git not running at all (not installed, no such directory, timed out).
func git(g gitrun.Git, cwd string, args ...string) (int, string, error) {
	r := g.Git(cwd, gitTimeout, args...)
	if r.RC < 0 {
		return 0, "", fmt.Errorf("git %s: %s", strings.Join(args, " "), strings.TrimSpace(r.Stderr))
	}
	return r.RC, textsafe.Oneline(strings.TrimSpace(r.Stdout)), nil
}

func hasCommit(g gitrun.Git, repo, ref string) (bool, error) {
	code, _, err := git(g, repo, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return code == 0 && err == nil, err
}

// PickBase is the ref to branch from and why: origin/<base> once fetched, local <base> only when there is no origin/<base>. An empty ref
// means there is nothing to branch from: a human has to act. git runs on g's machine, the project's.
func PickBase(g gitrun.Git, repo, base string) (ref, why string, err error) {
	if _, _, err := git(g, repo, gitrun.WithoutAutoMaintenance("fetch", "-q", "origin")...); err != nil {
		return "", "", err
	}
	have, err := hasCommit(g, repo, base)
	if err != nil {
		return "", "", err
	}
	if !have {
		// `git worktree add ... <base>` would die on the name (legacy repos have no main).
		if have, err := hasCommit(g, repo, "origin/"+base); err != nil || have {
			return "origin/" + base, fmt.Sprintf("no local %s; using origin/%s", base, base), err
		}
		_, head, err := git(g, repo, "symbolic-ref", "--short", "-q", "HEAD")
		if err != nil {
			return "", "", err
		}
		if head != "" {
			if have, err := hasCommit(g, repo, head); err != nil || have {
				return head, fmt.Sprintf("no %s here; using the checked-out %s", base, head), err
			}
		}
		return "", fmt.Sprintf("%s has no %s branch and no commit to branch from - make a first commit there", repo, base), nil
	}
	if have, err := hasCommit(g, repo, "origin/"+base); err != nil || !have {
		return base, fmt.Sprintf("no origin/%s; using local %s", base, base), err
	}
	why = "fetched"
	if code, out, err := git(g, repo, "rev-list", "--count", fmt.Sprintf("origin/%s..%s", base, base)); err != nil {
		return "", "", err
	} else if n, _ := strconv.Atoi(out); code == 0 && n > 0 {
		why += fmt.Sprintf("; local %s has %d commit(s) not on it, left out", base, n)
	}
	return "origin/" + base, why, nil
}

// quote quotes s for a refusal: single quotes unless s holds one, then double quotes unless it holds those too, then single
// quotes with each inner one escaped.
func quote(s string) string {
	if !strings.Contains(s, "'") {
		return "'" + s + "'"
	}
	if !strings.Contains(s, `"`) {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(s, "'", `\'`) + "'"
}

// Trust marks the folder the daemon is about to start agent in as trusted. Only a folder it launches in is marked, never one a caller names.
// A folder on a runner is marked there, at its launch.
func (s *Spawns) Trust(agent, folder string) {
	if d, _ := s.disk(agent); d != nil {
		if _, local := d.(worktreepool.Local); !local {
			return
		}
	}
	if s.TrustFolder != nil {
		s.TrustFolder(agent, folder)
	}
}

// WorktreePath is the directory an agent works in, out of what its row holds, "" when it is gone. `hl launch` records what the host
// handed it, which is a selector - the repo's id, then `::`, then the path - while spawn records a plain path. Testing the selector as a
// path finds nothing, so an agent that still had its worktree was given a second one beside it.
func (s *Spawns) WorktreePath(recorded string) string { return worktreepaths.WorktreePath(recorded) }

// Prepare runs repo's worktree setup (worktreesetup), the one kept for the machine d is, in wt, a worktree just made for agent there,
// and is what to tell of it: "" when the repo asks for nothing. A failed setup is told and recorded, never fatal: the agent starts in
// the worktree and can finish the setup itself.
func (s *Spawns) Prepare(agent, repo, wt string, d worktreepool.Disk) string {
	if s.Roster == nil {
		return ""
	}
	setup := worktreesetup.Get(s.Roster.Store, d.Node(), repo)
	if setup.Empty() {
		return ""
	}
	r := d.Setup(repo, wt, setup, s.now(), worktreesetup.ScriptLimit)
	said := r.Said()
	_, evErr := db.AddEvent(s.Q, agent, "worktree_setup", db.KV{K: "worktree", V: wt}, db.KV{K: "ok", V: strconv.FormatBool(r.OK)}, db.KV{K: "said", V: said})
	if err := errors.Join(worktreesetup.Record(s.Q, d.Node(), repo, r), evErr); err != nil {
		said += fmt.Sprintf(" (not recorded: %v)", err)
	}
	return said
}

// StartIn starts an agent in a worktree it already has. A terminal can be closed by a human, or lost when the host restarts, without
// anything happening to the work: the branch, the checkout and whatever is uncommitted in it are all still there. Making a second
// worktree for that agent would be the wrong repair - it would strand the first. cmd is what the terminal runs; a wake passes its launch
// with the resume id and prompt file, since a closed session's pane is closed with it.
func (s *Spawns) StartIn(agent, worktree, cmd string) (bool, string, error) {
	if !s.Host.Available() {
		return false, s.Host.Missing(), nil
	}
	d, why := s.disk(agent)
	if why != "" {
		return false, why, nil
	}
	if info, err := d.Path(worktree); err != nil {
		return false, "", err
	} else if !info.Dir {
		return false, fmt.Sprintf("%s: its worktree %s is gone", addr.Ref(agent), worktree), nil
	}
	if cmd == "" {
		var err error
		if cmd, err = s.Launch.CommandFor(agent, "", "", ""); err != nil {
			return false, "", err
		}
	}
	s.Trust(agent, worktree)
	preparedBefore, err := db.LatestPrepared(s.Q, agent)
	if err != nil {
		return false, "", err
	}
	handle, why := s.Host.OpenTerminal(cmd, worktree, agent, agent)
	if handle == "" && hold.Waiting(why) { // a wait, not a failed start
		return false, why, nil
	}
	if handle == "" && why != "" {
		return false, fmt.Sprintf("%s: could not start in %s: %s", addr.Ref(agent), worktree, why), nil
	}
	if err := s.took(agent, handle, worktree, preparedBefore); err != nil {
		return false, "", err
	}
	shown := handle
	if shown == "" {
		shown = "unknown"
	}
	said := fmt.Sprintf("%s: started in %s (terminal %s)", addr.Ref(agent), worktree, shown)
	if problem := s.confirmSession(agent, handle); problem != "" {
		return false, said + "\n  but " + problem, nil
	}
	return true, said, nil
}

// SpawnOpts say how Spawn goes. Why is what the session's start is recorded as ("" for hl launch's own default).
type SpawnOpts struct {
	Base, Why string
}

// SpawnWith starts the agent in the desk of repo the pool gives it (worktreepool.Pool.Take: the one it holds, else its pinned one,
// else its last, else a free one, else a new desk-<n>), with its branch checked out there, a new one from o.Base.
func (s *Spawns) SpawnWith(agent, repo string, o SpawnOpts) (bool, string, error) {
	if !s.Host.Available() {
		return false, s.Host.Missing(), nil
	}
	if s.Roster != nil {
		if _, err := s.Roster.Read(agent); err != nil {
			return false, err.Error(), nil
		}
	}
	if s.Desks == nil {
		return false, "no worktree pool to take a desk from", nil
	}
	cmd, err := s.Launch.CommandFor(agent, "", o.Why, "")
	if err != nil {
		return false, "", err
	}
	t, why, err := s.Desks.TakeFrom(agent, repo, o.Base)
	if err != nil {
		return false, "", err
	}
	if hold.WaitingOnDevice(why) {
		return false, why, nil
	}
	if why != "" {
		return false, fmt.Sprintf("%s: no desk to start in - %s", addr.Ref(agent), why), nil
	}
	t.Said = append(t.Said, takeBeside(s.Desks, s.Roster, agent, t.Branch)...)
	wt := t.Path
	s.Trust(agent, wt)
	preparedBefore, err := db.LatestPrepared(s.Q, agent)
	if err != nil {
		return false, "", err
	}
	handle, failed := s.Host.OpenTerminal(cmd, wt, agent, agent)
	if handle == "" && hold.Waiting(failed) { // a wait, not a failed start: the next try takes this desk again
		return false, failed, nil
	}
	if handle == "" && failed != "" {
		return false, fmt.Sprintf("worktree %s is ready, but starting the agent failed: %s", wt, failed), nil
	}
	if err := s.took(agent, handle, wt, preparedBefore); err != nil {
		return false, "", err
	}
	shown := handle
	if shown == "" {
		shown = "unknown"
	}
	lines := []string{fmt.Sprintf("%s: desk %s (%s, branch %s)", addr.Ref(agent), wt, t.How, t.Branch)}
	if t.Branch == "" {
		lines[0] = fmt.Sprintf("%s: folder %s (%s)", addr.Ref(agent), wt, t.How)
	}
	for _, said := range t.Said {
		lines = append(lines, "  "+said)
	}
	lines = append(lines, "  terminal "+shown)
	if problem := s.confirmSession(agent, handle); problem != "" {
		return false, strings.Join(append(lines, "  WARNING: "+problem), "\n"), nil
	}
	if _, _, onRunner := term.OnRunner(handle); !onRunner && handle != "" { // a session seen up: a runner's is the sweep's to see
		if err := sessionstate.Up(s.Q, agent); err != nil {
			return false, "", err
		}
	}
	return true, strings.Join(lines, "\n"), nil
}

// takeBeside takes agent's own desk in each other folder of its workspace, on branch (its main desk's), which its session then gets in
// place of the shared checkout (team.Roster.OtherDesks); what to tell of each. One that cannot be taken is told, and the session gets
// that folder as it is. A folder that is gone is passed over (Desks.Missing).
func takeBeside(desks Desks, roster *team.Roster, agent, branch string) (said []string) {
	if roster == nil {
		return nil
	}
	for _, f := range roster.OtherFolders(agent) {
		if desks.Missing(agent, expandUser(f)) {
			continue
		}
		t, why, err := desks.TakeBeside(agent, expandUser(f), branch)
		if err != nil {
			why = err.Error()
		}
		if why != "" {
			said = append(said, fmt.Sprintf("no desk of its own in %s, so it gets the folder itself - %s", f, why))
		}
		said = append(said, t.Said...)
	}
	return said
}
