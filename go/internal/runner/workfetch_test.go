package runner

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/testgit"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

var fetchGit = testgit.Run

// repoWithCommit is a new repository whose one commit is returned; bare makes it a bare repository like the mirror.
func repoWithCommit(t *testing.T, name string) (string, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	fetchGit(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "f"), []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
	fetchGit(t, dir, "add", "f")
	fetchGit(t, dir, "commit", "-q", "-m", name)
	return dir, fetchGit(t, dir, "rev-parse", "HEAD")
}

// A commit the repository lacks comes from this machine's own mirror first, with no link; with neither the mirror nor a direct link
// (none, so the relay and phone data are no way either) the call is refused and says so.
func TestWorkFetchTakesTheCommitFromTheMirrorFirstAndNeedsADirectLinkOtherwise(t *testing.T) {
	home := t.TempDir()
	r := &Runner{cfg: Config{Home: home}}
	repo, _ := repoWithCommit(t, "target")
	mirrorSource, sha := repoWithCommit(t, "mirrored")
	params := map[string]any{"repo": repo, "ref": "refs/handline/work/7-0", "sha": sha}

	var refused *rpc.Error
	if _, err := r.workFetch(params); !errors.As(err, &refused) || refused.Data["gate"] != "link" {
		t.Fatalf("with no mirror and no link: %v", err)
	}
	if _, err := r.workFetch(map[string]any{"repo": repo, "ref": "refs/handline/work/7-0", "sha": "nope"}); err == nil {
		t.Fatal("a name that is no commit was taken")
	}

	r.link, r.relayed = &rpc.Link{}, true
	if _, err := r.workFetch(params); !errors.As(err, &refused) || refused.Data["gate"] != "link" {
		t.Fatalf("over the relay: %v", err)
	}
	r.link, r.relayed = nil, false

	mirror := workbundle.MirrorRepo(home)
	if out := gitrun.RunTimeout(home, time.Minute, "clone", "-q", "--bare", mirrorSource, mirror); out.RC != 0 {
		t.Fatal(out.Stderr)
	}
	got, err := r.workFetch(params)
	if err != nil || got.(map[string]any)["have"] != true || !holds(repo, sha) {
		t.Fatalf("from the mirror: %v %v", got, err)
	}
	if _, err := r.workFetch(params); err != nil { // already there
		t.Fatalf("a second ask: %v", err)
	}
}

func TestWorkFetchRefusesARefThatIsNotAClaimRef(t *testing.T) {
	r := &Runner{cfg: Config{Home: t.TempDir()}}
	repo, _ := repoWithCommit(t, "target")
	for _, ref := range []string{"refs/heads/main", "-d", "refs/handline/work/1-0/../../heads/main", "refs/handline/work/1:2"} {
		if _, err := r.workFetch(map[string]any{"repo": repo, "ref": ref, "sha": strings.Repeat("a", 40)}); err == nil {
			t.Fatalf("%q was taken", ref)
		}
	}
}
