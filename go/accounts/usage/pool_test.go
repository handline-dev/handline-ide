package usage

import (
	"encoding/json"
	"math"
	"testing"
)

const poolNow = int64(1_800_000_000)

// usedRows are a's readings every 12 hours of the last 3 days: used now, rising perDay points a day to it, its week reset at reset.
func usedRows(a string, used, perDay float64, reset int64) []sampleRow {
	var rows []sampleRow
	for i := int64(6); i >= 0; i-- {
		rows = append(rows, ultraRow(a, poolNow-i*43200, used-perDay*float64(i)/2, reset))
	}
	return rows
}

func atDay(d float64) int64 { return poolNow + int64(d*86400) }

func isAt(got *int64, want int64) bool { return got != nil && *got-want <= 1 && want-*got <= 1 }

// Two accounts of $100 a week: busy used $20 a day and idle nothing, so the pool goes at $20 a day. idle resets first, in 2 days, so it is
// spent first: 100 left, 40 of it used by then. busy, 70 used, waits its turn at 30 left until its own reset a day later, as idle's new
// week is after it: 20 of it go, 10 stay. Then idle's new week lasts past the week ahead's end.
func TestTheAccountWhoseWeekResetsFirstIsSpentFirstAtThePaceOfAll(t *testing.T) {
	rows := append(usedRows("busy", 70, 20, atDay(3)), usedRows("idle", 0, 0, atDay(2))...)
	w := WeekWeights{"busy": 100, "idle": 100}
	p := poolFrom(rows, nil, nil, w)
	if math.Abs(p.PerDay-20) > 1e-9 || p.RunsOut != nil {
		t.Fatalf("$%v a day, runs out %v", p.PerDay, p.RunsOut)
	}
	idle, busy := p.Weeks["idle"], p.Weeks["busy"]
	if f := idle.Forecast; f == nil || f.At != atDay(2) || !near(&f.Unused, 60) {
		t.Errorf("idle: %+v", f)
	}
	if f := busy.Forecast; f == nil || f.At != atDay(3) || !near(&f.Unused, 10) {
		t.Errorf("busy: %+v", f)
	}
	for day, want := range map[float64][2]float64{1: {80, 30}, 2: {100, 30}, 2.5: {100, 20}, 3: {100, 100}, 4: {80, 100}} {
		if i, b := idle.left(atDay(day)), busy.left(atDay(day)); !near(i, want[0]) || !near(b, want[1]) {
			t.Errorf("day %v: idle %v busy %v, want %v", day, *i, *b, want)
		}
	}
}

// What can be spent is the money left and what each reset refills: $10 of small's $50 week, then $60 of big's $200 at $40 a day run out
// in 1.75 days; small is whole again on day 3 and lasts 1.25 more.
func TestThePoolRunsOutWhenTheMoneyLeftAndTheRefillsAreSpent(t *testing.T) {
	rows := append(usedRows("small", 80, 0, atDay(3)), usedRows("big", 70, 20, atDay(5))...)
	w := WeekWeights{"small": 50, "big": 200}
	p := poolFrom(rows, nil, nil, w)
	if !isAt(p.RunsOut, atDay(1.75)) || !isAt(p.Weeks["small"].RunsOut, atDay(0.25)) || !isAt(p.Weeks["big"].RunsOut, atDay(1.75)) {
		t.Fatalf("runs out %v, small %v, big %v", p.RunsOut, p.Weeks["small"].RunsOut, p.Weeks["big"].RunsOut)
	}
	if l := p.Weeks["small"].left(atDay(4)); math.Abs(*l-20) > 0.01 {
		t.Errorf("small a day after its reset: %v", *l)
	}
	if l := p.Weeks["small"].left(atDay(4.5)); *l != 0 {
		t.Errorf("small spent again: %v", *l)
	}
	// A dry spell of minutes shows: the line has a point where it reaches 0 and one where it is about to rise.
	refill := atDay(1.75) + 600
	short := append(usedRows("small", 80, 0, refill), usedRows("big", 70, 20, atDay(5))...)
	p = poolFrom(short, nil, nil, w)
	var first *OutlookPoint
	at := map[int64]float64{}
	for _, g := range p.Guess(poolNow, w) {
		if at[g.At] = *g.Left; first == nil && *g.Left <= 0 {
			first = &g
		}
	}
	if p.RunsOut == nil || first == nil || first.At != *p.RunsOut {
		t.Fatalf("the line reaches 0 at %v, the pool runs out %v", first, p.RunsOut)
	}
	if before, has := at[refill-1]; !has || before != 0 || !near(leftOf(at[refill]), 20) {
		t.Errorf("around small's reset: %v, then %v", before, at[refill])
	}
}

