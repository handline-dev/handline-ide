package watch

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// MergePull merges pull request number of repo at exactly head: the host refuses when the pull request's newest commit is another (a
// push after the head was looked at), so nothing unseen is merged. The method is the one the repository allows, squash first. It runs as
// this machine's gh login, and its answer is the host's own words on a refusal.
func (g *GitHub) MergePull(ctx context.Context, repo string, number int64, head string) error {
	if head == "" {
		return fmt.Errorf("a merge names the commit it merges")
	}
	method, err := g.mergeMethod(ctx, repo)
	if err != nil {
		return err
	}
	_, err = g.gh(ctx, "pr", "merge", strconv.FormatInt(number, 10), "-R", repo, "--match-head-commit", head, method)
	// what was read of it is out of date now
	g.mu.Lock()
	delete(g.kept, pullKey(repo, number))
	g.mu.Unlock()
	return err
}

// mergeMethod is the flag of the way repo merges: squash, else a merge commit, else rebase, whichever its settings allow first.
func (g *GitHub) mergeMethod(ctx context.Context, repo string) (string, error) {
	out, err := g.gh(ctx, "repo", "view", repo, "--json", "squashMergeAllowed,mergeCommitAllowed,rebaseMergeAllowed")
	if err != nil {
		return "", err
	}
	var allowed struct{ SquashMergeAllowed, MergeCommitAllowed, RebaseMergeAllowed bool }
	if err := json.Unmarshal(out, &allowed); err != nil {
		return "", err
	}
	switch {
	case allowed.SquashMergeAllowed:
		return "--squash", nil
	case allowed.MergeCommitAllowed:
		return "--merge", nil
	case allowed.RebaseMergeAllowed:
		return "--rebase", nil
	}
	return "", fmt.Errorf("%s allows no way to merge a pull request", repo)
}

// CanWrite is whether login may push to repo (write, maintain or admin): only such a person's review is acted on.
func (g *GitHub) CanWrite(ctx context.Context, repo, login string) (bool, error) {
	if login == "" || strings.ContainsAny(login, "/ ?#") {
		return false, nil
	}
	out, err := g.gh(ctx, "api", "repos/"+repo+"/collaborators/"+login+"/permission", "--jq", ".permission")
	if err != nil {
		if strings.Contains(err.Error(), "404") || strings.Contains(err.Error(), "403") { // not a collaborator, or this login may not ask
			return false, nil
		}
		return false, err
	}
	switch strings.TrimSpace(string(out)) {
	case "admin", "maintain", "write":
		return true, nil
	}
	return false, nil
}
