package clustertest

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/internal/testgit"
)

// serveRepo makes a repository named name under root with one commit on main, serves it over git:// on 127.0.0.1 until the test ends,
// and returns its address once it answers. The daemons refuse a file path as a workspace's origin.
func serveRepo(t *testing.T, root, name string) string {
	t.Helper()
	served := filepath.Join(root, "served")
	bare := filepath.Join(served, name+".git")
	gitIn(t, root, "init", "-q", "--bare", "-b", "main", bare)
	src := filepath.Join(root, "src-"+name)
	gitIn(t, root, "clone", "-q", bare, src)
	gitIn(t, src, "commit", "-q", "--allow-empty", "-m", "first")
	gitIn(t, src, "push", "-q", "origin", "HEAD:main")
	port, err := cluster.FreePort()
	if err != nil {
		t.Fatal(err)
	}
	return testgit.Serve(t, served, port, name)
}