// Use from before the last 3 days is not in the pace; readings that go back less than a day count as a day's.
func TestThePaceIsTheLastThreeDays(t *testing.T) {
	reset := atDay(1)
	old := append([]sampleRow{ultraRow("a", atDay(-4), 0, reset), ultraRow("a", atDay(-3.5), 60, reset)}, usedRows("a", 69, 3, reset)...)
	if p := poolFrom(old, nil, nil, WeekWeights{"a": 100}); math.Abs(p.PerDay-3) > 1e-9 {
		t.Errorf("$%v a day, want 3", p.PerDay)
	}
	young := []sampleRow{ultraRow("a", poolNow-3600, 0, reset), ultraRow("a", poolNow, 10, reset)}
	if p := poolFrom(young, nil, nil, WeekWeights{"a": 100}); math.Abs(p.PerDay-10) > 1e-9 {
		t.Errorf("an hour's readings: $%v a day, want 10", p.PerDay)
	}
	joined := append(old, ultraRow("b", poolNow-3600, 0, reset), ultraRow("b", poolNow, 12, reset))
	if p := poolFrom(joined, nil, nil, WeekWeights{"a": 100, "b": 100}); math.Abs(p.PerDay-7) > 1e-9 {
		t.Errorf("a late join contributes $12 over the existing three-day span: $%v a day, want 7", p.PerDay)
	}
	if p := poolFrom(joined, nil, nil, WeekWeights{"b": 100}); math.Abs(p.PerDay-12) > 1e-9 {
		t.Errorf("an unweighted account does not set the pool's span: $%v a day, want 12", p.PerDay)
	}
}

// A reading that falls a few points within its week is a correction, not a new week; one that falls at the reset is.
func TestACorrectionIsNotUse(t *testing.T) {
	reset := atDay(1)
	fell := []sampleRow{ultraRow("a", atDay(-2.9), 57, reset), ultraRow("a", atDay(-2), 56, reset), ultraRow("a", poolNow, 56, reset)}
	if p := poolFrom(fell, nil, nil, WeekWeights{"a": 100}); p.PerDay != 0 || p.RunsOut != nil {
		t.Errorf("a correction: $%v a day, runs out %v", p.PerDay, p.RunsOut)
	}
	anew := []sampleRow{ultraRow("a", atDay(-3), 90, atDay(-1)), ultraRow("a", atDay(-1.1), 99, atDay(-1)), ultraRow("a", poolNow, 6, atDay(6))}
	if p := poolFrom(anew, nil, nil, WeekWeights{"a": 100}); math.Abs(p.PerDay-5) > 1e-9 {
		t.Errorf("9 points, then 6 of the new week: $%v a day, want 5", p.PerDay)
	}
}

// out cannot be used and ending stops in a day: neither has a forecast, and the pool runs out with ending though out was never spent.
// free has no budget beside them: it keeps its reading and holds nothing up.
func TestAnAccountThatCannotBeUsedIsNotSpent(t *testing.T) {
	rows := append(usedRows("ending", 40, 10, atDay(2)), usedRows("out", 0, 0, atDay(1.5))...)
	rows = append(rows, usedRows("free", 30, 0, atDay(1))...)
	w := WeekWeights{"ending": 100, "out": 100}
	p := poolFrom(rows, map[string]float64{"ending": float64(atDay(1))}, map[string]float64{"out": float64(poolNow)}, w)
	if !isAt(p.RunsOut, atDay(1)) {
		t.Fatalf("runs out %v", p.RunsOut)
	}
	for a, week := range p.Weeks {
		if week.Forecast != nil || week.RunsOut != nil {
			t.Errorf("%s: forecast %+v, runs out %v", a, week.Forecast, week.RunsOut)
		}
	}
	if e, o, f := p.Weeks["ending"].left(atDay(0.5)), p.Weeks["out"].left(atDay(3)), p.Weeks["free"].left(atDay(0.5)); !near(e, 55) || !near(o, 0) || !near(f, 70) {
		t.Errorf("ending %v, out %v, free %v", *e, *o, *f)
	}
	last := usedRows("a", 10, 0, atDay(2))
	last[len(last)-1]["logged_out"] = json.Number("1")
	if p := poolFrom(last, nil, nil, nil); !isAt(p.RunsOut, poolNow) {
		t.Errorf("its last reading says it is logged out: %v", p.RunsOut)
	}
	if p := poolFrom(nil, nil, nil, nil); p.RunsOut != nil || len(p.Guess(poolNow, nil)) != 0 {
		t.Errorf("no account: %+v", p)
	}
	if p := poolFrom(usedRows("a", 100, 0, atDay(2)), nil, nil, nil); !isAt(p.RunsOut, poolNow) || *p.Guess(poolNow, nil)[0].Left != 0 || p.Guess(poolNow, nil)[0].At != poolNow+1 || !isAt(p.Weeks["a"].RunsOut, poolNow) {
		t.Errorf("nothing left now: %+v", p)
	}
}

// A week's word follows the same guess: short when the accounts run it out before its reset.
func TestAWeekIsShortWhenThePoolRunsItOut(t *testing.T) {
	later, reset := atDay(1), atDay(2)
	for _, c := range []struct {
		name  string
		week  PoolWeek
		used  float64
		reset int64
		want  string
	}{
		{"lasts", PoolWeek{}, 60, reset, OutlookOK},
		{"runs out", PoolWeek{RunsOut: &later}, 60, reset, OutlookShort},
		{"nothing left", PoolWeek{RunsOut: &later}, 100, reset, OutlookOut},
		{"its reset passed", PoolWeek{RunsOut: &later}, 100, poolNow - 60, OutlookOK},
	} {
		if got := c.week.WeekOutlook(c.used, c.reset, poolNow); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
}
