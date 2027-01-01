package reads

import (
	"testing"

	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/githubconn"
)

func TestGitHubWarningBelongsOnlyToItsPerson(t *testing.T) {
	e := testEnv(t)
	who := github.Who{ID: 42, Login: "example"}
	if _, err := githubconn.Apply(e.DB, "p2", "box", githubconn.Event{Kind: githubconn.Report, Present: true, Who: who, Check: "refused", At: 10}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		person string
		want   int
	}{{"p1", 0}, {"p2", 1}, {"p3", 0}} {
		warnings, err := e.For(test.person).gitHubWarnings()
		if err != nil || len(warnings) != test.want {
			t.Fatalf("%s: %+v, %v", test.person, warnings, err)
		}
		if test.want != 0 && (warnings[0].id != "github:p2@box" || warnings[0].view["reason"] != "ended") {
			t.Fatalf("wrong warning: %+v", warnings[0])
		}
	}
}
