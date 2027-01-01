package workbundle

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

func TestConcurrentFirstUsersSeeAnInitializedMirror(t *testing.T) {
	repo := filepath.Join(t.TempDir(), "mirror.git")
	var workers sync.WaitGroup
	for range 20 {
		workers.Add(1)
		go func() {
			defer workers.Done()
			if err := EnsureMirror(repo); err != nil {
				t.Error(err)
				return
			}
			if out := gitrun.Run(repo, "rev-parse", "--is-bare-repository"); out.RC != 0 {
				t.Errorf("mirror not initialized: %s", out.Stderr)
			}
		}()
	}
	workers.Wait()
}

func TestTheLockOfAKilledBundleStopsNoLaterOne(t *testing.T) {
	repo, dir := t.TempDir(), t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "commit", "-q", "--allow-empty", "-m", "one"}} {
		if out := gitrun.Run(repo, args...); out.RC != 0 {
			t.Fatal(out.Stderr)
		}
	}
	lock := filepath.Join(dir, "serve-"+key("a1", repo, "HEAD")+".bundle.lock")
	if err := os.WriteFile(lock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "serve-abandoned.bundle")
	if err := os.WriteFile(old, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	before := time.Now().Add(-2 * abandoned)
	if err := os.Chtimes(old, before, before); err != nil {
		t.Fatal(err)
	}
	got, err := Serve(dir, "a1", repo, "HEAD", nil, 0)
	if err != nil || got.Size == 0 || int64(len(got.Data)) != got.Size {
		t.Fatalf("served %d of %d bytes: %v", len(got.Data), got.Size, err)
	}
	left, err := os.ReadDir(dir)
	if err != nil || len(left) != 1 {
		t.Fatalf("left behind: %v %v", left, err)
	}
}
