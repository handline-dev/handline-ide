package usage

import (
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/kit/timefmt"
)

// The account-choice scenarios on a fake clock: A (window edges), B (no cap), C (placement order), D (a new start:
// an account that fits first, else the longest runway).
// Each case names its group and number. now is moved by hand; nothing sleeps.

// acct is one account's reading as a scenario states it: percents and seconds from the clock to each reset.
type acct struct {
	short, week           int
	shortReset, weekReset int64 // seconds after now; 0 is 3600 and half a week
	age                   int64 // how old the reading is
}

func (a acct) status(now int64) map[string]any {
	sr, wr := a.shortReset, a.weekReset
	if sr == 0 {
		sr = 3600
	}
	if wr == 0 {
		wr = WeekS / 2
	}
	at := now - a.age
	return map[string]any{"collected_at": at, "windows": []any{
		map[string]any{"minutes": 300, "used_percent": a.short, "resets_at": now + sr, "observed_at": at},
		map[string]any{"minutes": 10080, "used_percent": a.week, "resets_at": now + wr, "observed_at": at}}}
}

// costed is a load for each of names at a dollar a point of either window, with the agents working there spending working dollars an
// hour.
func costed(working map[string]float64, names ...string) map[string]*Load {
	c := costsAt(nil, map[string]float64{"*": 1}, names...)
	out := map[string]*Load{}
	for _, n := range names {
		out[n] = &Load{Account: n, Costs: c, USDPerH: working[n]}
	}
	return out
}

// world is a home of accounts and a clock the Env reads.
type world struct {
	t    *testing.T
	home string
	now  int64
	env  *Env
}

func newWorld(t *testing.T, accts map[string]acct) *world {
	t.Helper()
	w := &world{t: t, home: t.TempDir(), now: clock}
	w.env = testEnv(w.home, 0)
	w.env.Now = func() float64 { return float64(w.now) }
	for n, a := range accts {
		writeStatus(t, w.home, n, a.status(w.now))
	}
	return w
}

// pick is Pick over names with these loads; an account missing from loads has none mid-turn.
func (w *world) pick(names []string, loads map[string]*Load, agent string) (string, map[string]string) {
	w.t.Helper()
	all := map[string]*Load{}
	for _, n := range names {
		if l, ok := loads[n]; ok {
			all[n] = l
		} else {
			all[n] = &Load{Account: n}
		}
	}
	picked, reasons, err := w.env.Pick(openDB(w.t), PickOpts{Candidates: names, Load: all, Agent: agent})
	if err != nil {
		w.t.Fatal(err)
	}
	why := map[string]string{}
	for _, r := range reasons {
		why[r.Account] = r.Why
	}
	return picked, why
}

