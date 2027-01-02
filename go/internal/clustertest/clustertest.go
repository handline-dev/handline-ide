// Package clustertest is cluster.Start for a test: handlined and hl built from this tree by tools/test-go.sh, homes in a short
// temp folder, every process stopped and the homes removed when the test ends, the daemons' logs printed when it failed. Each cluster
// has its own root, free ports, tmux servers and machine ids, so the tests run side by side.
package clustertest

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/cluster"
)

// Opts are Start's choices: how many runners (0 is 1) and more handlined flags for every node.
type Opts struct {
	Runners   int
	Flags     []string
	Env       []string
	RunnerBin string // the runners' handlined and hl, "" for Build's
	Bin       string // the master's handlined and hl, "" for Build's
}

// Build is the folder of the handlined and hl built from this tree, which tools/test-go.sh builds into a folder named by their hash and
// passes as HANDLINE_TEST_BIN: the name is what keys go test's cached result to the daemon's code, which the test binary does not link.
// A run without it fails: its result would be cached against nothing the daemon's code changes.
func Build(t testing.TB) string {
	t.Helper()
	dir := os.Getenv("HANDLINE_TEST_BIN")
	if dir == "" {
		t.Fatal("HANDLINE_TEST_BIN is not set: run this test with tools/test-go.sh <package> [-run <name>], which builds the daemon it runs")
	}
	return dir
}

// BuildAs is a folder of handlined and hl built from this tree stamped as version v: a machine on another build than Build's.
func BuildAs(t testing.TB, v string) string {
	t.Helper()
	Build(t) // keys the result to the daemon's code
	mod, err := moduleDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cmd := exec.CommandContext(context.Background(), "go", "-C", mod, "build", "-ldflags", "-X github.com/handline/handline/go/kit/version.Sha="+v, "-o", dir+"/", "./cmd/handlined", "./cmd/hl")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return dir
}

// moduleDir is the daemon's module folder, which internal reaches no other from. It is asked of go and passed as -C, never stat'd or
// made a command's folder here: go test keys its cache on the paths a test touches in the module, and this one is per checkout.
func moduleDir() (string, error) {
	mod, err := exec.CommandContext(context.Background(), "go", "env", "GOMOD").Output()
	if err != nil {
		return "", fmt.Errorf("go env GOMOD: %w", err)
	}
	return filepath.Dir(strings.TrimSpace(string(mod))), nil
}

// Start is a master and o.Runners runners, each joined and On.
func Start(t testing.TB, o Opts) *cluster.Cluster {
	t.Helper()
	bin := Build(t)
	if o.Bin != "" {
		bin = o.Bin
	}
	dir, err := filepath.EvalSymlinks(os.TempDir()) // a device reports the folders it made by their real path
	if err != nil {
		t.Fatal(err)
	}
	root, err := os.MkdirTemp(dir, rootPattern(dir, t.Name())) // not t.TempDir(): it can take a socket path past its 104 bytes
	if err != nil {
		t.Fatal(err)
	}
	c, err := cluster.Start(cluster.Opts{Bin: bin, RunnerBin: o.RunnerBin, Root: root, Runners: o.Runners, Flags: o.Flags,
		Env: o.Env})
	t.Cleanup(func() {
		if c != nil {
			if err := c.Stop(); err != nil {
				t.Error(err)
			}
		}
		if t.Failed() {
			logs(t, root)
		}
		if err := os.RemoveAll(root); err != nil {
			t.Error(err)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// maxRoot is the longest root whose sockets still bind: the longest under it is <root>/runner1/chat/<12 hex>.sock.
const maxRoot = 70

// rootPattern is the os.MkdirTemp pattern of a test's root in dir. It names the test, so a root tools/leakcheck.py finds left says
// which test left it, also one written again after its removal. The name is cut to what the sockets under the root can spare.
// A repeated subtest's name holds a '#', which would cut a "file:" database address off there, so it is replaced.
func rootPattern(dir, test string) string {
	name := strings.NewReplacer("/", "-", "#", "-").Replace(strings.TrimPrefix(test, "Test"))
	spare := maxRoot - len(dir) - len("/hlc-") - len("-4294967295") // MkdirTemp adds up to ten digits
	return "hlc-" + name[:max(0, min(len(name), spare))] + "-"
}

func logs(t testing.TB, root string) {
	found, _ := filepath.Glob(filepath.Join(root, "*", "handlined.log"))
	for _, f := range found {
		if b, err := os.ReadFile(f); err == nil {
			t.Logf("--- %s\n%s", f, b)
		}
	}
}
