package usage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

// accountAt writes account "a" with its 5h window at shortUsed percent resetting in shortMin minutes and its week at longUsed resetting in
// longS seconds.
func accountAt(t *testing.T, home string, shortUsed int, shortMin int64, longUsed int, longS int64) {
	t.Helper()
	writeStatus(t, home, "a", map[string]any{"collected_at": clock - 5, "windows": []any{
		map[string]any{"minutes": 300, "used_percent": shortUsed, "resets_at": clock + shortMin*60, "observed_at": clock - 5},
		map[string]any{"minutes": 10080, "used_percent": longUsed, "resets_at": clock + longS, "observed_at": clock - 5}}})
}

// weekAt writes an account whose week is half over (it resets in half a week) with the given weekly figure.
func weekAt(t *testing.T, home, acct string, used int) {
	t.Helper()
	writeStatus(t, home, acct, map[string]any{"collected_at": clock - 5, "windows": []any{
		map[string]any{"minutes": 300, "used_percent": 10, "resets_at": clock + 3600, "observed_at": clock - 5},
		map[string]any{"minutes": 10080, "used_percent": used, "resets_at": clock + WeekS/2, "observed_at": clock - 5}}})
}

func TestTheBucketHoldsTheWeeksElapsedShareAndABurstLessWhatIsSpent(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, clock)
	weekAt(t, home, "a", 50)
	h, ok := e.Headroom("a")
	if !ok || h < 0.0999 || h > 0.1001 {
		t.Fatalf("half the week and a 10%% burst, 50%% spent: %v %v", h, ok)
	}
	weekAt(t, home, "a", 60)
	if h, _ := e.Headroom("a"); h < -0.0001 || h > 0.0001 {
		t.Fatalf("spending the burst empties the bucket: %v", h)
	}
	writeStatus(t, home, "a", map[string]any{"collected_at": clock - 5, "windows": []any{}})
	if _, ok := e.Headroom("a"); ok {
		t.Fatal("a weekly figure nobody can read says nothing about pace")
	}
}

func TestHeadroomIsTheTighterOfThe5hAndTheWeeklyBucket(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, clock)
	// The week is half over with 20% spent (0.4 of room); the 5h window is a fifth over with 30% spent (0.0 of room).
	writeStatus(t, home, "a", map[string]any{"collected_at": clock - 5, "windows": []any{
		map[string]any{"minutes": 300, "used_percent": 30, "resets_at": clock + 4*3600, "observed_at": clock - 5},
		map[string]any{"minutes": 10080, "used_percent": 20, "resets_at": clock + WeekS/2, "observed_at": clock - 5}}})
	if h, ok := e.Headroom("a"); !ok || h < -0.0001 || h > 0.0001 {
		t.Fatalf("the 5h bucket is the tighter one: %v %v", h, ok)
	}
}

func TestThePaceStateIsWhereTheWeekStandsAgainstItsLine(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, clock)
	os.MkdirAll(teamtest.AccountDir(t, home, "a"), 0o755)
	// Half the week gone: the line is at 49 (98 x 1/2), the burst 10 points over it.
	for _, c := range []struct {
		used  int
		state string
	}{{40, PaceBehind}, {49, PaceBehind}, {54, PaceAhead}, {59, PaceAhead}, {60, PaceOver}} {
		weekAt(t, home, "a", c.used)
		if p := e.PaceNow("a"); p == nil || p.State != c.state || p.Line != 49 || p.Used != c.used {
			t.Fatalf("used %d: pace %+v, want %s on a line of 49", c.used, p, c.state)
		}
	}
}

func TestTheRunAheadSettingMovesWhereAheadBecomesOver(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, clock)
	if err := os.MkdirAll(teamtest.AccountDir(t, home, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	weekAt(t, home, "a", 59) // the line is at 49: ten points ahead
	for _, c := range []struct {
		config string
		state  string
	}{{"", PaceAhead}, {"pace_ahead_pts: \"10\"\n", PaceAhead}, {"pace_ahead_pts: \"0\"\n", PaceOver}, {"pace_ahead_pts: \"20\"\n", PaceAhead}} {
		write(c.config)
		if p := e.PaceNow("a"); p == nil || p.State != c.state {
			t.Fatalf("config %q: pace %+v, want %s", c.config, p, c.state)
		}
	}
	weekAt(t, home, "a", 62) // thirteen points ahead: a value the setting does not take falls back to the default of 10
	for _, c := range []string{"pace_ahead_pts: \"15\"\n", "pace_ahead_pts: 20\n", ""} {
		write(c)
		if p := e.PaceNow("a"); p == nil || p.State != PaceOver {
			t.Fatalf("config %q: pace %+v, want over", c, p)
		}
	}
	weekAt(t, home, "a", 79) // thirty points ahead
	for pts, state := range map[string]string{"20": PaceOver, "30": PaceAhead} {
		write("pace_ahead_pts: \"" + pts + "\"\n")
		if p := e.PaceNow("a"); p == nil || p.State != state {
			t.Fatalf("%s points: pace %+v, want %s", pts, p, state)
		}
	}
}

func TestAnAccountsRateEndsAtTheTarget(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, clock)
	os.MkdirAll(teamtest.AccountDir(t, home, "a"), 0o755)
	weekAt(t, home, "a", 79)
	p := e.PaceNow("a")
	if p == nil || p.State != PaceOver {
		t.Fatalf("79%% half way through: %+v, want over", p)
	}
	if want := (98.0 - 79) / (WeekS / 2 / 3600); p.RateH < want-1e-9 || p.RateH > want+1e-9 {
		t.Errorf("rate %v, want %v points an hour", p.RateH, want)
	}
	weekAt(t, home, "a", 99)
	if p := e.PaceNow("a"); p.RateH != 0 {
		t.Errorf("past the target: rate %v, want 0", p.RateH)
	}
	// A reading days old still holds until its reset.
	writeStatus(t, home, "a", map[string]any{"collected_at": clock - 2*86400, "windows": []any{
		map[string]any{"minutes": 300, "used_percent": 10, "resets_at": clock - 86400, "observed_at": clock - 2*86400},
		map[string]any{"minutes": 10080, "used_percent": 79, "resets_at": clock + WeekS/2, "observed_at": clock - 2*86400}}})
	if p := e.PaceNow("a"); p == nil || p.Used != 79 {
		t.Errorf("a stale weekly reading: %+v, want it judged", p)
	}
	writeStatus(t, home, "a", map[string]any{"collected_at": clock - 5, "windows": []any{}})
	if p := e.PaceNow("a"); p != nil {
		t.Errorf("no weekly figure: %+v, want none", p)
	}
}

