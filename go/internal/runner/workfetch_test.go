package runner

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/testgit"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestWorkFetchBringsOnlyTheOwedEditsAndLeavesNoRef(t *testing.T) {
	source, head := repoWithCommit(t, "source")
	root := t.TempDir()
	target := filepath.Join(root, "target")
	fetchGit(t, root, "clone", "-q", source, target)
	if err := os.WriteFile(filepath.Join(source, "new"), []byte("edits"), 0o644); err != nil {
		t.Fatal(err)
	}
	sha, err := gitrun.ScratchCommit(context.Background(), source, head, "Save edits", []string{"new"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ref := workrefs.EditsRef(1, 0)
	fetchGit(t, source, "update-ref", ref, sha)
	link := forwardTestLink(t, func(_ *rpc.Conn, params map[string]any) (any, error) {
		if params["ref"] != ref {
			t.Fatalf("unexpected ref %v", params["ref"])
		}
		var have []string
		for _, item := range params["have"].([]any) {
			if value, ok := item.(string); ok {
				have = append(have, value)
			}
		}
		offset, _ := rpc.AsInt(params["offset"])
		return workbundle.Serve(t.TempDir(), "runner", source, ref, have, offset)
	})
	r := &Runner{cfg: Config{Home: t.TempDir()}, link: link}
	if _, err := r.workFetch(map[string]any{"repo": target, "ref": ref, "sha": sha, "base": head}); err != nil {
		t.Fatal(err)
	}
	if !holds(target, sha) {
		t.Fatal("snapshot objects did not arrive")
	}
	if gitrun.Run(target, "show-ref", "--verify", "--quiet", ref).RC == 0 {
		t.Fatal("the runner kept the snapshot ref")
	}
}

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

func TestPullsOfOneFolderForTwoClaimsKeepApart(t *testing.T) {
	source, _ := repoWithCommit(t, "source")
	big := make([]byte, workbundle.Chunk+1<<10) // random, so its bundle takes more than one piece
	if _, err := rand.Read(big); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "big"), big, 0o644); err != nil {
		t.Fatal(err)
	}
	fetchGit(t, source, "add", "big")
	fetchGit(t, source, "commit", "-q", "-m", "big")
	r := &Runner{cfg: Config{Home: t.TempDir()}}
	piece := func(task, offset int, have ...any) workbundle.Answer {
		t.Helper()
		got, err := r.serveWork(map[string]any{"task": task, "claim": 0, "offset": json.Number(strconv.Itoa(offset)), "have": have}, "a1", source, "HEAD")
		if err != nil {
			t.Fatal(err)
		}
		return got.(workbundle.Answer)
	}
	first := piece(1, 0)
	piece(2, 0, fetchGit(t, source, "rev-parse", "HEAD")) // another claim that holds the tip: it is sent nothing
	rest := piece(1, len(first.Data))
	if int64(len(first.Data)+len(rest.Data)) != first.Size {
		t.Fatalf("got %d and %d of %d bytes", len(first.Data), len(rest.Data), first.Size)
	}
}
