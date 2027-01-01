package clustertest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/addr"
)

func TestDaemonRestartStartsQueuedAndRetryingAgents(t *testing.T) {
	mod, err := moduleDir()
	if err != nil {
		t.Fatal(err)
	}
	// The fake driver is built by the subprocess, so make its source part of this test's cache key.
	if _, err := os.ReadFile(filepath.Join(mod, "agentctl", "agent", "fake", "fake.go")); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	build := exec.CommandContext(context.Background(), "go", "-C", mod, "build", "-tags", "fakes", "-o", bin+"/", "./cmd/handlined", "./cmd/hl")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build fake daemon: %v\n%s", err, out)
	}
	c := Start(t, Opts{Bin: bin, Flags: []string{"-claude", "/usr/bin/true"}})
	if err := c.Master.Stop(); err != nil {
		t.Fatal(err)
	}
	q := teamtest.Seed(t, c.Master.Home, "desk/starter", "desk/retrier")
	account := teamtest.AccountDir(t, c.Master.Home, "fake-test")
	if err := os.MkdirAll(filepath.Join(account, ".fake"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(account, "vendor"), []byte("fake"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(t.TempDir(), "repo")
	clone := exec.CommandContext(context.Background(), "git", "clone", "-q", "--no-hardlinks", filepath.Dir(mod), repo)
	if out, err := clone.CombinedOutput(); err != nil {
		t.Fatalf("clone test repository: %v\n%s", err, out)
	}
	for _, name := range []string{"desk/starter", "desk/retrier"} {
		teamtest.Set(t, c.Master.Home, name, "repo", repo, "session_mode", "terminal", "vendor", "fake", "account", "fake-test")
	}
	starter := teamtest.Key(t, c.Master.Home, "desk/starter")
	retrier := teamtest.Key(t, c.Master.Home, "desk/retrier")
	if err := sessiontest.Set(q, starter, "QUEUED", 0, "starting"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sessionstate.Failed(q, retrier, sessionstate.Cause{Kind: verdict.StuckStart, What: "start failed"}); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.Retry(q, retrier, "retry"); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{starter, retrier} {
		if _, err := db.AddRequest(q, db.NewRequest{Requester: "p1", Target: target, Body: "start", Kind: "ask"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.Master.Restart(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "both sessions to start", func() bool {
		for _, target := range []string{starter, retrier} {
			row, err := db.GetAgentState(q, target)
			if err != nil || row == nil || row.Terminal.String == "" || row.Closed() || row.StopKind.Valid {
				return false
			}
			if _, found, err := db.LastEventID(q, target, "SessionStart"); err != nil || !found {
				return false
			}
		}
		return true
	})
}

// The main daemon must resume the persisted handoff deadline after its process is restarted.
func TestDaemonRestartResumesSessionWork(t *testing.T) {
	c := Start(t, Opts{Flags: []string{"-claude", "/usr/bin/true"}})
	if err := c.Master.Stop(); err != nil {
		t.Fatal(err)
	}
	q := teamtest.Seed(t, c.Master.Home, "desk/worker", "desk/starter", "desk/retrier")
	agent := teamtest.Key(t, c.Master.Home, "desk/worker")
	starter := teamtest.Key(t, c.Master.Home, "desk/starter")
	retrier := teamtest.Key(t, c.Master.Home, "desk/retrier")
	for _, name := range []string{"desk/worker", "desk/starter", "desk/retrier"} {
		teamtest.Set(t, c.Master.Home, name, "session_mode", "terminal")
	}
	if err := sessiontest.Set(q, starter, "QUEUED", 0, "starting"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := sessionstate.Failed(q, retrier, sessionstate.Cause{Kind: verdict.StuckStart, What: "start failed"}); err != nil {
		t.Fatal(err)
	}
	if err := sessionstate.Retry(q, retrier, "retry"); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{starter, retrier} {
		if _, err := db.AddRequest(q, db.NewRequest{Requester: "p1", Target: target, Body: "start", Kind: "ask"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := sessionstate.HandoffStarted(q, agent, "closing"); err != nil {
		t.Fatal(err)
	}
	if err := sessiontest.Handoff(q, "h", agent, "", "x", time.Now().Add(-time.Minute).Unix()); err != nil {
		t.Fatal(err)
	}
	if err := c.Master.Restart(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the interrupted handoff to time out", func() bool {
		row, err := db.GetAgentState(q, agent)
		if err != nil || row == nil || row.State != "PARKED" || row.WakeAt.Int64 == 0 || row.StopTries != 1 {
			return false
		}
		history, err := db.LatestHandoff(q, agent)
		return err == nil && history != nil && history.State == "degraded" && strings.Contains(history.Detail.String, "deadline passed")
	})
	waitFor(t, "both waiting starts to be considered", func() bool {
		log, err := os.ReadFile(c.Master.Log())
		if err != nil {
			return false
		}
		text := string(log)
		return strings.Contains(text, addr.Ref(starter)+": 1 request(s) waiting and it has no terminal") &&
			strings.Contains(text, addr.Ref(retrier)+": 1 request(s) waiting and it has no terminal")
	})
}
