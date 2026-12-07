package usage

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"
)

func headroomRow(a string, ts int64, five float64, fiveReset int64, week float64, weekReset int64) sampleRow {
	w := func(m int, pct float64, resets int64) map[string]any {
		return map[string]any{"minutes": m, "used_percent": pct, "resets_at": resets, "observed_at": ts, "carried": false, "lost": false}
	}
	b, _ := json.Marshal([]any{w(300, five, fiveReset), w(10080, week, weekReset)})
	return sampleRow{"account": a, "ts": json.Number(itoa(int(ts))), "windows": string(b)}
}

func pointAt(t *testing.T, ps []HeadroomPoint, at int64) HeadroomPoint {
	t.Helper()
	for _, p := range ps {
		if p.At == at {
			return p
		}
	}
	t.Fatalf("no point at %d", at)
	return HeadroomPoint{}
}

func near(got *float64, want float64) bool { return got != nil && math.Abs(*got-want) < 1e-9 }

// a uses its 5h window 10 points an hour and resets in 2 hours, its week unused: ahead the 5h line falls, jumps back to 100 at each reset
// 5 hours apart and falls again. b's last reading is 3 hours old: the past has no figure for it now, and ahead it keeps that reading. c
// ends in an hour: nothing left after it.
func TestTheFiveHourGuessIsASawThatResetsEveryFiveHours(t *testing.T) {
	now := int64(1_800_000_000)
	reset, week := now+2*3600, now+2*86400
	var rows []sampleRow
	for i := int64(0); i <= 6; i++ {
		ts := now - 3*3600 + i*1800
		rows = append(rows, headroomRow("a", ts, float64(i)*5, reset, 0, week), headroomRow("c", ts, 50, reset, 0, week))
	}
	rows = append(rows, headroomRow("b", now-3*3600, 10, reset, 0, week))
	h := HeadroomKeepStale(rows, now, now-3*3600, now+12*3600, 1800, 1800, map[string]float64{"c": float64(now + 3600)}, nil)
	if len(h.Accounts) != 3 || h.Accounts[0].Account != "a" || len(h.Past) != 7 || len(h.Future) != 24 {
		t.Fatalf("%d accounts, %d past, %d future", len(h.Accounts), len(h.Past), len(h.Future))
	}
	a, b, c := h.Accounts[0], h.Accounts[1], h.Accounts[2]
	for at, want := range map[int64]float64{now: 70, now + 3600: 60, reset: 100, reset + 3600: 90, reset + 4*3600: 60, reset + 5*3600: 100} {
		p := pointAt(t, append(a.Past, a.Future...), at)
		if !near(p.Five, want) || !near(p.Week, 100) {
			t.Errorf("a at now%+ds: five %v week %v, want %v 100", at-now, p.Five, p.Week, want)
		}
	}
	if p := pointAt(t, b.Past, now-3*3600+3600); !near(p.Five, 90) {
		t.Errorf("b an hour after its reading: %v", p.Five)
	}
	if p := pointAt(t, b.Past, now); p.Five != nil {
		t.Errorf("b's reading is too old to say what it holds now: %v", *p.Five)
	}
	if p := pointAt(t, b.Future, now+1800); !near(p.Five, 90) {
		t.Errorf("b is stale and does not keep its reading: %v", p.Five)
	}
	if p := pointAt(t, c.Future, now+3600); !near(p.Five, 0) || !near(p.Week, 0) {
		t.Errorf("c after its end: %v %v", p.Five, p.Week)
	}
	// now+30m: a 65, b 90 (its reading kept), c 50 (pace 0).
	if p := h.Future[0]; p.At != now+1800 || !near(p.Left, (65+90+50)/3.0) {
		t.Errorf("combined ahead: %d %v", p.At-now, *p.Left)
	}
	if p := h.Past[len(h.Past)-1]; p.At != now || !near(p.Left, (70+50)/2.0) {
		t.Errorf("combined now: %v", p.Left)
	}
	var fives []int64
	for _, r := range a.Resets {
		if r.Window == "5h" {
			fives = append(fives, r.At-reset)
		}
	}
	if len(fives) != 3 || fives[0] != 0 || fives[1] != 5*3600 || fives[2] != 10*3600 {
		t.Errorf("a's 5h resets ahead, from its reset: %v", fives)
	}
	if len(c.Resets) != 0 {
		t.Errorf("c ends before its reset: %+v", c.Resets)
	}
}