func TestScenarioAWindowEdges(t *testing.T) {
	t.Run("A1 5h at W-1 and one agent costs more than its last point: it does not fit, beta takes it", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"alpha": {short: WallPct - 1}, "beta": {short: 10}})
		costly := costsAt([]float64{0.01}, map[string]float64{"*": 0.1}, "alpha", "beta") // 1 point lasts 100 s
		loads := map[string]*Load{"alpha": {Account: "alpha", Costs: costly}, "beta": {Account: "beta", Costs: costly}}
		picked, why := w.pick([]string{"alpha", "beta"}, loads, "")
		if picked != "beta" || why["alpha"] == "" {
			t.Fatalf("picked %q, alpha: %q", picked, why["alpha"])
		}
	})
	t.Run("A2 5h at W is never picked, cap free", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"alpha": {short: WallPct}})
		picked, why := w.pick([]string{"alpha"}, nil, "")
		if picked != "" || why["alpha"] != "5h usage 100% >= 100%" {
			t.Fatalf("picked %q, alpha: %q", picked, why["alpha"])
		}
	})
	t.Run("A3 5h at W resetting in 60 s: refused at +59 s, picked at +61 s", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"alpha": {short: WallPct, shortReset: 60}})
		w.now += 59
		if picked, why := w.pick([]string{"alpha"}, nil, ""); picked != "" {
			t.Fatalf("+59 s: picked %q (%q)", picked, why["alpha"])
		}
		w.now += 2
		if picked, why := w.pick([]string{"alpha"}, nil, ""); picked != "alpha" {
			t.Fatalf("+61 s: picked %q (%q)", picked, why["alpha"])
		}
	})
	t.Run("A3b 5h rolled over with the week at W: refused on the week, not as unknown", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"alpha": {short: 50, shortReset: 60, week: WallPct}})
		w.now += 61
		want := "7d usage 100% >= 100% - resets " + timefmt.Stamp(clock+WeekS/2, timefmt.Short)
		if picked, why := w.pick([]string{"alpha"}, nil, ""); picked != "" || why["alpha"] != want {
			t.Fatalf("picked %q, alpha: %q", picked, why["alpha"])
		}
	})
	t.Run("A3c a fresh lost 5h past its reset stays fail-closed", func(t *testing.T) {
		w := newWorld(t, nil)
		writeStatus(t, w.home, "alpha", map[string]any{"collected_at": w.now, "windows": []any{
			map[string]any{"minutes": 300, "used_percent": 40, "resets_at": w.now - 1, "observed_at": w.now, "lost": true},
			map[string]any{"minutes": 10080, "used_percent": 10, "resets_at": w.now + WeekS/2, "observed_at": w.now}}})
		if picked, why := w.pick([]string{"alpha"}, nil, ""); picked != "" {
			t.Fatalf("picked %q (%q)", picked, why["alpha"])
		}
	})
	t.Run("A4 week at W, 5h at 0: refused on the week, naming its reset", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"alpha": {week: WallPct}})
		picked, why := w.pick([]string{"alpha"}, nil, "")
		want := "7d usage 100% >= 100% - resets " + timefmt.Stamp(w.now+WeekS/2, timefmt.Short)
		if picked != "" || why["alpha"] != want {
			t.Fatalf("picked %q, alpha: %q, want %q", picked, why["alpha"], want)
		}
	})
	t.Run("A5 a subscription ending before the week resets ends the week; once passed, no gap", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"alpha": {week: 40, weekReset: 2 * 86400}})
		st := w.env.Read("alpha")
		st.SubEnd = float64(w.now + 3600)
		if left, ok := WeekEndsIn(st, float64(w.now)); !ok || left != 3600 {
			t.Fatalf("WeekEndsIn = %v %v, want the end in 3600 s", left, ok)
		}
		ld := costed(nil, "alpha")["alpha"]
		if g, ok := weekGap(st, ld); !ok || g != 60 {
			t.Fatalf("gap = %v %v, want 60 points at a dollar over 1 h", g, ok)
		}
		st.SubEnd = float64(w.now) // the end is this second
		if g, ok := weekGap(st, ld); ok {
			t.Fatalf("gap = %v, want none once the end has come", g)
		}
	})
	t.Run("A6 a reading older than its trust window is unknown, not empty", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"alpha": {short: 10, week: 10, age: StaleAfterS + 1}, "beta": {short: 60, week: 60}})
		st := w.env.Read("alpha")
		if !st.Stale() {
			t.Fatal("not stale")
		}
		if _, ok := weekGap(st, costed(nil, "alpha")["alpha"]); ok {
			t.Fatal("a stale week has a gap")
		}
		// Admitted only as the account nobody has run on lately (the idle floor), with no gap; beta, read, wins.
		picked, why := w.pick([]string{"alpha", "beta"}, costed(nil, "alpha", "beta"), "")
		if picked != "beta" || !strings.HasSuffix(why["alpha"], "- stale but idle") {
			t.Fatalf("picked %q, alpha: %q", picked, why["alpha"])
		}
	})
	t.Run("A10 a logged-out account is not a candidate", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"alpha": {short: 10}, "beta": {}})
		w.env.LoginState = func(a string) (bool, bool) { return a != "beta", true }
		picked, why := w.pick(nil, nil, "")
		if _, listed := why["beta"]; picked != "alpha" || listed {
			t.Fatalf("picked %q, reasons %v", picked, why)
		}
	})
	t.Run("A11 paused: the exact text; a month cycle ends at the start of the day after its end day", func(t *testing.T) {
		was := time.Local
		time.Local = time.UTC
		t.Cleanup(func() { time.Local = was })
		w := newWorld(t, map[string]acct{"alpha": {short: 10}})
		writeConfig(t, w.home, map[string]any{"paused_alpha": true})
		if got := w.env.NotFor("alpha", "claude"); got != "paused - not picked; resume it in the app's settings for alpha" {
			t.Fatalf("paused: %q", got)
		}
		day := time.Unix(clock, 0).UTC().Format("2006-01-02")
		writeConfig(t, w.home, map[string]any{"month_cycle_alpha": true, "sub_end_alpha": day})
		end, _ := DayEnd(day)
		w.now = end.Unix() - 1
		if got := w.env.NotFor("alpha", "claude"); got != "" {
			t.Fatalf("one second before the end: %q", got)
		}
		w.now = end.Unix()
		want := "subscription ended " + day + " (month cycle) - not picked; after resubscribing, set the new end day in the app's settings for alpha"
		if got := w.env.NotFor("alpha", "claude"); got != want {
			t.Fatalf("at the end: %q", got)
		}
	})
}

