package usage

import "testing"

func TestAWindowIsShortOnlyWhenItsPaceRunsOutBeforeItsReset(t *testing.T) {
	const now = 1_000_000
	cases := []struct {
		name string
		used float64
		left int64 // seconds to the reset
		want string
	}{
		{"69% used with less than 31% of the week to go", 69, WeekS * 30 / 100, OutlookOK},
		{"half used a quarter in", 50, WeekS * 3 / 4, OutlookShort},
		{"nothing left", 100, WeekS / 2, OutlookOut},
		{"too early to tell", 20, WeekS - 600, OutlookOK},
		{"no reset known", 90, -now, OutlookOK},
		{"full but its reset passed", 100, -60, OutlookOK},
	}
	for _, c := range cases {
		if got := WindowOutlook(c.used, SpanOf(now+c.left, WeekS, EarlyReset{}), now); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if got := WindowOutlook(60, SpanOf(now+2*3600, fiveS, EarlyReset{}), now); got != OutlookOK { // 3h of 5h gone, 60%: exactly on pace
		t.Errorf("five hours on pace: %s", got)
	}
}

func TestTheWeeksTogetherAreShortByTheirBudgetsAtTheirPace(t *testing.T) {
	const now = 1_000_000
	pct := func(v float64) *float64 { return &v }
	week := func(left int64) Span { return SpanOf(now+left, WeekS, EarlyReset{}) }
	bs := []AccountBudget{{Account: "a", WeekUSD: 100, UsedPct: pct(69)}, {Account: "b", WeekUSD: 100, UsedPct: pct(60)}}
	on := map[string]Span{"a": week(WeekS * 30 / 100), "b": week(WeekS * 40 / 100)}
	if WeekShort(bs, on, now) {
		t.Fatal("both on pace")
	}
	fast := map[string]Span{"a": week(WeekS * 60 / 100), "b": week(WeekS * 40 / 100)}
	if !WeekShort(bs, fast, now) {
		t.Fatal("a at 69% with 60% of its week to go runs the two short")
	}
	if WeekShort(nil, nil, now) {
		t.Fatal("no account")
	}
}

// A week's first hours say nothing of its pace: a burst in them stretched over the week would run it out several times.
func TestAWeekIsJudgedByItsPaceOnlyOnceADayOfItHasGone(t *testing.T) {
	const now = 1_000_000
	pct := func(v float64) *float64 { return &v }
	began := func(ago int64) Span { return SpanOf(now-ago+WeekS, WeekS, EarlyReset{}) }
	young, old := began(17*360), began(86400) // 1.7 hours in, a day in
	if got := WindowOutlook(2, young, now); got != OutlookOK {
		t.Errorf("2%% 1.7 hours in: %s", got)
	}
	if got := WindowOutlook(15, old, now); got != OutlookShort {
		t.Errorf("15%% a day in: %s", got)
	}
	if got := WindowOutlook(14, old, now); got != OutlookOK {
		t.Errorf("14%% a day in: %s", got)
	}
	if got := WindowOutlook(100, young, now); got != OutlookOut {
		t.Errorf("used up 1.7 hours in: %s", got)
	}
	bs := []AccountBudget{{Account: "a", WeekUSD: 100, UsedPct: pct(2)}, {Account: "b", WeekUSD: 100, UsedPct: pct(21)}}
	if WeekShort(bs, map[string]Span{"a": young, "b": began(17 * 3600)}, now) {
		t.Error("two weeks under a day old are counted at what they used")
	}
	bs[1].UsedPct = pct(30)
	if !WeekShort(bs, map[string]Span{"a": young, "b": old}, now) {
		t.Error("30% a day in runs the two short")
	}
}

func TestAYoungWeekRunsOutOnlyWhenItAlreadyHas(t *testing.T) {
	now := int64(1_800_000_000)
	for _, c := range []struct {
		name  string
		ago   int64 // since the week began
		used  float64
		never bool
	}{
		{"a burst 1.7 hours in", 17 * 360, 40, true},
		{"used up 1.7 hours in", 17 * 360, 100, false},
		{"40% a day in", 86400, 40, false},
	} {
		reset := now - c.ago + WeekS
		rows := []sampleRow{headroomRow("a", now-c.ago-3600, 0, 0, 30, now-c.ago), headroomRow("a", now-c.ago+60, 0, 0, 0, reset), headroomRow("a", now, 0, 0, c.used, reset)}
		h := HeadroomKeepStale(rows, now, now-86400, now+WeekS, 3600, 3600, nil, nil)
		if got := h.Accounts[0].WeekRunsOut; (got == nil) != c.never {
			t.Errorf("%s: runs out %v", c.name, got)
		}
	}
	passed := now - 600 // a week used up in two days, reset since its last reading
	rows := []sampleRow{headroomRow("a", passed-WeekS+2*86400, 0, 0, 100, passed), headroomRow("a", now-1800, 0, 0, 100, passed)}
	if got := HeadroomKeepStale(rows, now, now-86400, now+WeekS, 3600, 3600, nil, nil).Accounts[0].WeekRunsOut; got != nil {
		t.Errorf("the week after a fast one, minutes old: runs out %v", got)
	}
}