// A window that reset between two readings counts what the new one shows as used; the same reset read by several samples, one a second
// apart, is one reset. A busy window more than a day back does not set the 5h pace.
func TestThePaceCountsANewWindowFromNothingAndAResetIsListedOnce(t *testing.T) {
	now := int64(1_800_000_000)
	old, cur, week := now-5400, now-5400+5*3600, now+86400
	rows := []sampleRow{
		headroomRow("a", now-30*3600, 0, now-26*3600, 10, week),
		headroomRow("a", now-27*3600, 90, now-26*3600, 10, week),
		headroomRow("a", now-150*60, 30, old+1, 10, week),
		headroomRow("a", now-2*3600, 40, old, 10, week),
		headroomRow("a", now-3600, 5, cur, 10, week+1),
		headroomRow("a", now, 15, cur-1, 10, week),
	}
	h := HeadroomKeepStale(rows, now, now-2*3600, now+3600, 3600, 3600, nil, nil)
	a := h.Accounts[0]
	// 10, 5 then 10 points over 2.5 hours: in an hour the 5h window has 85 - 10 left.
	if p := pointAt(t, a.Future, now+3600); !near(p.Five, 75) {
		t.Errorf("five ahead: %v", *p.Five)
	}
	if len(a.Resets) != 1 || a.Resets[0].At != old || a.Resets[0].Window != "5h" {
		t.Errorf("resets: %+v", a.Resets)
	}
}

// steady used 10 of its week in the first two and a half days and burst 30 more in the last one, half way through it. At the pace of the
// last day it would hit the wall; at its pace since the week began it ends with about 20 unused, which the replay of past weeks favours.
func TestABurstDayDoesNotSwingTheGuess(t *testing.T) {
	now := int64(1_800_000_000)
	reset := now + WeekS/2
	var rows []sampleRow
	for i := int64(0); i <= 24; i++ {
		ts := now - 86400 + i*3600
		rows = append(rows, headroomRow("burst", ts, 0, now+2*3600, 10+float64(i)*1.25, reset))
	}
	a := HeadroomKeepStale(rows, now, now-3600, reset+3600, 3600, 3600, nil, nil).Accounts[0]
	if f := a.Forecast; f == nil || f.At != reset || !near(&f.Unused, 20) {
		t.Fatalf("forecast %+v", f)
	}
	if p := pointAt(t, a.Future, now+8*3600); !near(p.Week, 60-40.0/(WeekS/2)*8*3600) {
		t.Errorf("eight hours on at 40 points a half week: %v", *p.Week)
	}
}

// quiet used 10 of its week in six days: a day before its reset it is guessed to leave about 88 unused.
func TestAWeekThatEndsUnusedReportsItsShare(t *testing.T) {
	now := int64(1_800_000_000)
	reset := now + 86400
	rows := []sampleRow{headroomRow("quiet", now-3600, 0, 0, 9.9, reset), headroomRow("quiet", now, 0, 0, 10, reset)}
	f := HeadroomKeepStale(rows, now, now-3600, now+3600, 3600, 3600, nil, nil).Accounts[0].Forecast
	if f == nil || !near(&f.Unused, 100-10-10.0/(6*86400)*86400) {
		t.Fatalf("forecast %+v", f)
	}
	if f := HeadroomKeepStale(rows, now, now-3600, now+3600, 3600, 3600, map[string]float64{"quiet": float64(now + 3600)}, nil).Accounts[0].Forecast; f != nil {
		t.Errorf("an account that ends before its reset has no forecast at it: %+v", f)
	}
}

