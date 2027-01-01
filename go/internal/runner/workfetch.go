package runner

import (
	"maps"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// workFetch is runner.work.fetch: the main computer asks this machine to hold the commit sha of a task that moved here, in the repository
// at repo, before a session starts at it. The commit is taken from this machine's own mirror of the main computer's copies (no link
// bytes) when that holds it; else the bundle of the claim ref ref is read from the main computer (node.work.mirror) into repo under that ref,
// over a direct link only: the relay carries no commits, nor does cellular data while the limit on it holds. A refusal says why it could not, which the main computer shows as the
// wait for its link.
func (r *Runner) workFetch(p map[string]any) (any, error) {
	repo, err := absPath(p, "repo")
	if err != nil {
		return nil, err
	}
	if _, handoff := p["handoff_task"]; handoff {
		return r.workFetchBranch(p, repo)
	}
	ref, _ := p["ref"].(string)
	sha, _ := p["sha"].(string)
	_, _, edits := workrefs.ParseEditsRef(ref)
	if !workbundle.ObjectName(sha) || !edits && !strings.HasPrefix(ref, workrefs.Prefix) || strings.ContainsAny(ref, " \t\n:~^?*[\\") || strings.Contains(ref, "..") {
		return nil, rpc.BadRequestError("ref and sha name the commit to bring", "sha", rpc.InvalidParams)
	}
	r.workFetching.Lock() // one at a time: a fetch the master gave up on must end before its retry writes the same bundle file
	defer r.workFetching.Unlock()
	if holds(repo, sha) {
		return map[string]any{"have": true}, nil
	}
	mirror := workbundle.MirrorRepo(r.cfg.Home)
	if holds(mirror, sha) {
		if out := gitrun.RunTimeout(repo, workbundle.Limit, gitrun.WithoutAutoMaintenance("fetch", "--quiet", "--no-tags", "--no-write-fetch-head", mirror, sha)...); out.RC == 0 && holds(repo, sha) {
			return map[string]any{"have": true}, nil
		}
	}
	have := []string{} // what the repository holds already, which the bundle leaves out
	if base, _ := p["base"].(string); edits && workbundle.ObjectName(base) && holds(repo, base) {
		have = append(have, base)
	}
	got, err := r.takeBundle(repo, ref, ref, "fetch "+ref, map[string]any{"ref": ref}, have)
	if err != nil {
		return nil, err
	}
	if edits {
		defer gitrun.RunTimeout(repo, workbundle.Limit, "update-ref", "-d", ref, got)
	}
	if !holds(repo, sha) { // the ref has moved on and its bundle no longer reaches the commit
		return nil, rpc.Refused("the main computer's copy does not reach "+sha, "fetch", "")
	}
	return map[string]any{"have": true}, nil
}

// holds is whether the repository at repo has the commit sha.
func holds(repo, sha string) bool {
	return filepath.IsAbs(repo) && gitrun.RunTimeout(repo, workbundle.Limit, "cat-file", "-e", sha+"^{commit}").RC == 0
}

// takeBundle reads the bundle of a ref of the main computer's, which ask names, over a direct link only, into repo under into: the commits
// the repository holds already (its tips, and have) are left out. It is the sha the bundle brought, and a refusal that says why not.
func (r *Runner) takeBundle(repo, into, rev, name string, ask map[string]any, have []string) (string, error) {
	l, relayed := r.linkedHow()
	if l == nil || relayed || r.held() {
		return "", rpc.Refused("there is no direct link to the main computer", "link", "")
	}
	tips := gitrun.RunTimeout(repo, workbundle.Limit, "for-each-ref", "--format=%(objectname)", "--count=64", "--sort=-committerdate", "refs/heads", "refs/remotes")
	for _, line := range strings.Fields(tips.Stdout) {
		if workbundle.ObjectName(line) {
			have = append(have, line)
		}
	}
	rcv, got, err := workbundle.Receive(WorkDir(r.cfg.Home), name, func(offset int64) (workbundle.Answer, error) {
		params := map[string]any{"have": have, "offset": offset, "fetch": true}
		maps.Copy(params, ask)
		answer, err := l.Call("node.work.mirror", params, hlclient.Quick)
		if err != nil {
			return workbundle.Answer{}, err
		}
		return workbundle.AnswerOf(answer)
	})
	if err != nil {
		return "", rpc.Refused(err.Error(), "fetch", "")
	}
	defer rcv.Close()
	if err := rcv.Take(repo, into, rev, got); err != nil {
		return "", rpc.Refused(err.Error(), "fetch", "")
	}
	return got, nil
}
