package workcopy

import (
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
)

// Puller copies the commits of claims running on other machines to the main computer. It is a level trigger: every pass looks at the
// claims whose machine reported work this machine does not hold (task_refs), so a commit reported a second ago and one reported while
// the daemon was down are pulled the same way. A pull that failed is tried again when the machine's connection is replaced or it
// reports other work: no clock decides it. A machine reached only over the relay or phone data is not pulled from until a direct
// link comes: every byte there is counted, as the board's copy is.
type Puller struct {
	DB   *sql.DB
	Self string // the main computer's node id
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

	mu    sync.Mutex
	tries map[claim]*try
}

type claim struct{ task, claim int64 }

// try is what one claim's pull has come to: the last failure, what the report and connection were when it failed.
type try struct {
	err      string // the last pull's failure, "" when it went through
	reported string // the report that pull was for
	link     any    // the connection it ran on
	running  bool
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
		key := claim{w.Task, w.Claim}
		p.mu.Lock()
		if p.tries == nil {
			p.tries = map[claim]*try{}
		}
		t := p.tries[key]
		if t == nil {
			t = &try{}
			p.tries[key] = t
		}
		link := p.Link(w.ReportedNode)
		due := !t.running && (t.reported != w.ReportedSHA || t.err != "" && t.link != link)
		if due {
			t.running = true
		}
		p.mu.Unlock()
		if due {
			go p.run(w, t, link)
		}
	}
	return nil
}

// run is one claim's pull, run to its end: for a test, and what Sweep starts.
func (p *Puller) run(w workrefs.Row, t *try, link any) {
	err := p.Pull(w)
	p.mu.Lock()
	defer p.mu.Unlock()
	t.running = false
	t.reported, t.link, t.err = w.ReportedSHA, link, ""
	if err != nil {
		t.err = oneLine(err)
		p.log("workcopy: task %d claim %d from %s: %v", w.Task, w.Claim, w.ReportedNode, err)
	}
}

// Pull copies what w's machine reported to the repository of the workspace's folder here and records it.
func (p *Puller) Pull(w workrefs.Row) error {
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
	if site.Machine != "" && site.Machine != p.Self {
		return fmt.Errorf("%s lives on another machine: the main computer keeps no copy of its commits", site.Name)
	}
	repo, ok, err := team.OriginalFolder(p.DB, ws, w.ReportedNode, p.Self, w.ReportedDir)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("%s is not a folder of %s", w.ReportedDir, site.Name)
	}
	have := p.have(repo, w.SHA)
	rcv, sha, err := workbundle.Receive(p.Dir, w.Ref, func(offset int64) (workbundle.Answer, error) {
		got, err := p.Call(w.ReportedNode, "runner.work.pull", map[string]any{"agent": w.ReportedAgent, "have": have, "offset": offset})
		if err != nil {
			return workbundle.Answer{}, err
		}
		return workbundle.AnswerOf(got)
	})
	if err != nil {
		return err
	}
	defer rcv.Close()
	if err := rcv.Take(repo, w.Ref, "HEAD", sha); err != nil {
		return err
	}
	return workrefs.NoteCopied(p.DB, w.Task, w.Claim, sha, repo, p.now().Unix())
}

// have is the commits repo holds that the bundle may leave out: what this claim holds already and the tips of the branches repo knows.
func (p *Puller) have(repo, held string) []string {
	have := []string{}
	if held != "" {
		have = append(have, held)
	}
	out := gitrun.RunTimeout(repo, workbundle.Limit, "for-each-ref", "--format=%(objectname)", "--count=64", "--sort=-committerdate", "refs/heads", "refs/remotes")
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
