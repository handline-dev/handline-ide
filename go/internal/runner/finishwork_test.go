package runner

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestFinishWorkNamesTheBranchWithoutFollowingHead(t *testing.T) {
	var calls []string
	git := func(args ...string) (string, error) {
		call := strings.Join(args, " ")
		calls = append(calls, call)
		switch {
		case strings.Contains(call, "--git-common-dir"):
			return "/repo/.git", nil
		case strings.Contains(call, "refs/heads/feature^{commit}"):
			return "named-sha", nil
		case strings.Contains(call, "HEAD^{commit}"):
			return "head-sha", nil
		case strings.Contains(call, "symbolic-ref"):
			return "other", nil
		}
		return "", errors.New("not found")
	}
	if got := finishWork("/worktree", "feature", git); !reflect.DeepEqual(got, map[string]any{"branch": "feature", "sha": "named-sha", "repo": "/repo"}) {
		t.Fatalf("named work: %v", got)
	}
	if len(calls) != 2 || strings.Contains(strings.Join(calls, " "), "HEAD^{commit}") {
		t.Fatalf("named work followed HEAD: %v", calls)
	}
	calls = nil
	if got := finishWork("/worktree", "missing", git); !reflect.DeepEqual(got, map[string]any{"branch": "missing", "sha": "", "repo": "/repo"}) {
		t.Fatalf("missing branch: %v", got)
	}
	if got := finishWork("/worktree", "", git); !reflect.DeepEqual(got, map[string]any{"branch": "other", "sha": "head-sha"}) {
		t.Fatalf("unnamed work: %v", got)
	}
}
