package workcopy

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
)

// Puller copies the commits of claims running on other machines to the main computer. It is a level trigger: every pass looks at the
// claims whose machine reported work this machine does not hold (task_refs), so a commit reported a second ago and one reported while
// the daemon was down are pulled the same way. A pull that failed is tried again when the machine's connection is replaced or it
// reports other work, and otherwise after a wait that doubles with each failure: a task cannot finish until its commits are here. A
// machine reached only over the relay, or held on cellular data, is not pulled from until a direct link comes: every byte there is
// counted, as the board's copy is.
type Puller struct {
	DB   *sql.DB
	Self string // the main computer's node id
	Home string // the main computer's home, holding its work mirror
	// Dir is where pieces of a bundle wait while they arrive.
	Dir string
	// Call is a runner's method asked of node over its link.
	Call func(node, method string, params map[string]any) (map[string]any, error)
	// Reach is why node cannot be pulled from now ("" when it can): it is offline, or its link is the relay or counted.
	Reach func(node string) string
	// Link is what stands for node's connection now (nil with none; its own value for each new connection).
	Link func(node string) any
	Now  func() time.Time
	Log  func(format string, a ...any)
	// Rescues are the work taken back sessions left on their machines, as those machines say it: copied to the claim's ref like any
	// reported work, though the claim may have moved or closed. Nil for none.
	Rescues func() []Rescue

	mu       sync.Mutex
	tries    map[claim]*try
	finishes map[finishKey]*finishRun
}

type claim struct{ task, claim int64 }

// The wait before a failed pull runs again with nothing changed: the first, and the most it grows to.
const (
	retryFirst = 30 * time.Second
	retryMost  = 10 * time.Minute
)

// Rescue is the work of a session taken back: sha, in the repository folder Repo of Node, the claim it belongs to and the agent that made it.
type Rescue struct {
	Task, Claim int64
	Node, Agent string
	Repo, SHA   string
}

// try is what one claim's pull has come to: the last failure, what the report and connection were when it failed.
type try struct {
	err      string   // the last pull's failure, "" when it went through
	reported reportID // the report that pull was for
	link     any      // the connection it ran on
	running  bool
	wait     time.Duration // the wait the last failure set
	again    time.Time     // when that wait ends
}

type reportID struct{ sha, node, agent, folder string }

var errReportChanged = errors.New("the report changed while the pull waited")

func reportOf(w workrefs.Row) reportID {
	return reportID{w.ReportedSHA, w.ReportedNode, w.ReportedAgent, w.ReportedDir}
}

func (p *Puller) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Puller) log(format string, a ...any) {
	if p.Log != nil {
		p.Log(format, a...)
	}
}

// Sweep starts the pulls the reports call for, each claim in its own goroutine, and returns at once.
func (p *Puller) Sweep() error {
	pending, err := workrefs.Pending(p.DB)
	if err != nil {
		return err
	}
	for _, w := range pending {
		if why := p.Reach(w.ReportedNode); why != "" {
			continue
		}
		if t, link, due := p.claimTry(claim{w.Task, w.Claim}, w); due {
			go p.run(w, t, link)
		}
	}
	return p.sweepRescues()
}

// claimTry marks key's pull of w running when one is due, and returns it with the connection it is to run on.
func (p *Puller) claimTry(key claim, w workrefs.Row) (*try, any, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tries == nil {
		p.tries = map[claim]*try{}
	}
	t := p.tries[key]
	if t == nil {
		t = &try{}
		p.tries[key] = t
	}
	link := p.Link(w.ReportedNode)
	// A claim's work that went through and is pending with nothing held was forgotten by a cleanup the task was reopened during.
	forgotten := key.claim >= 0 && t.err == "" && w.SHA == ""
	due := !t.running && (t.reported != reportOf(w) || forgotten || t.err != "" && (t.link != link || !p.now().Before(t.again)))
	if due {
		t.running = true
	}
	return t, link, due
}

