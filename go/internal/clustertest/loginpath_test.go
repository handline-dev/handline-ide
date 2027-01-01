package clustertest

import (
	"testing"

	"github.com/handline/handline/go/kit/joined"
)

func TestLoginPathSurvivesPromotion(t *testing.T) {
	cluster := Start(t, Opts{Runners: 2})
	runner, other := cluster.Runners[0], cluster.Runners[1]
	ready(t, cluster, runner, other)
	folder := t.TempDir()
	before, err := runner.Call("daemon.login_path", map[string]any{"path": folder})
	if err != nil || before["changed"] != true {
		t.Fatalf("update: %v %v", before, err)
	}
	if _, err := runner.Hl("node", "promote"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "promoted runner", func() bool { return isMaster(runner, joined.NodeIDOf(runner.Home), 2) })
	after, err := runner.Call("daemon.login_path", map[string]any{"path": folder})
	if err != nil || after["changed"] != false {
		t.Fatalf("after promotion: %v %v", after, err)
	}
}
