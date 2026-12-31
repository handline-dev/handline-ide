package runner

import (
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
	l, relayed := r.linkedHow()
	if l == nil || relayed || r.held() {
		return nil, rpc.Refused("there is no direct link to the main computer", "link", "")
	}
	have := []string{} // what the repository holds already, which the bundle leaves out
	if base, _ := p["base"].(string); edits && workbundle.ObjectName(base) && holds(repo, base) {
		have = append(have, base)
	}
	tips := gitrun.RunTimeout(repo, workbundle.Limit, "for-each-ref", "--format=%(objectname)", "--count=64", "--sort=-committerdate", "refs/heads", "refs/remotes")
	for _, line := range strings.Fields(tips.Stdout) {
		if workbundle.ObjectName(line) {
			have = append(have, line)
		}
	}
	rcv, got, err := workbundle.Receive(WorkDir(r.cfg.Home), "fetch "+ref, func(offset int64) (workbundle.Answer, error) {
		answer, err := l.Call("node.work.mirror", map[string]any{"ref": ref, "have": have, "offset": offset}, hlclient.Quick)
		if err != nil {
			return workbundle.Answer{}, err
		}
		return workbundle.AnswerOf(answer)
	})
	if err != nil {
		return nil, rpc.Refused(err.Error(), "fetch", "")
	}
	defer rcv.Close()
	if edits {
		defer gitrun.RunTimeout(repo, workbundle.Limit, "update-ref", "-d", ref, got)
	}
	if err := rcv.Take(repo, ref, ref, got); err != nil {
		return nil, rpc.Refused(err.Error(), "fetch", "")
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