// A reset that passed since the last reading gives the next one, a whole week at pace; a reading hours old gives none.
func TestTheForecastIsAtTheNextResetAndNeedsAFreshReading(t *testing.T) {
	now := int64(1_800_000_000)
	passed := now - 600
	rows := []sampleRow{headroomRow("p", now-3600, 0, 0, 89, passed), headroomRow("p", now-1800, 0, 0, 90, passed)}
	f := HeadroomKeepStale(rows, now, now-3600, now+3600, 3600, 3600, nil, nil).Accounts[0].Forecast
	pace := 90.0 / float64(now-1800-(passed-WeekS))
	if f == nil || f.At != passed+WeekS || !near(&f.Unused, 100-min(100, pace*WeekS)) {
		t.Fatalf("forecast %+v", f)
	}
	stale := []sampleRow{headroomRow("s", now-5*3600, 0, 0, 30, now+86400)}
	if f := HeadroomKeepStale(stale, now, now-3600, now+3600, 3600, 3600, nil, nil).Accounts[0].Forecast; f != nil {
		t.Errorf("a reading five hours old has no forecast: %+v", f)
	}
}

// ultraRow is a reading of an account with no 5-hour limit: its 5-hour window carries no figure.
func ultraRow(a string, ts int64, week float64, weekReset int64) sampleRow {
	return sampleRow{"account": a, "ts": json.Number(itoa(int(ts))), "windows": `[{"minutes": 300, "used_percent": null, "resets_at": null},` +
		`{"minutes": 10080, "used_percent": ` + strconv.FormatFloat(week, 'f', -1, 64) + `, "resets_at": ` + itoa(int(weekReset)) + `}]`}
}

// An account with no 5-hour window has its week and its forecast, and no 5-hour figure anywhere; one with a window learns when it runs
// out at its pace over the last day, or that it lasts to its reset.
func TestTheFiveHourWindowRunsOutOrHasNoFigures(t *testing.T) {
	now := int64(1_800_000_000)
	reset := now + 3*86400
	rows := []sampleRow{ultraRow("ultra", now-3600, 4, reset), ultraRow("ultra", now, 5, reset),
		headroomRow("soon", now-2*3600, 30, now+6*3600, 10, reset), headroomRow("soon", now, 50, now+6*3600, 12, reset),
		headroomRow("lasts", now-2*3600, 30, now+3*3600, 10, reset), headroomRow("lasts", now, 50, now+3*3600, 12, reset)}
	h := HeadroomKeepStale(rows, now, now-3600, now+3600, 1800, 1800, nil, nil)
	by := map[string]AccountHeadroom{}
	for _, a := range h.Accounts {
		by[a.Account] = a
	}
	u := by["ultra"]
	if u.HasFive || u.FiveRunsOut != nil || u.Forecast == nil || len(u.Past) == 0 || len(u.Future) == 0 {
		t.Fatalf("ultra: %+v", u)
	}
	for _, p := range append(u.Past, u.Future...) {
		if p.Five != nil || (p.At <= now && p.At >= now-3600 && p.Week == nil) {
			t.Fatalf("ultra at %d: five %v week %v", p.At, p.Five, p.Week)
		}
	}
	for _, r := range u.Resets {
		if r.Window == "5h" {
			t.Fatalf("ultra has no 5-hour resets: %+v", u.Resets)
		}
	}
	// 20 points in two hours: the other 50 take five more.
	if s := by["soon"]; !s.HasFive || s.FiveRunsOut == nil || *s.FiveRunsOut != now+5*3600 {
		t.Errorf("soon runs out in five hours: %v", s.FiveRunsOut)
	}
	if l := by["lasts"]; l.FiveRunsOut != nil {
		t.Errorf("lasts resets first: %v", *l.FiveRunsOut)
	}
}

// A reading hours old, or one at the wall, keeps its figure until its reset instead of leaving the guess.
func TestAStaleAccountKeepsItsLastReadingUntilItsReset(t *testing.T) {
	now := int64(1_800_000_000)
	reset := now + 86400
	rows := []sampleRow{headroomRow("walled", now-10*3600, 100, now-5*3600, 99, reset)}
	h := HeadroomKeepStale(rows, now, now-3600, now+2*86400, 3600, 3600, nil, nil)
	f := h.Accounts[0].Future
	if p := pointAt(t, f, now+3600); !near(p.Week, 1) {
		t.Errorf("before its reset it keeps 99 used: %v", p.Week)
	}
	if p := pointAt(t, f, reset+3600); !near(p.Week, 100) {
		t.Errorf("after its reset it starts from nothing: %v", p.Week)
	}
}

