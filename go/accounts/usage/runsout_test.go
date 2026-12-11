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
