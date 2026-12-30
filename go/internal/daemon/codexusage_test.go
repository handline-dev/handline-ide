package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/accounts/usagepoll"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/paths"
)

// codexSaid has codex under configDir, logged in, hear from the vendor at at that pct of its 5-hour window is used, on plan ("" none).
func codexSaid(t *testing.T, configDir string, at time.Time, pct int, plan string) {
	t.Helper()
	day := filepath.Join(configDir, "sessions", "2026", "12", "14")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	line := fmt.Sprintf(`{"timestamp":%q,"type":"event_msg","payload":{"type":"token_count","rate_limits":{"primary":{"used_percent":%d,"window_minutes":300,"resets_at":%d},"plan_type":%q}}}`+"\n",
		at.UTC().Format(time.RFC3339Nano), pct, time.Now().Add(time.Hour).Unix(), plan)
	if err := os.WriteFile(filepath.Join(day, "rollout-x.jsonl"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A Codex account logged in on the master and on a runner is read on both, each from its own files, and the figures the vendor gave
// last stand, whichever machine was read last.
func TestACodexAccountsNewestFiguresStandWhicheverMachineHasThem(t *testing.T) {
	bin, err := filepath.Abs(filepath.Join("testdata", "codexlogin"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	master, node, home, _, r := masterWithRunnerAs(t, nil, func(c *runner.Config) {
		c.Accounts, c.Meter = nil, &usagepoll.Meter{Home: c.Home}
	})
	mhome := master.cfg.Home
	mdir, err := (team.Accounts{Home: mhome}).Add("cx", "codex")
	if err != nil {
		t.Fatal(err)
	}
	folder, err := team.NewLoginFolder(master.db, node, "cx")
	if err != nil {
		t.Fatal(err)
	}
	there := filepath.Join(paths.AccountsDir(home), paths.Unregistered, folder)
	if err := os.MkdirAll(there, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(there, "vendor"), []byte("codex\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	codexSaid(t, mdir, now.Add(-time.Hour), 20, "")
	codexSaid(t, filepath.Join(there, ".codex"), now.Add(-time.Minute), 100, "")

	var ahead time.Duration // how far the master's clock is ahead of the runner's
	meter := &usagepoll.Meter{Home: mhome, Now: func() time.Time { return time.Now().Add(ahead) }}
	masterReads := func() {
		t.Helper()
		rd, _ := meter.Read(t.Context(), "cx")
		if rd == nil || !usage.Record(mhome, *rd) {
			t.Fatalf("the master's own reading %+v was not recorded", rd)
		}
	}
	beat := func() {
		t.Helper()
		if err := r.SendBeat(); err != nil {
			t.Fatal(err)
		}
	}
	stands := func(when string, want int) {
		t.Helper()
		if got := (&usage.Env{Home: mhome}).Read("cx").ShortTrusted(); got == nil || *got != want {
			t.Fatalf("%s: cx reads %v, want %d%%", when, got, want)
		}
	}
	masterReads()
	stands("read on the master alone", 20)
	beat() // its answer names the folders the runner reads
	r.MeterOne(t.Context())
	beat()
	stands("used up on the runner", 100)
	ahead = 2 * time.Second // the master reads its older figures in a later second
	masterReads()
	stands("the master read its own again", 100)
	codexSaid(t, mdir, now, 30, "")
	masterReads()
	stands("a later turn on the master", 30)
	beat()
	stands("the runner's older figures came again", 30)
}

// A Codex account used only on a runner records the plan the runner's files name on the master, and keeps it when an older runner's beat
// names no plan, or a beat names a plan given before the one held.
func TestARunnersCodexPlanIsRecordedOnTheMaster(t *testing.T) {
	bin, err := filepath.Abs(filepath.Join("testdata", "codexlogin"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	master, node, home, _, r := masterWithRunnerAs(t, nil, func(c *runner.Config) {
		c.Accounts, c.Meter = nil, &usagepoll.Meter{Home: c.Home}
	})
	mhome := master.cfg.Home
	if _, err := (team.Accounts{Home: mhome}).Add("cx", "codex"); err != nil {
		t.Fatal(err)
	}
	folder, err := team.NewLoginFolder(master.db, node, "cx")
	if err != nil {
		t.Fatal(err)
	}
	there := filepath.Join(paths.AccountsDir(home), paths.Unregistered, folder)
	if err := os.MkdirAll(there, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(there, "vendor"), []byte("codex\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	codexSaid(t, filepath.Join(there, ".codex"), time.Now().Add(-time.Minute), 10, "prolite")
	for _, step := range []func() error{r.SendBeat, func() error { r.MeterOne(t.Context()); return nil }, r.SendBeat} {
		if err := step(); err != nil {
			t.Fatal(err)
		}
	}
	held := func(when string) {
		t.Helper()
		if got, _ := (team.Accounts{Home: mhome}).RecordedSubscriptionType("cx"); got != "prolite" {
			t.Fatalf("%s: the master holds plan %q, want prolite", when, got)
		}
	}
	held("after the runner's beat")
	hour := int64(3600)
	master.nodes.Reading("cx", runner.BeatReading{Windows: []runner.BeatWindow{{Minutes: 300}}}, time.Now())
	held("an older runner's beat with no plan")
	master.nodes.Reading("cx", runner.BeatReading{SaidAgeS: &hour, Windows: []runner.BeatWindow{{Minutes: 300}}, Plan: "plus"}, time.Now())
	held("a plan given before the one held")
	zero := int64(0)
	master.nodes.Reading("cx", runner.BeatReading{SaidAgeS: &zero, Windows: []runner.BeatWindow{{Minutes: 300}}, Plan: "pro"}, time.Now())
	if got, _ := (team.Accounts{Home: mhome}).RecordedSubscriptionType("cx"); got != "pro" {
		t.Fatalf("a plan given later: the master holds %q, want pro", got)
	}
}

func TestLateHeartbeatKeepsNewerUsageAndReadAsk(t *testing.T) {
	master, _, _, _, _ := masterWithRunnerAs(t, nil, func(*runner.Config) {})
	home := master.cfg.Home
	if _, err := (team.Accounts{Home: home}).Add("cx", "codex"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	newPct, oldPct := 70, 20
	if !usage.RecordNewer(home, usage.Reading{Account: "cx", At: now - 10, Windows: []usage.ReadingWindow{{Minutes: 300, Pct: &newPct, Reset: now + 3600}}}) {
		t.Fatal("new reading not recorded")
	}
	if err := usagepoll.AskRead(master.db, "cx", now-5); err != nil {
		t.Fatal(err)
	}
	master.nodes.Reading("cx", runner.BeatReading{Windows: []runner.BeatWindow{{Minutes: 300, Pct: &oldPct, Reset: now + 3600}}}, time.Unix(now-30, 0))
	if got := (&usage.Env{Home: home}).Read("cx").ShortTrusted(); got == nil || *got != newPct {
		t.Fatalf("new reading lost: %v", got)
	}
	if got := usagepoll.AskedAt(master.db, "cx"); got != now-5 {
		t.Fatalf("read ask lost: %d", got)
	}
}
