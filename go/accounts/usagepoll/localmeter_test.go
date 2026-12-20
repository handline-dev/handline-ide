package usagepoll

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// codexAccount is a codex account in a scratch home, its CODEX_HOME holding the fixture rollout when one is named.
func codexAccount(t *testing.T, fixture string) (home string) {
	t.Helper()
	home = t.TempDir()
	dir := teamtest.AccountDir(t, home, "cx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vendor"), []byte("codex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fixture == "" {
		return home
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "agentctl", "agent", "codex", "testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := team.AccountConfigDir(home, "cx")
	if err != nil {
		t.Fatal(err)
	}
	day := filepath.Join(cfg, "sessions", "2026", "12", "14")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(day, "rollout-x.jsonl"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// A codex account is read from its own rollout, asking no process: its windows as the vendor gave them, a window past its reset as empty,
// and an account with no rollout yet as no reading at all.
func TestACodexAccountIsReadFromItsRollout(t *testing.T) {
	home := codexAccount(t, "rollout-wall.jsonl")
	if !usage.Metered(home, "cx") {
		t.Fatal("a codex account is unmetered")
	}
	at := int64(1797207966) // a minute after the figures were given
	m := &Meter{Home: home, Now: func() time.Time { return time.Unix(at, 0) }, Open: nil}
	r, refused := m.Read(context.Background(), "cx")
	if r == nil || refused || r.At != at || r.Said != 1797207906 || len(r.Windows) != 2 || *r.Windows[0].Pct != 100 || r.Windows[0].Minutes != 300 ||
		r.Windows[0].Reset != 1797211506 || *r.Windows[1].Pct != 40 || r.Windows[1].Minutes != 10080 {
		t.Fatalf("%+v %v", r, refused)
	}
	m.Now = func() time.Time { return time.Unix(1797211506, 0) }
	if r, _ := m.Read(context.Background(), "cx"); r == nil || *r.Windows[0].Pct != 0 || r.Windows[0].Reset != 0 || *r.Windows[1].Pct != 40 {
		t.Fatalf("past its reset: %+v", r)
	}
	if r, refused := (&Meter{Home: codexAccount(t, "")}).Read(context.Background(), "cx"); r != nil || refused {
		t.Fatalf("no rollout: %+v %v", r, refused)
	}
}

// A runner that keeps saying its older figures does not keep the master from reading its own files, which hold a later turn; and that
// read, which starts no process, leaves the tick's one for an account asked of its CLI.
func TestARunnersOlderFiguresDoNotHideATurnOnTheMaster(t *testing.T) {
	r := newRig(t, "cx", "a")
	if err := os.WriteFile(filepath.Join(teamtest.AccountDir(t, r.home, "cx"), "vendor"), []byte("codex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	said := func(at, said int64, pct int) usage.Reading {
		rd := reading("cx", pct, 10, now+5000)
		rd.At, rd.Said = at, said
		return *rd
	}
	usage.Record(r.home, said(now-200, now-5000, 20))
	usage.RecordNewer(r.home, said(now-10, now-9000, 5)) // the runner's, read after the master's turn at now-40
	mine := said(now, now-40, 100)
	r.m.give["cx"], r.m.give["a"] = &mine, reading("a", 1, 1, now+5000)
	usage.Record(r.home, usage.Reading{Account: "a", At: now - 1, Windows: reading("a", 1, 1, now-1).Windows}) // due, and read last
	r.p.Tick(t.Context())
	if got := r.b.Env.Read("cx").ShortTrusted(); got == nil || *got != 100 {
		t.Fatalf("cx reads %v, want the master's own later 100%%", got)
	}
	if len(r.m.asked) != 2 || r.m.asked[0] != "cx" || r.m.asked[1] != "a" {
		t.Fatalf("one tick asked %v", r.m.asked)
	}
}

// A codex Pro account's one window is its week: the reading carries an empty 5-hour window first, so the week reads as its longest and
// the 5-hour one as none on this plan.
func TestACodexPlanWithOnlyAWeekReadsAsNoFiveHourWindow(t *testing.T) {
	m := &Meter{Home: codexAccount(t, "rollout-week.jsonl"), Now: func() time.Time { return time.Unix(1797207900, 0) }}
	r, _ := m.Read(context.Background(), "cx")
	if r == nil || len(r.Windows) != 2 || r.Windows[0].Minutes != FiveHourMinutes || r.Windows[0].Pct != nil ||
		r.Windows[1].Minutes != SevenDayMinutes || *r.Windows[1].Pct != 12 {
		t.Fatalf("%+v", r)
	}
	// The free plan's one window is its day, and it has its own limits: it stays as codex gave it.
	m = &Meter{Home: codexAccount(t, "rollout-limits.jsonl"), Now: func() time.Time { return time.Unix(1797207900, 0) }}
	if r, _ := m.Read(context.Background(), "cx"); r == nil || len(r.Windows) != 1 || r.Windows[0].Minutes != 1440 {
		t.Fatalf("free: %+v", r)
	}
}