// The guess keeps its own step: an hour back is read every 15 minutes, the week ahead every 6 hours, to its end, refilling at its reset.
func TestTheGuessGoesAtItsOwnStep(t *testing.T) {
	now := int64(1_800_000_000)
	reset := now + 2*86400
	rows := []sampleRow{headroomRow("a", now-1800, 10, now+3600, 40, reset)}
	a := HeadroomKeepStale(rows, now, now-3600, now+WeekS, 900, 6*3600, nil, nil).Accounts[0]
	if len(a.Past) != 5 || len(a.Future) != 28 || a.Future[0].At != now+6*3600 || a.Future[27].At != now+WeekS {
		t.Fatalf("%d back, %d ahead, from %d to %d", len(a.Past), len(a.Future), a.Future[0].At-now, a.Future[len(a.Future)-1].At-now)
	}
	if p := pointAt(t, a.Future, reset); p.Week == nil || *p.Week < 99 {
		t.Errorf("the week refills at its reset: %v", p.Week)
	}
	// now off the back grid: the guess still starts a step past now.
	if f := HeadroomKeepStale(rows, now, now-3600-300, now+WeekS, 900, 6*3600, nil, nil).Accounts[0].Future; f[0].At != now+6*3600 {
		t.Errorf("the guess starts %ds past now", f[0].At-now)
	}
	if h := HeadroomKeepStale(rows, now, now-3600, now+WeekS, 900, 0, nil, nil); len(h.Past)+len(h.Future) != 0 {
		t.Errorf("a step of 0 draws nothing: %d points", len(h.Past)+len(h.Future))
	}
}

func TestAWeeklyResetCarriesWhatTheWeekLeftUnused(t *testing.T) {
	now := int64(1_800_000_000)
	reset1, reset2 := now-2*86400, now+5*86400
	rows := []sampleRow{
		headroomRow("a", now-4*86400, 5, now-4*86400+3600, 30, reset1),
		headroomRow("a", reset1-600, 5, reset1+3600, 62, reset1), // the last sample of the week that ended: 38 points unused
		headroomRow("a", now-3600, 5, now+3600, 10, reset2),
	}
	h := HeadroomKeepStale(rows, now, now-3*86400, now, 3600, 3600, nil, nil)
	var weekly []HeadroomReset
	for _, r := range h.Accounts[0].Resets {
		if r.Window == "7d" {
			weekly = append(weekly, r)
		}
	}
	if len(weekly) != 1 || weekly[0].At != reset1 || !weekly[0].HasUnused || weekly[0].Unused != 38 {
		t.Fatalf("the week that ended left 38 points: %+v", weekly)
	}
	for _, r := range h.Accounts[0].Resets {
		if r.Window == "5h" && r.HasUnused {
			t.Errorf("a 5h reset has no unused figure: %+v", r)
		}
	}
}

// by_account gives an account that could not be used nothing left then, and ahead when it cannot now, so the average falls by its share.
func TestHeadroomCountsALoggedOutAccountAsNothingLeft(t *testing.T) {
	now := int64(1_800_000_000)
	var rows []sampleRow
	for i := 0; i <= 6; i++ {
		ts := now - 6*3600 + int64(i)*3600
		b := outlookRow("b", ts, 10, 60, now+3*86400)
		if i == 2 {
			b["logged_out"] = json.Number("1")
		}
		rows = append(rows, outlookRow("a", ts, 10, 20, now+3*86400), b)
	}
	h := HeadroomKeepStale(rows, now, now-6*3600, now+2*3600, 3600, 3600, nil, map[string]float64{"b": float64(now - 1800)})
	b := h.Accounts[1]
	if b.Account != "b" || *b.Past[1].Week != 40 || *b.Past[2].Week != 0 || *b.Past[3].Week != 40 || *b.Past[6].Week != 0 {
		t.Fatalf("b's past week left: %v %v %v %v", *b.Past[1].Week, *b.Past[2].Week, *b.Past[3].Week, *b.Past[6].Week)
	}
	if *b.Future[0].Week != 0 || *b.Future[0].Five != 0 || len(b.Resets) != 0 && b.Resets[len(b.Resets)-1].At > now {
		t.Fatalf("b out now has nothing left ahead and no reset guessed: %+v", b.Future[0])
	}
}

