package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// workEdits snapshots only the stopped session's own folder.
func (r *Runner) workEdits(p map[string]any) (any, error) {
	agent, _ := p["agent"].(string)
	head, _ := p["head"].(string)
	task, taskOK := rpc.AsInt(p["task"])
	claim, claimOK := rpc.AsInt(p["claim"])
	if !taskOK || task <= 0 || !claimOK || claim < 0 || !workbundle.ObjectName(head) {
		return nil, rpc.BadParam("a snapshot needs its task, claim and copied commit", "head")
	}
	r.mu.Lock()
	s, ok := r.ended[agent]
	r.mu.Unlock()
	if !ok || s.Folder == "" {
		return nil, rpc.Refused(agent+" has no stopped session here", "agent", "")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	snapshot, err := workbundle.CaptureEdits(ctx, s.Folder, head, task, claim)
	if err != nil {
		return nil, err
	}
	return map[string]any{"sha": snapshot.SHA, "skipped": snapshot.Skipped}, nil
}

// WorkDir is where the bundles of a pull wait while the main computer reads them.
func WorkDir(home string) string { return filepath.Join(home, "work-copy") }

// workPull is runner.work.pull: the main computer copies what agent's worktree here holds. The answer is one piece of the git bundle of
// the worktree's HEAD less the commits the main computer says it has (have), and the commit it was made of; offset is where the piece
// starts. Only the folder of a session of this runner, running or stopped (stopped.go), is read, never one the master names.
func (r *Runner) workPull(p map[string]any) (any, error) {
	agent, _ := p["agent"].(string)
	if sha, _ := p["rescue"].(string); sha != "" { // a taken-back session's work, served from its branch
		w, ok := r.rescueOf(agent, sha)
		if !ok {
			return nil, rpc.Refused("no rescue of "+agent+" at that commit here", "agent", "")
		}
		return r.serveWork(p, agent, w.Repo, "refs/heads/"+w.Branch)
	}
	r.mu.Lock()
	s, ok := r.sessions[agent]
	if !ok {
		s, ok = r.ended[agent]
	}
	r.mu.Unlock()
	if !ok || s.Folder == "" {
		return nil, rpc.Refused(agent+" has no session here", "agent", "")
	}
	if sha, _ := p["exact"].(string); sha != "" {
		return r.serveExactWork(p, agent, s.Folder, sha)
	}
	return r.serveWork(p, agent, s.Folder, "HEAD")
}

func (r *Runner) serveExactWork(p map[string]any, agent, folder, sha string) (any, error) {
	task, taskOK := rpc.AsInt(p["task"])
	claim, claimOK := rpc.AsInt(p["claim"])
	if !workbundle.ObjectName(sha) || !taskOK || task <= 0 || !claimOK || claim < 0 {
		return nil, rpc.BadParam("an exact commit needs its task and claim", "exact")
	}
	ref := workbundle.ExportRef(task, claim)
	if out := gitrun.RunTimeout(folder, workbundle.Limit, "update-ref", ref, sha); out.RC != 0 {
		return nil, fmt.Errorf("the reported commit is not available")
	}
	defer gitrun.RunTimeout(folder, workbundle.Limit, "update-ref", "-d", ref, sha)
	return r.serveWork(p, agent, folder, ref)
}

// serveWork is one piece of the git bundle of rev in folder, less the commits the main computer says it has.
func (r *Runner) serveWork(p map[string]any, agent, folder, rev string) (any, error) {
	var have []string
	if list, ok := p["have"].([]any); ok {
		for _, v := range list {
			if h, _ := v.(string); h != "" {
				have = append(have, h)
			}
		}
	}
	offset, _ := rpc.AsInt(p["offset"])
	// two claims of one agent and folder are pulled at once: each has its own bundle
	who := fmt.Sprintf("%s %v-%v", agent, p["task"], p["claim"])
	return workbundle.Serve(WorkDir(r.cfg.Home), who, folder, rev, have, offset)
}

// WorkMirrorEvery is how often a shared machine looks for what the main computer gained of the commits of open tasks.
const WorkMirrorEvery = 10 * time.Second

// PullWork is one pass of the mirror of the commits of open tasks the main computer keeps (node.work.mirror): the claim refs of a bare
// repository here are made equal to its list. Over the relay, or held on cellular data, it pulls nothing: it waits for a direct link, as the board's
// copy does. A machine that is not shared keeps none of these, and drops what it held.
func (r *Runner) PullWork() error {
	r.workPulling.Lock()
	defer r.workPulling.Unlock()
	repo := workbundle.MirrorRepo(r.cfg.Home)
	if r.unshared.Load() {
		return os.RemoveAll(repo)
	}
	l, relayed := r.linkedHow()
	if l == nil || relayed || r.held() || r.leading {
		return nil
	}
	listed, err := l.Call("node.work.mirror", map[string]any{}, hlclient.Quick)
	var refused *rpc.Error
	if errors.As(err, &refused) && (refused.Data["gate"] == "owner") {
		return os.RemoveAll(repo)
	}
	if errors.As(err, &refused) && (refused.Data["gate"] == "relay" || refused.Data["gate"] == "cellular") {
		return nil
	}
	if err != nil {
		return err
	}
	want := map[string]string{}
	if refs, ok := listed["refs"].(map[string]any); ok {
		for ref, v := range refs {
			if sha, _ := v.(string); sha != "" {
				want[ref] = sha
			}
		}
	}
	return workbundle.Mirror(repo, WorkDir(r.cfg.Home), workrefs.Prefix, want, func(ref string, have []string, offset int64) (workbundle.Answer, error) {
		got, err := l.Call("node.work.mirror", map[string]any{"ref": ref, "have": have, "offset": offset}, hlclient.Quick)
		if err != nil {
			return workbundle.Answer{}, err
		}
		return workbundle.AnswerOf(got)
	})
}