// sweepRescues starts the pull of each rescue the main computer does not hold yet, as Sweep does a claim's work.
func (p *Puller) sweepRescues() error {
	if p.Rescues == nil {
		return nil
	}
	for _, r := range p.Rescues() {
		if p.Reach(r.Node) != "" {
			continue
		}
		w, err := workrefs.RescueRow(p.DB, r.Task, r.Claim)
		if err != nil {
			return err
		}
		if w.SHA == r.SHA {
			continue
		}
		w.ReportedSHA, w.ReportedNode, w.ReportedAgent, w.ReportedDir = r.SHA, r.Node, r.Agent, r.Repo
		// a rescue of a claim is tried apart from the claim's own work
		if t, link, due := p.claimTry(claim{r.Task, -r.Claim - 1}, w); due {
			go p.runWith(w, t, link, p.PullRescue)
		}
	}
	return nil
}

// run is one claim's pull, run to its end: for a test, and what Sweep starts.
func (p *Puller) run(w workrefs.Row, t *try, link any) { p.runWith(w, t, link, p.pullReported) }

// pullReported checks the report again after taking the task lock: local work may have replaced it while this pull waited.
func (p *Puller) pullReported(w workrefs.Row) error {
	release := LockTask(w.Task)
	defer release()
	current, err := workrefs.CurrentRow(p.DB, w.Task)
	if err != nil {
		return err
	}
	if current.Claim != w.Claim || reportOf(current) != reportOf(w) {
		return errReportChanged
	}
	if current.ReportedSHA == "" || current.ReportedSHA == current.SHA && current.Folder != "" {
		return nil
	}
	return p.PullLocked(current)
}

func (p *Puller) runWith(w workrefs.Row, t *try, link any, pull func(workrefs.Row) error) {
	err := pull(w)
	p.mu.Lock()
	defer p.mu.Unlock()
	t.running = false
	if t.reported != reportOf(w) || err == nil {
		t.wait = 0 // other work, or a pull that went through, starts the waits over
	}
	t.reported, t.link, t.err = reportOf(w), link, ""
	if errors.Is(err, errReportChanged) {
		t.reported = reportID{}
		return
	}
	if err != nil {
		t.err = oneLine(err)
		t.wait = min(max(2*t.wait, retryFirst), retryMost)
		t.again = p.now().Add(t.wait)
		p.log("workcopy: task %d claim %d from %s: %v", w.Task, w.Claim, w.ReportedNode, err)
	}
}

// Pull copies what w's machine reported to the repository of the workspace's folder here and records it.
func (p *Puller) Pull(w workrefs.Row) error {
	release := LockTask(w.Task)
	defer release()
	return p.PullLocked(w)
}

// PullRescue is Pull of a rescue: the machine serves it by its commit, since its session is gone, and the claim may have closed.
func (p *Puller) PullRescue(w workrefs.Row) error {
	release := LockTask(w.Task)
	defer release()
	return p.pull(w, w.ReportedSHA, "", workrefs.NoteRescued)
}

// PullLocked copies a claim while its LockTask is held.
func (p *Puller) PullLocked(w workrefs.Row) error {
	task, err := db.GetTask(p.DB, w.Task)
	if err != nil {
		return err
	}
	if task == nil || task.Ended() || task.Claim != w.Claim {
		return fmt.Errorf("the task claim has closed")
	}
	return p.pull(w, "", "", workrefs.NoteCopied)
}

// PullExactLocked copies the claim's reported commit, never the session's later HEAD.
func (p *Puller) PullExactLocked(w workrefs.Row) error {
	task, err := db.GetTask(p.DB, w.Task)
	if err != nil {
		return err
	}
	if task == nil || task.Ended() || task.Claim != w.Claim || !workbundle.ObjectName(w.ReportedSHA) {
		return fmt.Errorf("the task claim or reported commit is no longer available")
	}
	return p.pull(w, "", w.ReportedSHA, workrefs.NoteCopied)
}

