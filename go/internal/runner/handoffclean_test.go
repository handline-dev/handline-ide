package runner

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestClosedHandoffRefsAreRemovedFromEachCopyOnlyWhenConfirmed(t *testing.T) {
	first, firstSHA := repoWithCommit(t, "first")
	second, secondSHA := repoWithCommit(t, "second")
	for _, pair := range []struct{ repo, sha string }{{first, firstSHA}, {second, secondSHA}} {
		fetchGit(t, pair.repo, "update-ref", handoffHold(7), pair.sha)
		fetchGit(t, pair.repo, "update-ref", handoffHold(8), pair.sha)
	}
	r := &Runner{}
	folders := []string{first, second}
	has := func(repo string, task int64) bool {
		return gitrun.RunTimeout(repo, time.Minute, "show-ref", "--verify", "--quiet", handoffHold(task)).RC == 0
	}
	for _, ask := range []func([]int64) (map[string]any, error){
		func([]int64) (map[string]any, error) { return map[string]any{"refs": map[string]any{}}, nil },
		func([]int64) (map[string]any, error) { return nil, errors.New("link lost") },
	} {
		_ = r.cleanHandoffFolders(folders, ask)
		if !has(first, 7) || !has(second, 7) {
			t.Fatal("an old or failed answer removed a ref")
		}
	}
	if err := r.cleanHandoffFolders(folders, func([]int64) (map[string]any, error) {
		return map[string]any{"closed": []any{json.Number("7")}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if has(first, 7) || has(second, 7) || !has(first, 8) || !has(second, 8) {
		t.Fatal("closed refs stayed or open refs were removed")
	}
}

func TestHandoffRefIsKeptWhenABringFinishesDuringTheQuestion(t *testing.T) {
	repo, sha := repoWithCommit(t, "copy")
	fetchGit(t, repo, "update-ref", handoffHold(7), sha)
	r := &Runner{}
	if err := r.cleanHandoffFolders([]string{repo}, func([]int64) (map[string]any, error) {
		r.workFetching.Lock()
		r.workFetchVersion++ // the task reopened and its branch was brought again
		r.workFetching.Unlock()
		return map[string]any{"closed": []any{json.Number("7")}}, nil
	}); err != nil {
		t.Fatal(err)
	}
	if out := gitrun.RunTimeout(repo, time.Minute, "show-ref", "--verify", "--quiet", handoffHold(7)); out.RC != 0 {
		t.Fatal("the new bring was removed")
	}
}

func TestOfflineRunnerRemovesItsClosedRefWhenItReconnects(t *testing.T) {
	first, firstSHA := repoWithCommit(t, "online")
	second, secondSHA := repoWithCommit(t, "offline")
	fetchGit(t, first, "update-ref", handoffHold(7), firstSHA)
	fetchGit(t, second, "update-ref", handoffHold(7), secondSHA)
	ask := func([]int64) (map[string]any, error) { return map[string]any{"closed": []any{json.Number("7")}}, nil }
	var online, offline Runner
	if err := online.cleanHandoffFolders([]string{first}, ask); err != nil {
		t.Fatal(err)
	}
	if gitrun.RunTimeout(first, time.Minute, "show-ref", "--verify", "--quiet", handoffHold(7)).RC == 0 ||
		gitrun.RunTimeout(second, time.Minute, "show-ref", "--verify", "--quiet", handoffHold(7)).RC != 0 {
		t.Fatal("the offline runner changed before it reconnected")
	}
	if err := offline.cleanHandoffFolders([]string{second}, ask); err != nil {
		t.Fatal(err)
	}
	if gitrun.RunTimeout(second, time.Minute, "show-ref", "--verify", "--quiet", handoffHold(7)).RC == 0 {
		t.Fatal("the offline runner kept the ref after reconnecting")
	}
}

func TestUnsharedRunnerCleansHandoffRefOverARelay(t *testing.T) {
	repo, sha := repoWithCommit(t, "relay")
	fetchGit(t, repo, "update-ref", handoffHold(7), sha)
	var calls int
	link := forwardTestLink(t, func(_ *rpc.Conn, params map[string]any) (any, error) {
		calls++
		tasks, ok := params["handoff_tasks"].([]any)
		if !ok {
			t.Errorf("missing handoff_tasks: %v", params)
		}
		closed := []int64{}
		if len(tasks) > 0 {
			closed = append(closed, 7)
		}
		return map[string]any{"folders": []string{repo}, "closed": closed}, nil
	})
	r := &Runner{link: link, relayed: true}
	r.unshared.Store(true)
	if err := r.cleanHandoffs(); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || gitrun.RunTimeout(repo, time.Minute, "show-ref", "--verify", "--quiet", handoffHold(7)).RC == 0 {
		t.Fatalf("calls=%d; closed ref was not removed", calls)
	}
}
