package lentrun

import (
	"strings"
	"testing"
)

const repoEmail = "test@example.invalid" // local-ref-ok: the identity repo gives its fixture

// The base a caller sends names only branches, origin's included, each at a full commit id: a tag, origin/HEAD as a branch, a name git
// refuses or a revision that is not an id is refused, and origin/HEAD names only a branch of origin. The caller's identity is its repo's user.email.
func TestABaseNamesOnlyBranches(t *testing.T) {
	top := repo(t)
	sha := run(t, top, "rev-parse", "HEAD")
	for _, b := range []Base{{Refs: map[string]string{"refs/tags/v1": sha}}, {Refs: map[string]string{originHead: sha}},
		{Refs: map[string]string{"refs/heads/a..b": sha}}, {OriginHead: "refs/heads/main"},
		{Refs: map[string]string{"refs/heads/main": "-d"}}, {Refs: map[string]string{"refs/heads/main": "HEAD~1"}},
		{Refs: map[string]string{"refs/heads/main": strings.ToUpper(sha)}}} {
		if err := SetBase(top, b); err == nil {
			t.Fatalf("%+v was set", b)
		}
	}
	if err := SetBase(top, Base{Refs: map[string]string{"refs/remotes/origin/main": sha}, OriginHead: "refs/remotes/origin/main"}); err != nil {
		t.Fatal(err)
	}
	if got := BaseOf(top); got.Refs["refs/heads/main"] != sha || got.Refs["refs/remotes/origin/main"] != sha ||
		got.OriginHead != "refs/remotes/origin/main" || strings.Join(got.Commits(), " ") != sha {
		t.Fatalf("%+v", got)
	}
	if got := Identity(top); got != repoEmail {
		t.Fatalf("identity %q", got)
	}
}
