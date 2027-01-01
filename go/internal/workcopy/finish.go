package workcopy

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
)

const finishWait = 35 * time.Second

type finishKey struct {
	task, claim int64
	sha         string
}

type finishRun struct {
	done chan struct{}
	repo string
	err  error
}

// BringFinish copies the named commit under a private ref; concurrent callers for it share one run.
func (p *Puller) BringFinish(ctx context.Context, agent, node, remote string, task, claim int64, sha string) (string, error) {
	if !workbundle.ObjectName(sha) {
		return "", fmt.Errorf("the named branch does not name a commit")
	}
	key := finishKey{task, claim, sha}
	p.mu.Lock()
	if p.finishes == nil {
		p.finishes = map[finishKey]*finishRun{}
	}
	run := p.finishes[key]
	if run == nil {
		run = &finishRun{done: make(chan struct{})}
		p.finishes[key] = run
		go func() {
			run.repo, run.err = p.bringFinish(agent, node, remote, task, claim, sha)
			p.mu.Lock()
			delete(p.finishes, key)
			close(run.done)
			p.mu.Unlock()
		}()
	}
	p.mu.Unlock()
	if ctx == nil {
		ctx = context.Background()
	}
	wait, cancel := context.WithTimeout(ctx, finishWait)
	defer cancel()
	select {
	case <-run.done:
		return run.repo, run.err
	case <-wait.Done():
		return "", fmt.Errorf("the branch is still being copied, try again")
	}
}

func (p *Puller) bringFinish(agent, node, remote string, task, claim int64, sha string) (string, error) {
	release := LockTask(task)
	defer release()
	row, err := db.GetTask(p.DB, task)
	if err != nil {
		return "", err
	}
	if row == nil || row.Ended() || row.Claim != claim {
		return "", fmt.Errorf("the task claim has closed or moved")
	}
	ws, err := team.WorkspaceOfAgent(p.DB, agent)
	if err != nil {
		return "", err
	}
	repo, found, err := team.OriginalFolder(p.DB, ws, node, p.Self, remote)
	if err != nil {
		return "", err
	}
	if !found {
		return "", fmt.Errorf("the runner's repository is not a workspace folder")
	}
	noted, err := workrefs.NoteFinishFolder(p.DB, task, claim, repo)
	if err != nil {
		return "", err
	}
	if !noted {
		return "", fmt.Errorf("the task claim has closed or moved")
	}
	ref := workrefs.FinishRef(task, claim)
	reachable := gitrun.RunTimeout(repo, workbundle.Limit, "rev-list", "-n", "1", sha, "--not", "--all")
	if reachable.RC == 0 && strings.TrimSpace(reachable.Stdout) == "" {
		old := strings.TrimSpace(gitrun.RunTimeout(repo, workbundle.Limit, "rev-parse", "--verify", "--quiet", ref).Stdout)
		if old == "" {
			old = strings.Repeat("0", len(sha))
		}
		if out := gitrun.RunTimeout(repo, workbundle.Limit, "update-ref", ref, sha, old); out.RC != 0 {
			return "", fmt.Errorf("the finish ref changed while copying")
		}
		return repo, nil
	}
	if p.Reach != nil {
		if why := p.Reach(node); why != "" {
			return "", fmt.Errorf("%s", why)
		}
	}
	if p.Call == nil {
		return "", fmt.Errorf("the runner cannot be reached")
	}
	w := workrefs.Row{Task: task, Claim: claim, Ref: ref, ReportedSHA: sha, ReportedNode: node, ReportedAgent: agent, ReportedDir: remote}
	err = p.pull(w, "", sha, func(db.Q, int64, int64, string, string, int64) error { return nil })
	return repo, err
}