func TestAWeekPastItsResetOrItsSubscriptionsEndIsPacedAsSuch(t *testing.T) {
	now, used := float64(clock), 60
	st := &AccountStatus{AsOf: &now, Long: AcctWindow{Minutes: 10080, Pct: &used, Reset: int64(now) - 10}}
	if p := PaceOf(st, now, 10); p != nil {
		t.Errorf("a reading whose reset has passed: %+v, want none", p)
	}
	st.Long.Reset, st.SubEnd = int64(now)+86400, now-3600
	if p := PaceOf(st, now, 10); p == nil || p.Line != 98 || p.RateH != 0 {
		t.Errorf("past its subscription's end the line is at the target: %+v", p)
	}
}

// The 5-hour test: from its fill, at the agents on it plus the newcomer (0.159 %/min), the window lasts MinStretchS before the line; a
// reset before the line starts it again from 0.
func TestAStartFailsTheFiveHourTestWhenTheWindowWouldNotLastAStretchBeforeItsLine(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, clock)
	var rows []float64
	for range MinSamples {
		rows = append(rows, 0.159/60)
	}
	measured := costsAt(rows, nil, "a")
	for _, c := range []struct {
		name         string
		used, resets int // percent used, minutes to the reset
		fillPerMin   float64
		line         int
		costs        *Costs
		unfit        bool
	}{
		{"an empty account far from its reset", 0, 280, 0, 90, measured, false},
		{"70% used, 0.2%/min running: 20 points last 56 minutes", 70, 120, 0.2, 90, measured, false},
		{"80% used, 0.2%/min running: 10 points last 28 minutes", 80, 120, 0.2, 90, measured, true},
		{"the same with the line at the wall", 80, 120, 0.2, 100, measured, false},
		{"85% used and the line comes before a reset 10 minutes away", 85, 10, 0.5, 90, measured, true},
		{"80% used and the reset comes first: the window starts again", 80, 10, 0.3, 90, measured, false},
		{"only the starting value is known: 0.75%/min", 60, 280, 0, 90, costsAt(nil, nil, "a"), false},
		{"only the starting value is known and it runs out", 80, 280, 0.2, 90, costsAt(nil, nil, "a"), true},
	} {
		accountAt(t, home, c.used, int64(c.resets), 5, WeekS/2)
		burn := c.fillPerMin / 60
		ld := &Load{Account: "a", Burn: &burn, Costs: c.costs}
		pct := c.used
		if why, _ := ShortFit(e.Read("a"), ld, &pct, "", c.line); (why != "") != c.unfit {
			t.Errorf("%s: %q, unfit want %v", c.name, why, c.unfit)
		}
	}
	accountAt(t, home, 80, 120, 5, WeekS/2)
	burn, pct := 0.2/60, 80
	if why, _ := ShortFit(e.Read("a"), &Load{Account: "a", Burn: &burn, Starts: 10, Costs: measured}, &pct, "", 100); why == "" {
		t.Error("the starts since the reading leave 10 points for 28 minutes")
	}
}

func TestAWeekResetEarlyIsPacedFromWhenItReset(t *testing.T) {
	home := t.TempDir()
	e := testEnv(home, clock)
	// Reset early a day ago with three days left: a quarter of what remains has passed.
	writeStatus(t, home, "a", map[string]any{"collected_at": clock - 5, "windows": []any{
		map[string]any{"minutes": 300, "used_percent": 0, "resets_at": clock + 3600, "observed_at": clock - 5},
		map[string]any{"minutes": 10080, "used_percent": 30, "resets_at": clock + 3*86400, "started_at": clock - 86400, "observed_at": clock - 5}}})
	if p := e.PaceNow("a"); p == nil || p.Line != 24.5 || p.State != PaceAhead {
		t.Fatalf("pace from the early reset: %+v", p)
	}
	if h, ok := e.Headroom("a"); !ok || h < 0.0499 || h > 0.0501 {
		t.Fatalf("a quarter gone and the burst, 30%% spent: %v %v", h, ok)
	}
}
