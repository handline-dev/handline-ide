package reads

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
)

func TestOutlookStatesTheRunwayTheCostAndKeepsTheFutureApart(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	clock := time.Date(2026, 10, 8, 15, 0, 0, 0, time.Local)
	now := clock.Unix()
	for acct, pct := range map[string]int{"full": 100, "quiet": 20} {
		p := paths.StatusFile(e.Home, teamtest.Account(t, e.Home, acct))
		os.MkdirAll(filepath.Dir(p), 0o755)
		body := fmt.Sprintf(`{"collected_at": %d, "windows": [{"minutes": 300, "used_percent": %d, "resets_at": %d, "observed_at": %d, "carried": false, "lost": false},`+
			`{"minutes": 10080, "used_percent": 40, "resets_at": %d, "observed_at": %d, "carried": false, "lost": false}]}`,
			now, pct, now+3600, now, now+86400, now)
		os.WriteFile(p, []byte(body), 0o644)
		for i := 0; i < 3; i++ {
			ts := now - int64(3-i)*1800
			w := fmt.Sprintf(`[{"minutes":300,"used_percent":5,"resets_at":%d},{"minutes":10080,"used_percent":%d,"resets_at":%d}]`, ts+3600, 30+i*5, now+86400)
			if _, err := e.DB.Exec("INSERT INTO usage_samples(account, ts, exists_, windows) VALUES(?,?,1,?)", acct, ts, w); err != nil {
				t.Fatal(err)
			}
		}
	}
	e.DB.Exec(`INSERT INTO token_calls(account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking)
		VALUES('full','s','r',?, 'claude-sonnet-5', '/nowhere', 0, 1234567, 0, 0, 0, 0)`, now-60)

	got, err := e.outlookAt("24h", 24, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	var out struct {
		Range, Now string
		Accounts   int
		Past       []struct {
			At       string
			Left_pct *float64
		}
		Future []struct {
			At       string
			Left_pct *float64
		}
		Runway []struct {
			Account        string
			Runs_out       *int64 `json:"runs_out_in_seconds"`
			Week_resets_at string
		}
		Cost []struct {
			Day    string
			Agents map[string]float64
		} `json:"cost_per_day"`
	}
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if out.Range != "24h" || out.Now != "2026-10-08T"+clock.UTC().Format("15:04:05")+"Z" || out.Accounts != 2 || len(out.Past) == 0 || len(out.Future) == 0 {
		t.Fatalf("%s", b)
	}
	if len(out.Runway) != 2 || out.Runway[0].Account != "full" || out.Runway[0].Runs_out == nil || *out.Runway[0].Runs_out != 0 ||
		out.Runway[1].Runs_out != nil || out.Runway[0].Week_resets_at != time.Unix(now+86400, 0).UTC().Format("2006-01-02T15:04:05Z") {
		t.Fatalf("an account at the wall runs out now, one with no burn does not: %s", b)
	}
	// a turn refused at its limit since quiet's reading: it is at the wall now, as a start and a wake read it
	quiet := paths.StatusFile(e.Home, teamtest.Account(t, e.Home, "quiet"))
	body := fmt.Sprintf(`{"collected_at": %d, "windows": [{"minutes": 300, "used_percent": 20, "resets_at": %d, "observed_at": %d},`+
		`{"minutes": 10080, "used_percent": 40, "resets_at": %d, "observed_at": %d}]}`, now-600, now+3600, now-600, now+86400, now-600)
	if err := os.WriteFile(quiet, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, e, `INSERT INTO events(ts, agent, account, kind, payload) VALUES(?, 'w', 'quiet', 'StopFailure', '{"limit":"rate_limit"}')`, now-60)
	again, err := e.outlookAt("24h", 24, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ = json.Marshal(again); json.Unmarshal(b, &out) != nil || out.Runway[1].Account != "quiet" || out.Runway[1].Runs_out == nil || *out.Runway[1].Runs_out != 0 {
		t.Fatalf("an account that refused a turn at its limit runs out now: %s", b)
	}
	if len(out.Cost) != 1 || out.Cost[0].Day != "2026-10-08" || out.Cost[0].Agents["(unattributed)"] != 2.4691 {
		t.Fatalf("1.234567 M sonnet-5 input tokens at $2, rounded to four places: %s", b)
	}
}

// listAccount makes name an account listed now: a row and its folder.
func listAccount(t *testing.T, e *Env, name string) {
	t.Helper()
	if err := os.MkdirAll(teamtest.AccountDir(t, e.Home, name), 0o755); err != nil {
		t.Fatal(err)
	}
}

// flatWeeks is stats.outlook 24h over a at 20 of its week used and b at 60, both flat for the last hour and a half.
func flatWeeks(t *testing.T, e *Env, clock time.Time) []byte {
	t.Helper()
	now := clock.Unix()
	for acct, used := range map[string]int{"a": 20, "b": 60} {
		listAccount(t, e, acct)
		for i := 0; i < 3; i++ {
			ts := now - int64(3-i)*1800
			w := fmt.Sprintf(`[{"minutes":300,"used_percent":5,"resets_at":%d},{"minutes":10080,"used_percent":%d,"resets_at":%d}]`, now+3600, used, now+3*86400)
			if _, err := e.DB.Exec("INSERT INTO usage_samples(account, ts, exists_, windows) VALUES(?,?,1,?)", acct, ts, w); err != nil {
				t.Fatal(err)
			}
		}
	}
	got, err := e.outlookAt("24h", 24, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	return b
}

// The future is the accounts' weekly guesses averaged: a at 20 used and b at 60, both flat, average 60 left.
func TestOutlookFutureIsTheAccountsWeekAveraged(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	clock := time.Date(2026, 10, 8, 15, 0, 0, 0, time.Local)
	e.LoginState = func(string) (bool, bool) { return true, true } // a logged-out account would count as nothing left
	b := flatWeeks(t, e, clock)
	var out struct {
		Future []struct {
			At       time.Time
			Left_pct *float64
		}
		By_account []struct {
			Future []struct {
				Week_left *float64
			}
		}
	}
	json.Unmarshal(b, &out)
	if len(out.Future) == 0 || len(out.By_account) != 2 {
		t.Fatalf("%s", b)
	}
	// Each week reset three days on, so it began four days back; its last reading, half an hour ago, sets its pace since then.
	now := clock.Unix()
	began := float64(now - 1800 - (now + 3*86400 - 7*86400))
	dt := out.Future[0].At.Unix() - now
	want := (100 - 20 - 20/began*float64(dt) + 100 - 60 - 60/began*float64(dt)) / 2
	if math.Abs(*out.Future[0].Left_pct-want) > 0.01 {
		t.Fatalf("the first guess is %v, want %v", *out.Future[0].Left_pct, want)
	}
	// The guess goes a week past now whatever the range, and both weeks refill at their reset three days on.
	reset, refilled := now+3*86400, 0
	for i, p := range out.Future {
		wa, wb := out.By_account[0].Future[i].Week_left, out.By_account[1].Future[i].Week_left
		if p.Left_pct == nil || wa == nil || wb == nil || math.Abs(*p.Left_pct-(*wa+*wb)/2) > 0.01 {
			t.Fatalf("point %d is not the accounts' week averaged: %s", i, b)
		}
		at := p.At.Unix()
		if at < reset && *p.Left_pct > 60 {
			t.Fatalf("point %d at %v: %v left before the reset", i, p.At, *p.Left_pct)
		}
		if at >= reset && at < reset+usage.GuessS/usage.OutlookPoints {
			if refilled++; *p.Left_pct < 99 {
				t.Fatalf("point %d at %v: %v left just after the reset", i, p.At, *p.Left_pct)
			}
		}
	}
	if refilled != 1 {
		t.Fatalf("%d points just after the reset, want 1", refilled)
	}
	if last := out.Future[len(out.Future)-1].At.Unix(); last > now+usage.GuessS || last < now+usage.GuessS-usage.GuessS/usage.OutlookPoints {
		t.Fatalf("the guess ends %ds past now, want a week", last-now)
	}
}

// An account that cannot be used now counts as nothing left ahead: a's guess and b out average to half of a's.
func TestOutlookCountsALoggedOutAccountAsNothingLeftAhead(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	clock := time.Date(2026, 10, 8, 15, 0, 0, 0, time.Local)
	e.LoginState = func(acct string) (bool, bool) { return acct == "a", true }
	b := flatWeeks(t, e, clock)
	var out struct {
		Future []struct {
			At       time.Time
			Left_pct *float64
		}
		By_account []struct {
			Future []struct {
				Week_left *float64
			}
		}
	}
	json.Unmarshal(b, &out)
	if len(out.Future) == 0 {
		t.Fatalf("%s", b)
	}
	// Up to its reset three days on a is under 80 and the average under 40; after it a refills (falling to 80 at its pace over four
	// days, where it stood at 65 just before), and b, out, still keeps nothing.
	reset, after := clock.Unix()+3*86400, 0
	for i, p := range out.Future {
		wa := out.By_account[0].Future[i].Week_left
		if p.Left_pct == nil || wa == nil || math.Abs(*p.Left_pct-*wa/2) > 0.01 {
			t.Fatalf("point %d is not a's guess and b's nothing averaged: %s", i, b)
		}
		if at := p.At.Unix(); at < reset && *p.Left_pct > 40 || at >= reset && (*p.Left_pct > 50 || *wa < 79) {
			t.Fatalf("point %d at %v: %v left, a %v", i, p.At, *p.Left_pct, *wa)
		}
		if p.At.Unix() >= reset {
			after++
		}
	}
	if after == 0 {
		t.Fatal("the guess ends before a's reset")
	}
}

func TestOutlookRefusesARangeItDoesNotList(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	if _, err := e.statsOutlook(nil, map[string]any{"range": "1y"}); err == nil {
		t.Fatal("bad_request expected")
	}
	if _, err := e.statsOutlook(nil, map[string]any{}); err == nil {
		t.Fatal("a missing range is refused")
	}
}

// outlookWithUse seeds two accounts whose week rose by 20 and 10 points, and two agents of the group grp who spent on them: grp.one $6 of
// a's $8 and $2 of b's $2, grp.two $2 of a's $8.
func outlookWithUse(t *testing.T) (*Env, time.Time) {
	t.Helper()
	e := testEnv(t)
	clock := time.Date(2026, 10, 8, 15, 0, 0, 0, time.Local)
	now := clock.Unix()
	for acct, rise := range map[string]int{"a": 20, "b": 10} {
		listAccount(t, e, acct)
		for i := 0; i < 3; i++ {
			ts := now - int64(3-i)*1800
			w := fmt.Sprintf(`[{"minutes":10080,"used_percent":%d,"resets_at":%d}]`, 10+rise*i/2, now+86400)
			run(t, e, "INSERT INTO usage_samples(account, ts, exists_, windows) VALUES(?,?,1,?)", acct, ts, w)
		}
	}
	run(t, e, "INSERT INTO agent_state(agent, state, updated, worktree) VALUES('grp.one', 'IDLE', 0, '/w/one'), ('grp.two', 'IDLE', 0, '/w/two')")
	call := func(acct, cwd string, tokens int) {
		run(t, e, `INSERT INTO token_calls(account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking)
			VALUES(?, 's', ?, ?, 'claude-sonnet-5', ?, 0, ?, 0, 0, 0, 0)`, acct, acct+cwd, now-60, cwd, tokens)
	}
	call("a", "/w/one", 3_000_000)
	call("a", "/w/two", 1_000_000)
	call("b", "/w/one", 1_000_000)
	return e, clock
}

// The plan money: a, a Pro account with its fee set to $26 ($6 a week), rose 20 points, b, recorded as Max ($23.08 a week), 10.
// grp.one takes 3/4 of a's and all of b's, grp.two 1/4 of a's; each day's is the same, all of it today.
func TestOutlookGivesThePlanMoneyNotTheListPrice(t *testing.T) {
	t.Parallel()
	e, clock := outlookWithUse(t)
	for acct, sub := range map[string]string{"a": `{"subscriptionType":"pro"}`, "b": `{"subscriptionType":"max"}`} {
		dir := paths.AccountDir(e.Home, teamtest.Account(t, e.Home, acct))
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "subscription.json"), []byte(sub), 0o644)
		five := map[string]string{"a": "null", "b": "4"}[acct] // a reads as an Ultra does: a 5-hour window with no figure
		os.WriteFile(filepath.Join(dir, "status.json"), []byte(fmt.Sprintf(`{"collected_at": %d, "windows": [{"minutes": 300, "used_percent": %s, "resets_at": null},`+
			`{"minutes": 10080, "used_percent": %d, "resets_at": %d}]}`, clock.Unix(), five, map[string]int{"a": 30, "b": 20}[acct], clock.Unix()+86400)), 0o644)
	}
	run(t, e, "UPDATE accounts SET plan_fee = 26 WHERE name = 'a'")
	// a pays extra usage: its status names $3 spent this billing month, and its samples spent 40, 45.50, then 3 as the month began again.
	addExtra(t, e, "a", `{"on": true, "cap": 50, "spent": 3, "currency": "USD"}`)
	run(t, e, `UPDATE usage_samples SET extra = json_object('on', 1, 'cap', 50, 'currency', 'USD', 'spent',
		CASE ts WHEN ? THEN 40 WHEN ? THEN 45.5 ELSE 3 END) WHERE account = 'a'`, clock.Unix()-5400, clock.Unix()-3600)
	e.LoginState = func(string) (bool, bool) { return true, true }
	got, err := e.outlookAt("24h", 24, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	res := got.(map[string]any)
	bud := res["budget"].(map[string]any)
	accts := bud["accounts"].([]any)
	want := "[map[account:a extra:map[cap:50 currency:USD on:true spent:3] fee_usd:26 five_hour:false left_usd:4.2 plan:Pro spent_usd:1.8 used_pct:30 week_usd:6] " +
		"map[account:b extra:<nil> fee_usd:100 five_hour:true left_usd:18.46 plan:Max spent_usd:4.62 used_pct:20 week_usd:23.08]]"
	if got := fmt.Sprint(accts); got != want {
		t.Fatalf("each account's week in plan money: %s", got)
	}
	if bud["week_usd"] != 29.08 || bud["spent_usd"] != 6.42 || bud["left_pct"] != 77.94 || fmt.Sprint(bud["extra_spent"]) != "map[USD:3]" {
		t.Fatalf("weighted by budget, extra usage beside it: %v", bud)
	}
	if left := e.WeekLeftPct(clock.Unix()); left != bud["left_pct"] {
		t.Fatalf("daemon.status week_left_pct is %v, the budget's %v", left, bud["left_pct"])
	}
	// The week line weighs each account by its budget, as the title does: at now it is the budget's left, and ahead each point is the
	// accounts' guesses weighted $6 to $23.08.
	past := res["past"].([]any)
	if left := past[len(past)-1].(map[string]any)["left_pct"]; left != bud["left_pct"] {
		t.Fatalf("the line at now is %v, the title %v", left, bud["left_pct"])
	}
	by := res["by_account"].([]any)
	for i, p := range res["future"].([]any) {
		wa := by[0].(map[string]any)["future"].([]any)[i].(map[string]any)["week_left"].(float64)
		wb := by[1].(map[string]any)["future"].([]any)[i].(map[string]any)["week_left"].(float64)
		if got := p.(map[string]any)["left_pct"].(float64); math.Abs(got-(wa*6+wb*23.08)/29.08) > 0.02 {
			t.Fatalf("point %d ahead is %v, not a %v and b %v weighted by budget", i, got, wa, wb)
		}
	}
	if x := res["plan_cost_per_day"].([]any)[0].(map[string]any)["extra"]; fmt.Sprint(x) != "map[USD:8.5]" {
		t.Fatalf("a's extra usage rose 5.50, then 3 from 0 in the new month: %v", x)
	}
	day := res["plan_cost_per_day"].([]any)[0].(map[string]any)["agents"].(map[string]any)
	if day["grp.one"] != 3.2077 || day["grp.two"] != 0.3 {
		t.Fatalf("a's 20 points are $1.20, b's 10 are $2.3077: %v", day)
	}
	// a's readings carry no 5-hour window: it has no 5-hour figures, and its forecast's unused share is priced at its $6 week.
	ba := res["by_account"].([]any)[0].(map[string]any)
	f, _ := ba["forecast"].(map[string]any)
	if ba["account"] != "a" || ba["five_hour"] != false || ba["five_runs_out_at"] != nil || f == nil ||
		math.Abs(f["unused_usd"].(float64)-f["unused_pct"].(float64)*0.06) > 0.01 || ba["future"].([]any)[0].(map[string]any)["five_left"] != nil {
		t.Fatalf("a's forecast: %v", ba)
	}
	uses := res["agent_use"].([]any)
	if uses[0].(map[string]any)["plan_cost"] != 3.2077 || uses[1].(map[string]any)["plan_cost"] != 0.3 {
		t.Fatalf("%v", uses)
	}
}

// addExtra puts an extra usage object in acct's status file.
func addExtra(t *testing.T, e *Env, acct, extra string) {
	t.Helper()
	p := filepath.Join(paths.AccountDir(e.Home, teamtest.Account(t, e.Home, acct)), "status.json")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), "{", `{"extra": `+extra+`, `, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestOutlookGivesWhatEachAgentUsed(t *testing.T) {
	t.Parallel()
	e, clock := outlookWithUse(t)
	got, err := e.outlookAt("24h", 24, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	res := got.(map[string]any)
	if _, has := res["overlay"]; has {
		t.Fatal("no agent asked for, no overlay")
	}
	uses := res["agent_use"].([]any)
	one, two := uses[0].(map[string]any), uses[1].(map[string]any)
	fr := one["fracs"].(map[string]any)
	if len(uses) != 2 || one["agent"] != "grp.one" || two["agent"] != "grp.two" || one["tokens"] != int64(4_000_000) ||
		one["cost"] != 8.0 || one["share"] != 0.8 || two["share"] != 0.2 || fr["a"] != 0.75 || fr["b"] != 1.0 {
		t.Fatalf("%v", uses)
	}
}

func TestOutlookOverlayIsThePicksCurveAgainstPast(t *testing.T) {
	t.Parallel()
	e, clock := outlookWithUse(t)
	for pick, nonEmpty := range map[string]bool{"grp.one": true, "grp.nobody": false, "nobody": false} {
		got, err := e.outlookAt("24h", 24, clock, &pick)
		if err != nil {
			t.Fatal(err)
		}
		res := got.(map[string]any)
		overlay := res["overlay"].([]any)
		if nonEmpty != (len(overlay) > 0) || (nonEmpty && len(overlay) != len(res["past"].([]any))) {
			t.Fatalf("%s: %d overlay entries for %d past", pick, len(overlay), len(res["past"].([]any)))
		}
		for i := 1; i < len(overlay); i++ {
			if overlay[i].(float64) < overlay[i-1].(float64) {
				t.Fatalf("%s: the points used only grow: %v", pick, overlay)
			}
		}
		if nonEmpty && overlay[len(overlay)-1].(float64) <= 0 {
			t.Fatalf("%s: %v", pick, overlay)
		}
	}
}

// The overlay by number: past is 49 half-hour points; each account's last three samples fall on its 46th to 48th. A rise counts only
// when its sample is inside past (a's 2 -> 4 before past is not counted):
//
//	a: 0 for the 45 points before 04:30, then 6 (4 -> 10), 16, 26, 26     b: 0 for 45, then 0, 5, 10, 10
//
// grp.one spent 3/4 of a's cost and all of b's, averaged over the two accounts: (3/4*a + b) / 2 = 2.25, 8.5, 14.75, 14.75
func TestOutlookOverlayValuesByNumber(t *testing.T) {
	t.Parallel()
	e, clock := outlookWithUse(t)
	now := clock.Unix()
	for _, s := range []struct {
		ago  int64
		used int
	}{{25*3600 + 1800, 2}, {25 * 3600, 4}} {
		w := fmt.Sprintf(`[{"minutes":10080,"used_percent":%d,"resets_at":%d}]`, s.used, now+86400)
		run(t, e, "INSERT INTO usage_samples(account, ts, exists_, windows) VALUES('a',?,1,?)", now-s.ago, w)
	}
	for pick, tail := range map[string][4]float64{"grp.one": {2.25, 8.5, 14.75, 14.75}} {
		got, err := e.outlookAt("24h", 24, clock, &pick)
		if err != nil {
			t.Fatal(err)
		}
		res := got.(map[string]any)
		past, overlay := res["past"].([]any), res["overlay"].([]any)
		if len(past) != 49 || past[0].(map[string]any)["at"] != ts(now-24*3600) {
			t.Fatalf("the grid this test counts on: %d points from %v", len(past), past[0])
		}
		want := make([]any, 45, 49)
		for i := range want {
			want[i] = 0.0
		}
		for _, v := range tail {
			want = append(want, v)
		}
		if fmt.Sprint(overlay) != fmt.Sprint(want) {
			t.Fatalf("%s:\n got %v\nwant %v", pick, overlay, want)
		}
	}
}

// stats.get's use is a row per agent and account: a's 20 points split 3:1 by cost, b's 10 all grp.one's; calls of no agent's worktree are
// agent "", and an account with no reading says null, not 0.
func TestStatsUseSplitsEachAccountsRiseByCostPerAgentAndAccount(t *testing.T) {
	t.Parallel()
	e, clock := outlookWithUse(t)
	now := clock.Unix()
	call := func(acct, cwd string, tokens int) {
		run(t, e, `INSERT INTO token_calls(account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking)
			VALUES(?, 's', ?, ?, 'claude-sonnet-5', ?, 0, ?, 0, 0, 0, 0)`, acct, acct+cwd+"x", now-60, cwd, tokens)
	}
	call("b", "/nowhere", 1_000_000) // b: grp.one $2 and no agent $2 of $4
	call("c", "/w/two", 1_000_000)   // c has calls and no reading
	got, err := e.statsUse(now-86400, now)
	if err != nil {
		t.Fatal(err)
	}
	type key struct{ agent, acct string }
	rows := map[key]map[string]any{}
	for _, r := range got {
		m := r.(map[string]any)
		rows[key{m["agent"].(string), m["account"].(string)}] = m
	}
	week := func(agent, acct string) any { return rows[key{agent, acct}]["week_pct"] }
	if len(rows) != 5 || week("grp.one", "a") != 15.0 || week("grp.two", "a") != 5.0 || week("grp.one", "b") != 5.0 || week("", "b") != 5.0 || week("grp.two", "c") != nil {
		t.Fatalf("%v", got)
	}
	one := rows[key{"grp.one", "a"}]
	if one["share"] != 0.75 || one["tokens"] != int64(3_000_000) || one["cost"] != 6.0 {
		t.Fatalf("%v", one)
	}
	if got[0].(map[string]any)["cost"].(float64) < got[len(got)-1].(map[string]any)["cost"].(float64) {
		t.Fatalf("largest cost first: %v", got)
	}
}

// Use is split by the machine that spent it: grp.one's b call came from runner r1, its a calls from this master m1, one kept before
// machines were recorded (no node) and one stamped m1, which are one row. The pick's overlay adds its machines together.
func TestUseRowsSayTheMachineThatSpentIt(t *testing.T) {
	t.Parallel()
	e, clock := outlookWithUse(t)
	now := clock.Unix()
	if err := os.WriteFile(joined.NodeIDFile(e.Home), []byte("m1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, e, "UPDATE token_calls SET node = 'r1' WHERE account = 'b'")
	run(t, e, `INSERT INTO token_calls(account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking, node)
		VALUES('a', 's', 'late', ?, 'claude-sonnet-5', '/w/one', 0, 1000000, 0, 0, 0, 0, 'm1')`, now-30)
	stats, err := e.statsUse(now-86400, now)
	if err != nil {
		t.Fatal(err)
	}
	type key struct{ agent, node, acct string }
	tokens := map[key]any{}
	for _, r := range stats {
		m := r.(map[string]any)
		tokens[key{m["agent"].(string), m["node"].(string), m["account"].(string)}] = m["tokens"]
	}
	if len(tokens) != 3 || tokens[key{"grp.one", "m1", "a"}] != int64(4_000_000) || tokens[key{"grp.one", "r1", "b"}] != int64(1_000_000) ||
		tokens[key{"grp.two", "m1", "a"}] != int64(1_000_000) {
		t.Fatalf("stats.get use: %v", stats)
	}
	pick := "grp.one"
	got, err := e.outlookAt("24h", 24, clock, &pick)
	if err != nil {
		t.Fatal(err)
	}
	res := got.(map[string]any)
	type row struct{ agent, node string }
	rows := map[row]map[string]any{}
	for _, r := range res["agent_use"].([]any) {
		m := r.(map[string]any)
		rows[row{m["agent"].(string), m["node"].(string)}] = m
	}
	one, there := rows[row{"grp.one", "m1"}], rows[row{"grp.one", "r1"}]
	if len(rows) != 3 || one["tokens"] != int64(4_000_000) || there["tokens"] != int64(1_000_000) {
		t.Fatalf("agent_use: %v", res["agent_use"])
	}
	// 4/5 of a's 20 points and all of b's 10, over two accounts.
	if overlay := res["overlay"].([]any); overlay[len(overlay)-1] != 13.0 {
		t.Fatalf("overlay: %v", overlay)
	}
}

// by_account looks back a day even on the 12h range: an account last sampled 18 hours ago is still one of its accounts.
func TestOutlookByAccountOfTwelveHoursReadsTheDayBefore(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	clock := time.Date(2026, 10, 8, 15, 0, 0, 0, time.Local)
	now := clock.Unix()
	e.LoginState = func(string) (bool, bool) { return true, true }
	listAccount(t, e, "a")
	ts := now - 18*3600
	w := fmt.Sprintf(`[{"minutes":300,"used_percent":5,"resets_at":%d},{"minutes":10080,"used_percent":30,"resets_at":%d}]`, ts+3600, now+3*86400)
	if _, err := e.DB.Exec("INSERT INTO usage_samples(account, ts, exists_, windows) VALUES('a',?,1,?)", ts, w); err != nil {
		t.Fatal(err)
	}
	got, err := e.outlookAt("12h", 12, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	var out struct{ By_account []struct{ Account string } }
	json.Unmarshal(b, &out)
	if len(out.By_account) != 1 || out.By_account[0].Account != "a" {
		t.Fatalf("%s", b)
	}
}

// The page reads only the accounts listed now. gone still has a row but no folder, old has samples only; both sat at the wall all
// week. Neither moves a line, and the guess starts where a (20 used) and b (60 used) stand: 60 left.
func TestOutlookDrawsOnlyTheAccountsListedNow(t *testing.T) {
	t.Parallel()
	clock := time.Date(2026, 10, 8, 15, 0, 0, 0, time.Local)
	now := clock.Unix()
	type line struct {
		Past, Future []struct{ Left_pct *float64 }
		By_account   []struct{ Account string }
	}
	read := func(stray bool) line {
		e := testEnv(t)
		e.LoginState = func(a string) (bool, bool) { return a == "a" || a == "b", true }
		if stray {
			teamtest.Account(t, e.Home, "gone")
			for ts := now - 7*86400; ts < now; ts += 1800 {
				w := fmt.Sprintf(`[{"minutes":10080,"used_percent":100,"resets_at":%d}]`, now+3*86400)
				run(t, e, "INSERT INTO usage_samples(account, ts, exists_, windows) VALUES('gone',?,1,?), ('old',?,1,?)", ts, w, ts, w)
			}
		}
		var out line
		json.Unmarshal(flatWeeks(t, e, clock), &out)
		return out
	}
	with, without := read(true), read(false)
	if len(with.By_account) != 2 || with.By_account[0].Account != "a" || with.By_account[1].Account != "b" {
		t.Fatalf("by_account holds an account not listed: %+v", with.By_account)
	}
	for name, pair := range map[string][2][]struct{ Left_pct *float64 }{"past": {with.Past, without.Past}, "future": {with.Future, without.Future}} {
		if len(pair[0]) != len(pair[1]) {
			t.Fatalf("%s: %d points, want %d", name, len(pair[0]), len(pair[1]))
		}
		for i := range pair[0] {
			a, b := pair[0][i].Left_pct, pair[1][i].Left_pct
			if (a == nil) != (b == nil) || a != nil && *a != *b {
				t.Fatalf("%s point %d moved with an account not listed", name, i)
			}
		}
	}
	if f := with.Future[0].Left_pct; f == nil || math.Abs(*f-60) > 1 {
		t.Fatalf("the guess starts at %s, want about 60, where the listed accounts stand", fmtPct(f))
	}
}

func fmtPct(p *float64) string {
	if p == nil {
		return "nil"
	}
	return fmt.Sprint(*p)
}

// a's week reset early two and a half days ago, its reset time kept, and is 75 used since: 30 a day, so
// it runs out in 20 hours, though a 12-hour range holds no sample of that reset. An account last read days ago stays out of that range.
func TestTheOutlookOfAWeekThatResetEarlyBeforeTheRange(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	e.LoginState = func(string) (bool, bool) { return true, true }
	clock := time.Now()
	now := clock.Unix()
	reset := now + 86400
	for _, a := range []string{"a", "gone"} {
		listAccount(t, e, a)
	}
	dir := paths.AccountDir(e.Home, teamtest.Account(t, e.Home, "a"))
	if err := os.WriteFile(filepath.Join(dir, "subscription.json"), []byte(`{"subscriptionType":"pro"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	status := fmt.Sprintf(`{"collected_at": %d, "windows": [{"minutes": 300, "used_percent": null, "resets_at": null}, {"minutes": 10080, "used_percent": 75, "resets_at": %d, "observed_at": %d}]}`, now, reset, now)
	if err := os.WriteFile(filepath.Join(dir, "status.json"), []byte(status), 0o644); err != nil {
		t.Fatal(err)
	}
	fell := now - 5*43200
	for _, s := range []struct {
		acct     string
		ts, used int64
	}{{"a", fell - 60, 96}, {"gone", fell, 10}, {"a", fell, 0}, {"a", now - 60, 75}, {"a", now, 75}} {
		run(t, e, "INSERT INTO usage_samples(account, ts, exists_, windows) VALUES(?,?,1,?)", s.acct, s.ts,
			fmt.Sprintf(`[{"minutes":10080,"used_percent":%d,"resets_at":%d}]`, s.used, reset))
	}
	run(t, e, "INSERT INTO usage_samples(account, ts, exists_, windows) VALUES('gone',?,1,?)", now,
		fmt.Sprintf(`[{"minutes":10080,"used_percent":10,"resets_at":%d,"observed_at":%d}]`, reset, fell)) // a carried reading
	got, err := e.outlookAt("12h", 12, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	by := got.(map[string]any)["by_account"].([]any)
	if len(by) != 1 {
		t.Fatalf("%d accounts", len(by))
	}
	if at := by[0].(map[string]any)["week_runs_out_at"]; at != ts(now+20*3600) {
		t.Errorf("12h: runs out at %v, want %v", at, ts(now+20*3600))
	}
	got, err = e.outlookAt("3d", 72, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := got.(map[string]any)["by_account"].([]any)[0].(map[string]any)
	if r := a["resets"].([]any); len(r) == 0 || r[0].(map[string]any)["at"] != ts(fell) || r[0].(map[string]any)["window"] != "7d" {
		t.Errorf("3d: resets %v", r)
	}
	acct, _ := e.Account("a")
	if o := acct["weekly"].(map[string]any)["outlook"]; o != usage.OutlookShort || !e.WeekShort(now) {
		t.Errorf("its bar says %v, the accounts together short: %v", o, e.WeekShort(now))
	}
}
