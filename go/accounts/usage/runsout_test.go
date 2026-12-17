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
		if got := WindowOutlook(c.used, SpanOf(now+c.left, WeekS), now); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if got := WindowOutlook(60, SpanOf(now+2*3600, fiveS), now); got != OutlookOK { // 3h of 5h gone, 60%: exactly on pace
		t.Errorf("five hours on pace: %s", got)
	}
}

// A week's first hours say nothing of its pace: a burst in them stretched over the week would run it out several times.
func TestAWeekIsJudgedByItsPaceOnlyOnceADayOfItHasGone(t *testing.T) {
	const now = 1_000_000
	began := func(ago int64) Span { return SpanOf(now-ago+WeekS, WeekS) }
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
}
