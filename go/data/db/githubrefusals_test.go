package db

import (
	"slices"
	"testing"

	"github.com/handline/handline/go/kit/storetest"
)

func TestGitHubRefusalsAreKeptPerAgentAndListedByMachine(t *testing.T) {
	d := storetest.Open(t)
	for _, c := range []struct {
		agent, node string
		at          int64
	}{{"a", "n1", 1}, {"b", "n2", 1}, {"a", "n2", 2}} {
		if err := NoteGitHubRefused(d, c.agent, c.node, "o/r", c.at); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := GitHubRefusedOn(d, "n2"); !slices.Equal(got, []string{"a", "b"}) {
		t.Fatalf("refused on n2: %v", got)
	}
	if err := ClearGitHubRefusal(d, "a"); err != nil {
		t.Fatal(err)
	}
	if _, found, _ := GitHubRefusalOf(d, "a"); found {
		t.Fatal("a stays")
	}
}
