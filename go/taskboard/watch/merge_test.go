package watch

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestAPullRequestCanMergeOnlyWhenTheHostSaysClean(t *testing.T) {
	for state, want := range map[string]bool{"CLEAN": true, "BLOCKED": false, "BEHIND": false, "DIRTY": false, "UNSTABLE": false, "": false} {
		p := ghPull{State: "OPEN", MergeStateStatus: state}.pull("o/r")
		if p.CanMerge() != want {
			t.Errorf("%q: can merge %v", state, p.CanMerge())
		}
	}
	if p := (ghPull{State: "OPEN", MergeStateStatus: "CLEAN", ReviewDecision: "CHANGES_REQUESTED"}).pull("o/r"); p.CanMerge() {
		t.Error("changes requested")
	}
	if p := (ghPull{State: "OPEN", IsDraft: true, MergeStateStatus: "CLEAN"}).pull("o/r"); p.CanMerge() {
		t.Error("a draft")
	}
}

func TestAMergeNamesTheHeadItIsMadeAt(t *testing.T) {
	var calls []string
	g := &GitHub{Run: func(_ context.Context, args ...string) ([]byte, error) {
		calls = append(calls, strings.Join(args, " "))
		if args[0] == "repo" {
			return []byte(`{"squashMergeAllowed":false,"mergeCommitAllowed":true,"rebaseMergeAllowed":true}`), nil
		}
		return nil, errors.New("Head branch was modified")
	}}
	if err := g.MergePull(context.Background(), "o/r", 7, ""); err == nil {
		t.Fatal("a merge with no head")
	}
	if err := g.MergePull(context.Background(), "o/r", 7, "abc123"); err == nil {
		t.Fatal("the host's refusal is lost")
	}
	if got := calls[len(calls)-1]; got != "pr merge 7 -R o/r --match-head-commit abc123 --merge" {
		t.Fatalf("%q", got)
	}
}

func TestOnlyWhoMayWriteCounts(t *testing.T) {
	g := &GitHub{Run: func(_ context.Context, args ...string) ([]byte, error) {
		switch args[1] {
		case "repos/o/r/collaborators/w/permission":
			return []byte("write\n"), nil
		case "repos/o/r/collaborators/r/permission":
			return []byte("read\n"), nil
		}
		return nil, errors.New("gh api: HTTP 404")
	}}
	for login, want := range map[string]bool{"w": true, "r": false, "x": false, "": false, "a/b": false} {
		if got, err := g.CanWrite(context.Background(), "o/r", login); err != nil || got != want {
			t.Errorf("%q: %v %v", login, got, err)
		}
	}
}