// PullEditsLocked receives the optional snapshot under its private ref, without changing the claim's commit.
func (p *Puller) PullEditsLocked(w workrefs.Row, sha string, deadline time.Time, call func(string, string, map[string]any, time.Duration) (map[string]any, error)) error {
	if !workbundle.ObjectName(sha) || !workbundle.ObjectName(w.SHA) || w.Folder == "" {
		return errors.New("the snapshot or copied commit is missing")
	}
	ref := workrefs.EditsRef(w.Task, w.Claim)
	if time.Until(deadline) <= 0 {
		return errors.New("the snapshot timed out")
	}
	old := gitrun.RunTimeout(w.Folder, time.Until(deadline), "rev-parse", "--verify", "--quiet", ref)
	rcv, got, err := workbundle.Receive(p.Dir, ref, func(offset int64) (workbundle.Answer, error) {
		answer, err := call(w.ReportedNode, "runner.work.pull", map[string]any{"agent": w.ReportedAgent, "have": []string{w.SHA}, "offset": offset, "exact": sha, "task": w.Task, "claim": w.Claim}, time.Until(deadline))
		if err != nil {
			return workbundle.Answer{}, err
		}
		return workbundle.AnswerOf(answer)
	})
	if err != nil {
		return err
	}
	defer rcv.Close()
	if got != sha || time.Until(deadline) <= 0 {
		return errors.New("the snapshot did not arrive in time")
	}
	return rcv.TakeCASUntil(w.Folder, ref, workbundle.ExportRef(w.Task, w.Claim), sha, strings.TrimSpace(old.Stdout), deadline)
}

func (p *Puller) pull(w workrefs.Row, rescued, exact string, note func(db.Q, int64, int64, string, string, int64) error) error {
	ws, err := team.WorkspaceOfAgent(p.DB, w.ReportedAgent)
	if err != nil {
		return err
	}
	if ws == 0 {
		return fmt.Errorf("%s belongs to no workspace", w.ReportedAgent)
	}
	site, err := team.SiteOf(p.DB, ws)
	if err != nil {
		return err
	}
	repo, ok, err := team.OriginalFolder(p.DB, ws, w.ReportedNode, p.Self, w.ReportedDir)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s is not a folder of %s", w.ReportedDir, site.Name)
	}
	if site.Machine != "" && site.Machine != p.Self {
		repo = workbundle.MirrorRepo(p.Home)
		if err := workbundle.EnsureMirror(repo); err != nil {
			return err
		}
	}
	old := gitrun.RunTimeout(repo, workbundle.Limit, "rev-parse", "--verify", "--quiet", w.Ref)
	have := p.have(repo, strings.TrimSpace(old.Stdout))
	rcv, sha, err := workbundle.Receive(p.Dir, w.Ref, func(offset int64) (workbundle.Answer, error) {
		got, err := p.Call(w.ReportedNode, "runner.work.pull", map[string]any{"agent": w.ReportedAgent, "have": have, "offset": offset, "rescue": rescued, "exact": exact, "task": w.Task, "claim": w.Claim})
		if err != nil {
			return workbundle.Answer{}, err
		}
		return workbundle.AnswerOf(got)
	})
	if err != nil {
		return err
	}
	defer rcv.Close()
	if exact != "" && sha != exact {
		return fmt.Errorf("the source returned a different commit")
	}
	rev := "HEAD"
	if rescued != "" {
		rev = sha
	} else if exact != "" {
		rev = workbundle.ExportRef(w.Task, w.Claim)
	}
	if err := rcv.TakeCAS(repo, w.Ref, rev, sha, strings.TrimSpace(old.Stdout)); err != nil {
		return err
	}
	return note(p.DB, w.Task, w.Claim, sha, repo, p.now().Unix())
}

// have is the commits repo holds that the bundle may leave out: what this claim holds already and the tips of the branches repo knows.
func (p *Puller) have(repo, held string) []string {
	have := []string{}
	if held != "" {
		have = append(have, held)
	}
	out := gitrun.RunTimeout(repo, workbundle.Limit, "for-each-ref", "--format=%(objectname)", "--count=64", "--sort=-committerdate", "refs/heads", "refs/remotes", workrefs.Prefix)
	for _, line := range strings.Fields(out.Stdout) {
		if workbundle.ObjectName(line) {
			have = append(have, line)
		}
	}
	return have
}

func oneLine(err error) string {
	s := strings.Fields(err.Error())
	return strings.Join(s, " ")[:min(200, len(strings.Join(s, " ")))]
}