// With no reading there are no accounts, and the average still has every point, with nothing in it.
func TestHeadroomWithNoReadingHasNoAccountsAndEmptyPoints(t *testing.T) {
	h := HeadroomKeepStale(nil, 1_800_000_000, 1_800_000_000-3600, 1_800_000_000+3600, 900, 900, nil, nil)
	if len(h.Accounts) != 0 || len(h.Past) != 5 || len(h.Future) != 4 || h.Past[0].Left != nil {
		t.Fatalf("%+v", h)
	}
}

// A reading carried for a week under a fresh ts is stale: an account whose rows only carry one changes neither line.
func TestAWindowObservedAWeekBeforeItsRowIsStale(t *testing.T) {
	now := int64(1_800_000_000)
	var fresh, all []sampleRow
	for i := 0; i <= 12; i++ {
		ts := now - 12*3600 + int64(i)*3600
		r := headroomRow("fresh", ts, 10, ts+3600, 20, now+3*86400)
		carried := headroomRow("carried", ts, 50, ts+3600, 90, now+3*86400)
		carried["windows"] = strings.ReplaceAll(carried["windows"].(string), `"observed_at":`+itoa(int(ts)), `"observed_at":`+itoa(int(now-7*86400)))
		fresh, all = append(fresh, r), append(all, r, carried)
	}
	if _, week, _, ok := windowsOf(all[len(all)-1]); ok {
		t.Fatalf("a week-old reading under a fresh ts is still read: %+v", week)
	}
	if _, ok := weekOf(all[len(all)-1]); ok {
		t.Fatal("the week line still reads a week-old reading")
	}
	same := func(name string, a, b []OutlookPoint) {
		t.Helper()
		if len(a) != len(b) {
			t.Fatalf("%s: %d points, want %d", name, len(a), len(b))
		}
		for i := range a {
			if (a[i].Left == nil) != (b[i].Left == nil) || a[i].Left != nil && *a[i].Left != *b[i].Left {
				t.Fatalf("%s point %d moved with the carried account", name, i)
			}
		}
	}
	w, wf := WeeklyOutlook(all, now, 12, nil, nil, nil), WeeklyOutlook(fresh, now, 12, nil, nil, nil)
	same("past", w.Past, wf.Past)
	same("future", w.Future, wf.Future)
	h, hf := HeadroomKeepStale(all, now, now-12*3600, now+12*3600, 900, 900, nil, nil), HeadroomKeepStale(fresh, now, now-12*3600, now+12*3600, 900, 900, nil, nil)
	same("headroom past", h.Past, hf.Past)
	same("headroom future", h.Future, hf.Future)
}

// A logged-out account keeps its old reading under fresh rows: it still counts as nothing left, however old the reading.
func TestALoggedOutAccountWithAnOldReadingStillCountsAsNothingLeft(t *testing.T) {
	now := int64(1_800_000_000)
	var rows []sampleRow
	for i := 0; i <= 12; i++ {
		ts := now - 12*3600 + int64(i)*3600
		out := headroomRow("out", ts, 10, ts+3600, 20, now+3*86400)
		out["windows"] = strings.ReplaceAll(out["windows"].(string), `"observed_at":`+itoa(int(ts)), `"observed_at":`+itoa(int(now-7*86400)))
		out["logged_out"] = json.Number("1")
		rows = append(rows, headroomRow("in", ts, 10, ts+3600, 20, now+3*86400), out)
	}
	if p := WeeklyOutlook(rows, now, 12, nil, nil, nil).Past; p[len(p)-1].Left == nil || *p[len(p)-1].Left != 40 {
		t.Fatalf("the week line at now: %v, want 40 (in's 80 and out's nothing)", p[len(p)-1].Left)
	}
	h := HeadroomKeepStale(rows, now, now-12*3600, now+12*3600, 900, 900, nil, nil)
	if len(h.Accounts) != 2 {
		t.Fatalf("the logged-out account left the headroom: %d accounts", len(h.Accounts))
	}
}