func TestScenarioBNoCap(t *testing.T) {
	w := newWorld(t, map[string]acct{"alpha": {short: 10}})
	if got := Unfit(w.env.Read("alpha")); got != "" {
		t.Fatalf("%q", got)
	}
	if picked, why := w.pick([]string{"alpha"}, map[string]*Load{"alpha": {Account: "alpha", Active: 9}}, ""); picked != "alpha" {
		t.Fatalf("nine agents on it kept a start off: %v", why)
	}
}

func TestScenarioCOrder(t *testing.T) {
	// Week points left per hour left: (100 - week) / (weekReset / 3600).
	t.Run("C1 the larger week gap first", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"slow": {week: 90, weekReset: 10 * 3600}, "fast": {week: 50, weekReset: 10 * 3600}})
		names := []string{"slow", "fast"}
		picked, why := w.pick(names, costed(nil, names...), "")
		if picked != "fast" || !strings.Contains(why["fast"], "week gap 5.0 pt/h") { // 5 points an hour against 1
			t.Fatalf("picked %q %v", picked, why)
		}
	})
	t.Run("C9 the plan's size does not decide: a Pro with more of its week left beats a Max, and the Max with more beats the Pro", func(t *testing.T) {
		c := costsAt(nil, map[string]float64{"pro": 1, "max": 0.2}, "pro", "max") // a point of the Max's week is worth five of the Pro's dollars
		loads := map[string]*Load{"pro": {Account: "pro", Costs: c}, "max": {Account: "max", Costs: c}}
		for week, want := range map[[2]int]string{{40, 50}: "pro", {50, 40}: "max"} { // pro's week %, max's week %
			w := newWorld(t, map[string]acct{"pro": {week: week[0], weekReset: 10 * 3600}, "max": {week: week[1], weekReset: 10 * 3600}})
			if picked, why := w.pick([]string{"pro", "max"}, loads, ""); picked != want {
				t.Fatalf("weeks %v: picked %q, want %q: %v", week, picked, want, why)
			}
		}
	})
	t.Run("C2 a gap the agents working there already cover: the next start goes elsewhere", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"a": {week: 50, weekReset: 10 * 3600}, "b": {week: 70, weekReset: 10 * 3600}})
		names := []string{"a", "b"}
		if picked, why := w.pick(names, costed(map[string]float64{"a": 6}, names...), ""); picked != "b" { // -1 point an hour against 3
			t.Fatalf("picked %q %v", picked, why)
		}
	})
	t.Run("C3 no positive gap: the longest runway, then the name", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"a": {short: 60, week: 50}, "b": {short: 20, week: 50}, "c": {short: 20, week: 50}})
		names := []string{"a", "b", "c"}
		picked, why := w.pick(names, costed(map[string]float64{"a": 20, "b": 20, "c": 20}, names...), "")
		if picked != "b" || !strings.HasSuffix(why["b"], "no week gap left, so the longest runway <- picked") {
			t.Fatalf("picked %q %v", picked, why)
		}
	})
	t.Run("C4 an account with no week factor ranks after one with, whatever their gaps", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"bare": {week: 10, weekReset: 3600}, "known": {week: 90}})
		names := []string{"bare", "known"}
		loads := costed(map[string]float64{"known": 100}, "known")
		picked, why := w.pick(names, loads, "")
		if picked != "known" || !strings.Contains(why["bare"], "week gap unknown") {
			t.Fatalf("picked %q %v", picked, why)
		}
	})
	t.Run("C8 another vendor's empty account is never used", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"alpha": {short: 60}})
		if got := w.env.NotFor("alpha", "codex"); got != "a claude account, not codex" {
			t.Fatalf("NotFor = %q", got)
		}
		if picked, why, _ := w.env.Pick(openDB(t), PickOpts{Candidates: []string{"alpha"}, Vendor: "codex"}); picked != "" {
			t.Fatalf("picked %q %v", picked, why)
		}
	})
}

