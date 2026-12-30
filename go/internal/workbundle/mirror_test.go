package workbundle

import (
	"path/filepath"
	"sync"
	"testing"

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
