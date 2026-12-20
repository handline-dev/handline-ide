package compose

import (
	"os"
	"path/filepath"
	"testing"

	_ "github.com/handline/handline/go/agentctl/agent/codex" // the codex driver, as the daemon links it
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

func TestTheFounderCloserMarksTheCardDoneAsTheFounder(t *testing.T) {
	_, _, env, home := wired(t)
	card, _ := dbpkg.AddRequest(env.DB, dbpkg.NewRequest{Requester: "alice", Target: "p1", Body: "ends", Kind: "task"})
	tid, _ := dbpkg.NewTask(env.DB, "ends", "p1", "alice", 0, dbpkg.DefaultPriority, "decision", 0, "")
	dbpkg.LinkRequest(env.DB, tid, card)
	c := founderCloser{env: env, home: home}
	ok, msg, err := c.MarkDoneByFounder(env.DB, tid, "closed by the daemon: ended")
	if err != nil || !ok {
		t.Fatalf("ok=%v msg=%q err=%v", ok, msg, err)
	}
	var ev string
	env.DB.QueryRow("SELECT done_evidence FROM tasks WHERE id = ?", tid).Scan(&ev)
	if ev != "closed by the daemon: ended" {
		t.Fatalf("evidence %q", ev)
	}
	if ok, msg, err := c.MarkDoneByFounder(env.DB, tid, "again"); err != nil || ok || msg == "" {
		t.Fatalf("a done task refuses with a reason: ok=%v msg=%q err=%v", ok, msg, err)
	}
}

func TestAPlanThatCannotBeReadLeavesTheRecordedOne(t *testing.T) {
	_, _, _, home := wired(t)
	f := filepath.Join(teamtest.AccountDir(t, home, "a1"), "subscription.json")
	os.MkdirAll(filepath.Dir(f), 0o755)
	if err := os.WriteFile(f, []byte(`{"subscriptionType":"pro"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", t.TempDir()) // no claude to ask
	got, err := vendorPlans{home: home}.Refresh("a1")
	if err != nil || got != "pro" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// The plan is asked of the claude the daemon runs, never of whatever `claude` is on PATH: a test's fake stays its claude.
func TestAPlanIsAskedOfTheConfiguredClaude(t *testing.T) {
	_, _, _, home := wired(t)
	t.Setenv("PATH", t.TempDir()) // no claude on PATH
	dir := filepath.Join(teamtest.AccountDir(t, home, "a1"), ".claude")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte("{}"), 0o600) // logged in: only its presence is read
	cli := filepath.Join(t.TempDir(), "claude")
	if err := os.WriteFile(cli, []byte("#!/bin/sh\necho '{\"subscriptionType\": \"max\"}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	// No deadline: this checks which claude is asked, not how fast a fake written a moment ago first runs on a loaded machine.
	if got, err := (vendorPlans{home: home, cli: cli, wait: -1}).Refresh("a1"); err != nil || got != "max" {
		t.Fatalf("got %q, %v", got, err)
	}
}

// A codex account's plan is the plan_type codex wrote with its last limits, asking no CLI.
func TestACodexPlanIsThePlanTypeItsLimitsName(t *testing.T) {
	_, _, _, home := wired(t)
	t.Setenv("PATH", t.TempDir()) // nothing to ask
	acct := teamtest.AccountDir(t, home, "cx")
	day := filepath.Join(acct, ".codex", "sessions", "2026", "12", "14")
	b, err := os.ReadFile(filepath.Join("..", "..", "agentctl", "agent", "codex", "testdata", "rollout-week.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, step := range []func() error{
		func() error { return os.MkdirAll(day, 0o755) },
		func() error { return os.WriteFile(filepath.Join(acct, "vendor"), []byte("codex\n"), 0o644) },
		func() error { return os.WriteFile(filepath.Join(day, "rollout-x.jsonl"), b, 0o600) },
	} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	p := vendorPlans{home: home}
	if got, err := p.Refresh("cx"); err != nil || got != "prolite" {
		t.Fatalf("got %q, %v", got, err)
	}
	if got, _ := p.Recorded("cx"); got != "prolite" {
		t.Fatalf("recorded %q", got)
	}
	// A plan a runner recorded as given later than this machine's rollout stands.
	if _, err := (team.Accounts{Home: home}).RecordPlan("cx", "pro", "", 1797900000); err != nil {
		t.Fatal(err)
	}
	if got, err := p.Refresh("cx"); err != nil || got != "pro" {
		t.Fatalf("after a later plan: got %q, %v", got, err)
	}
}