// E6: a tick on the very second an account's 5h window resets has one answer, the same in two runs; the second before, the wall holds.
func TestScenarioE6ATickOnTheResetSecondHasOneAnswer(t *testing.T) {
	run := func(offset int64) (string, map[string]string) {
		w := newWorld(t, map[string]acct{"beta": {short: 10}})
		reset := w.now
		w.now += offset
		writeStatus(t, w.home, "alpha", map[string]any{"collected_at": reset - 60, "windows": []any{
			map[string]any{"minutes": 300, "used_percent": 100, "resets_at": reset, "observed_at": reset - 60},
			map[string]any{"minutes": 10080, "used_percent": 10, "resets_at": reset + WeekS/2, "observed_at": reset - 60}}})
		return w.pick([]string{"alpha", "beta"}, nil, "")
	}
	for _, offset := range []int64{-1, 0, 1} {
		a, whyA := run(offset)
		b, whyB := run(offset)
		if a != b || whyA["alpha"] != whyB["alpha"] {
			t.Fatalf("%+d s: %q (%q) then %q (%q)", offset, a, whyA["alpha"], b, whyB["alpha"])
		}
		if offset == -1 && a != "beta" {
			t.Fatalf("the second before the reset took alpha at its wall: %q", a)
		}
	}
}

// A new start goes to an account that fits (under the move lines, its 5-hour window lasting to its reset with one more agent), the largest
// week gap first; with none, to the one with the longest runway before its line; it waits only when every account is at a wall.
func TestScenarioDNewStart(t *testing.T) {
	t.Run("D1 one that fits goes first, though another's week is more urgent", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"urgent": {short: 90, week: 60, weekReset: 3600}, "calm": {short: 10, week: 10}})
		picked, why := w.pick([]string{"urgent", "calm"}, nil, "")
		if picked != "calm" || !strings.Contains(why["urgent"], "at or past 90%, where agents move off") {
			t.Fatalf("picked %q %v", picked, why)
		}
	})
	t.Run("D2 none fits: the longest runway before a line, the 5-hour window's or the week's", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"five": {short: 95, week: 10}, "week": {short: 10, week: 99}, "near": {short: 80, week: 50, shortReset: 4 * 3600}})
		names := []string{"five", "week", "near"}
		picked, why := w.pick(names, costed(nil, names...), "")
		if picked != "near" || !strings.Contains(why["near"], "runway ~13m, 20% left under its wall - no account fits, so the longest runway <- picked") {
			t.Fatalf("picked %q %v", picked, why)
		}
	})
	t.Run("D2b every one past a line: the most room under its wall", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"a": {short: 99, week: 10}, "b": {short: 91, week: 10}})
		names := []string{"a", "b"}
		picked, why := w.pick(names, costed(nil, names...), "")
		if picked != "b" || !strings.Contains(why["b"], "9% left under its wall - no account fits, so the longest runway <- picked") {
			t.Fatalf("picked %q %v", picked, why)
		}
	})
	t.Run("D3 the same runway and room: by name", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"b": {short: 95}, "a": {short: 95}})
		if picked, why := w.pick([]string{"b", "a"}, nil, ""); picked != "a" {
			t.Fatalf("picked %q %v", picked, why)
		}
	})
	t.Run("D4 every account at a wall: nothing", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"a": {short: WallPct}, "b": {week: WallPct}})
		if picked, why := w.pick([]string{"a", "b"}, nil, ""); picked != "" {
			t.Fatalf("picked %q %v", picked, why)
		}
	})
	t.Run("D6 none fits but one was never run: the never-run one, which has its whole window", func(t *testing.T) {
		w := newWorld(t, map[string]acct{"full": {short: 95, week: 10}})
		names := []string{"full", "fresh"}
		picked, _, err := w.env.Pick(openDB(t), PickOpts{Candidates: names, Load: map[string]*Load{}, Bootstrap: true})
		if err != nil || picked != "fresh" {
			t.Fatalf("picked %q (%v)", picked, err)
		}
	})
	t.Run("D5 the lines: the 5-hour window's at states.MoveBeforePct, the week's at 98, at its limit under the fast policy", func(t *testing.T) {
		for _, c := range []struct {
			name, policy string
			short, week  int
			over         bool
		}{
			{"5h one under", "", 89, 10, false},
			{"5h at it", "", 90, 10, true},
			{"week one under", "", 10, 97, false},
			{"week at 98", "", 10, 98, true},
			{"fast: week at 99", config.PolicyFast, 10, 99, false},
			{"fast: 5h at it", config.PolicyFast, 90, 10, true},
		} {
			w := newWorld(t, map[string]acct{"a": {short: c.short, week: c.week}})
			if c.policy != "" {
				w.env.Config = func() Config { return Config{config.UsagePolicy.Name: c.policy} }
			}
			if _, why := w.pick([]string{"a"}, nil, ""); strings.Contains(why["a"], "where agents move off") != c.over {
				t.Errorf("%s: %q", c.name, why["a"])
			}
		}
	})
}
