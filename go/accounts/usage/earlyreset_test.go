package usage

import "testing"

// early's week was 96 used when it reset half a week early, its reset time kept, and is 80 used since; small's reading fell 3 points
// then, a correction, and lasts no less for it.
func TestAWeekThatResetEarlyGoesAtItsPaceSinceThen(t *testing.T) {
	now := int64(1_800_000_000)
	fell, reset := now-4*86400, now+2*86400
	rows := []sampleRow{
		headroomRow("early", fell-60, 0, 0, 96, reset), headroomRow("small", fell-60, 0, 0, 53, reset),
		headroomRow("early", fell, 0, 0, 0, reset-1), headroomRow("small", fell, 0, 0, 50, reset),
		headroomRow("early", now, 0, 0, 80, reset), headroomRow("small", now, 0, 0, 70, reset),
	}
	h := HeadroomKeepStale(rows, now, now-5*86400, now+WeekS, 3600, 3600, nil, nil)
	early, small := h.Accounts[0], h.Accounts[1]
	if early.WeekRunsOut == nil || *early.WeekRunsOut != now+86400 { // 20 a day, 20 left
		t.Fatalf("runs out %v", early.WeekRunsOut)
	}
	for at, want := range map[int64]float64{now + 43200: 10, now + 86400: 0, reset - 3600: 0, reset: 100} {
		if p := pointAt(t, early.Future, at); !near(p.Week, want) {
			t.Errorf("at now%+d: %v left, want %v", at-now, *p.Week, want)
		}
	}
	if r := early.Resets; len(r) != 2 || r[0] != (HeadroomReset{At: fell, Window: "7d", Unused: 4, HasUnused: true}) || r[1].At != reset {
		t.Errorf("early's resets: %+v", r)
	}
	if r := small.Resets; small.WeekRunsOut != nil || len(r) != 1 || r[0].At != reset {
		t.Errorf("small's: %+v, runs out %v", r, small.WeekRunsOut)
	}
	if p := pointAt(t, small.Future, now+86400); !near(p.Week, 30-70.0/5) {
		t.Errorf("small a day on: %v", *p.Week)
	}
	ended := HeadroomKeepStale(rows, now, now-5*86400, now+WeekS, 3600, 3600, map[string]float64{"early": float64(now + 3600)}, nil)
	if at := ended.Accounts[0].WeekRunsOut; at != nil {
		t.Errorf("it ends before it runs out: %d", *at)
	}
}

func TestTheWeekRunsOutAsItsGuessDoes(t *testing.T) {
	const now, day = int64(1_800_000_000), float64(86400)
	for _, c := range []struct {
		name  string
		last  windowPoint
		perDy float64
		in    int64 // seconds to running out, -1 never
	}{
		{"nothing left", windowPoint{Used: 100, Reset: now + 60}, 0, 0},
		{"not in use", windowPoint{Used: 99, Reset: now + WeekS}, 0, -1},
		{"lasts to its reset", windowPoint{Used: 50, Reset: now + 86400}, 50, -1},
		{"no reset known", windowPoint{Used: 50}, 25, 2 * 86400},
		{"reset a day ago", windowPoint{Used: 100, Reset: now - 86400}, 25, 3 * 86400},
	} {
		got := weekRunsOutAt(c.last, c.perDy/day, now)
		if (got == nil) != (c.in < 0) || got != nil && *got != now+c.in {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestAWeekThatResetEarlyIsJudgedFromThen(t *testing.T) {
	const now = 1_800_000_040
	reset := int64(now + 2*86400)
	early := EarlyReset{At: now - 86400, Reset: toMinute(reset)}
	if got := WindowOutlook(40, SpanOf(reset, WeekS, early), now); got != OutlookShort {
		t.Errorf("40 in a day, two to go: %s", got)
	}
	for name, e := range map[string]EarlyReset{"none": {}, "of another week": {At: early.At, Reset: toMinute(reset - WeekS)}} {
		if got := WindowOutlook(40, SpanOf(reset, WeekS, e), now); got != OutlookOK {
			t.Errorf("%s: %s", name, got)
		}
	}
	used := 40.0
	bs := []AccountBudget{{Account: "a", WeekUSD: 10, UsedPct: &used}}
	if !WeekShort(bs, map[string]Span{"a": SpanOf(reset, WeekS, early)}, now) || WeekShort(bs, map[string]Span{"a": SpanOf(reset, WeekS, EarlyReset{})}, now) {
		t.Error("the accounts together")
	}
}
