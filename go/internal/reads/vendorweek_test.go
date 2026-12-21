package reads

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team/teamtest"
)

// vendorLine is a by_vendor row as the test reads it.
type vendorLine struct {
	Vendor   string
	Past     []struct{ Left_pct *float64 }
	Future   []struct{ Left_pct *float64 }
	Trace    []struct{ Left *float64 }
	Readings []struct {
		At   string
		Left float64
	}
	Read_at string
	Budget  struct {
		Left_pct *float64
		Week_usd float64
		Accounts []struct {
			Account  string
			Used_pct *float64
			Read_at  *string
		}
	}
}

func TestKnownLogoutChangesVendorWeekBeforeAnotherSample(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	e.LoginObservations = &LoginObservations{}
	clock := time.Now()
	now := clock.Unix()
	twoVendors(t, e, now, now-7200)
	loggedOut, probes := false, 0
	e.LoginState = func(account string) (bool, bool) {
		probes++
		return account != "x" || !loggedOut, true
	}
	if _, err := e.outlookAt("24h", 24, clock, nil); err != nil {
		t.Fatal(err)
	}
	if weeks := e.VendorWeeks(now); weeks[1].Short {
		t.Fatalf("Codex is short before logout: %v", weeks)
	}
	loggedOut = true
	account, _ := e.Account("x")
	if got := account["weekly"].(map[string]any)["outlook"]; got != usage.OutlookOut {
		t.Errorf("weekly outlook after logout = %v, want %s", got, usage.OutlookOut)
	}
	before := probes
	if weeks := e.VendorWeeks(now); !weeks[1].Short || weeks[2].Short {
		t.Errorf("only the metered logged-out vendor should become short: %v", weeks)
	}
	if probes != before {
		t.Errorf("VendorWeeks ran %d login probes", probes-before)
	}
	got, err := e.outlookAt("24h", 24, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	byVendor := got.(map[string]any)["by_vendor"].([]any)
	data, err := json.Marshal(byVendor[1])
	if err != nil {
		t.Fatal(err)
	}
	var codex vendorLine
	if err := json.Unmarshal(data, &codex); err != nil {
		t.Fatal(err)
	}
	if len(codex.Future) == 0 || codex.Future[0].Left_pct == nil || *codex.Future[0].Left_pct != 0 {
		t.Errorf("Codex's forecast should start at zero after logout: %v", codex.Future)
	}
	e.LoginObservations = &LoginObservations{}
	e.LoginObservations.record("x", loginObservation{at: clock.Add(-time.Hour), known: true, logout: true})
	if weeks := e.VendorWeeks(now); !weeks[1].Short {
		t.Errorf("a confirmed logout still applies before another reading: %v", weeks)
	}
	e.NodeLoggedIn = func() map[string][]string { return map[string][]string{"x": {"runner"}} }
	if weeks := e.VendorWeeks(now); weeks[1].Short {
		t.Errorf("the runner still has the Codex login: %v", weeks)
	}
	e.NodeLoggedIn = nil
	loggedOut = false
	e.Account("x")
	if weeks := e.VendorWeeks(now); weeks[1].Short {
		t.Errorf("a confirmed login supersedes the logout: %v", weeks)
	}
}

// vendorOutlook is the part of stats.outlook the vendors' weeks are read from.
type vendorOutlook struct {
	Vendor   []vendorLine `json:"by_vendor"`
	Accounts []struct {
		Account, Vendor  string
		Week_runs_out_at *string
		Forecast         struct{ Unused_pct float64 }
	} `json:"by_account"`
}

// twoVendors seeds c, a Claude Pro account with three days of readings and 60 points used over the last day, x, a Codex Pro 100
// account with twelve hours of readings and 6 points used at said, and two unread accounts. Both weeks reset in four days.
func twoVendors(t *testing.T, e *Env, now, said int64) {
	t.Helper()
	reset := now + 4*86400
	write := func(acct, name, body string) {
		if err := os.WriteFile(filepath.Join(teamtest.AccountDir(t, e.Home, acct), name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for acct, vendor := range map[string]string{"c": "claude", "x": "codex", "y": "codex", "z": "opencode"} {
		listAccount(t, e, acct)
		write(acct, "vendor", vendor)
	}
	write("c", "subscription.json", `{"subscriptionType":"pro"}`)
	write("x", "subscription.json", `{"subscriptionType":"prolite"}`)
	status := `{"collected_at": %d,%s "windows": [{"minutes": 300, "used_percent": null, "resets_at": null, "observed_at": %[1]d},` +
		`{"minutes": 10080, "used_percent": %[3]d, "resets_at": %[4]d, "observed_at": %[1]d}]}`
	write("c", "status.json", fmt.Sprintf(status, now, "", 80, reset))
	write("x", "status.json", fmt.Sprintf(status, now, fmt.Sprintf(` "said_at": %d,`, said), 16, reset))
	claudeStart := now - 3*86400
	run(t, e, "INSERT INTO usage_samples(account, ts, windows) VALUES('c',?,?)", claudeStart,
		fmt.Sprintf(`[{"minutes":10080,"used_percent":20,"resets_at":%d,"observed_at":%d}]`, reset, claudeStart))
	codexStart := now - 43200
	for ts := now - 86400; ts <= now; ts += 1800 {
		run(t, e, "INSERT INTO usage_samples(account, ts, windows) VALUES('c',?,?)", ts,
			fmt.Sprintf(`[{"minutes":10080,"used_percent":%d,"resets_at":%d,"observed_at":%d}]`, 80-60*(now-ts)/86400, reset, ts))
		if ts < codexStart {
			continue
		}
		used, given := 10, codexStart-600 // one turn just before the samples, one at said
		if ts >= said {
			used, given = 16, said
		}
		run(t, e, "INSERT INTO usage_samples(account, ts, windows) VALUES('x',?,?)", ts,
			fmt.Sprintf(`[{"minutes":10080,"used_percent":%d,"resets_at":%d,"observed_at":%d,"said_at":%d}]`, used, reset, ts, given))
	}
}

// nowAndLowest is what line has left at its last recorded point, and the least its guess comes to.
func (v vendorLine) nowAndLowest() string {
	least := 100.0
	for _, p := range v.Future {
		least = min(least, *p.Left_pct)
	}
	return fmt.Sprint(*v.Past[len(v.Past)-1].Left_pct, " then ", least)
}

// Claude runs out before its reset though Codex has weeks to spare, the Codex guess holds only what x uses (6 points a day), and the
// accounts never read are in no line.
func TestEachVendorsWeekIsGuessedFromItsOwnAccounts(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	e.LoginState = func(string) (bool, bool) { return true, true }
	clock := time.Unix(1_800_000_000, 0)
	now := clock.Unix()
	said := now - 7200
	twoVendors(t, e, now, said)
	got, err := e.outlookAt("24h", 24, clock, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(got)
	var out vendorOutlook
	if err := json.Unmarshal(b, &out); err != nil || len(out.Vendor) != 3 {
		t.Fatalf("%v: %d vendors", err, len(out.Vendor))
	}
	is := func(what string, got, want any) {
		t.Helper()
		if g, w := fmt.Sprint(got), fmt.Sprint(want); g != w {
			t.Errorf("%s: %s, want %s", what, g, w)
		}
	}
	claude, codex, none := out.Vendor[0], out.Vendor[1], out.Vendor[2]
	is("the vendors", claude.Vendor+" "+codex.Vendor+" "+none.Vendor, "claude codex opencode")
	is("claude", claude.nowAndLowest(), "20 then 0")
	is("codex", codex.nowAndLowest(), "84 then 60")
	is("claude's money", []float64{*claude.Budget.Left_pct, claude.Budget.Week_usd}, "[20 4.62]")
	is("codex's money", []float64{*codex.Budget.Left_pct, codex.Budget.Week_usd}, "[84 23.08]")
	is("claude, asked at each look", []any{len(claude.Readings), claude.Read_at}, []any{0, ts(now)})
	is("codex was read at", codex.Read_at, ts(said))
	dots := []any{}
	for _, r := range codex.Readings {
		dots = append(dots, r.At, r.Left)
	}
	is("a dot at each of x's two figures, not at each look at them", dots, []any{ts(now - 43200), 90, ts(said), 84})
	y, _ := json.Marshal(codex.Budget.Accounts[1])
	is("y was never read", string(y), `{"Account":"y","Used_pct":null,"Read_at":null}`)
	is("a vendor never read is listed, empty", []any{none.Past != nil, len(none.Past), len(none.Future), len(none.Trace), none.Read_at == ""}, "[true 0 0 0 true]")
	rows := []any{}
	for _, a := range out.Accounts {
		rows = append(rows, a.Account, a.Vendor, a.Week_runs_out_at != nil, a.Forecast.Unused_pct)
	}
	is("by_account goes as its vendor's guess", rows, "[c claude true 0 x codex false 60]")
	weeks := e.VendorWeeks(now)
	is("daemon.status weeks", weeks, "[{claude 20 true} {codex 84 false} {opencode <nil> false}]")
	is("week_short", WeekShort(weeks), "true")
}
