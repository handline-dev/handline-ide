package lifecycle

import (
	"database/sql"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
)

const usageNow = int64(1_800_000_000)

func usageHome(t *testing.T, accounts map[string]map[string]any) *usage.Env {
	t.Helper()
	home := t.TempDir()
	for name, raw := range accounts {
		dir := teamtest.AccountDir(t, home, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if raw != nil {
			b, _ := json.Marshal(raw)
			os.WriteFile(filepath.Join(dir, "status.json"), b, 0o644)
		}
	}
	return &usage.Env{Home: home, Now: func() float64 { return float64(usageNow) },
		LoginState:  func(string) (bool, bool) { return true, true },
		AgentConfig: func(string) (team.Config, error) { return team.Config{}, nil }}
}

func liveAccount(short, week int, weekResetIn int64) map[string]any {
	win := func(minutes, pct int, resetIn int64) map[string]any {
		return map[string]any{"minutes": minutes, "used_percent": pct, "resets_at": usageNow + resetIn, "observed_at": usageNow - 5, "carried": false, "lost": false}
	}
	return map[string]any{"collected_at": usageNow - 5, "windows": []any{win(300, short, 3600), win(10080, week, weekResetIn)}}
}

func TestTheUsageAdapterPicksTheLargestWeekGapAndCountsLoadWithoutTheAgent(t *testing.T) {
	env := usageHome(t, map[string]map[string]any{"soon": liveAccount(50, 10, 3600), "later": liveAccount(5, 10, 90000), "never": nil})
	q := openDB(t)
	u := &UsageAdapter{Env: env, Q: q}
	// A dollar a point of either week: soon's 90 points over an hour want 90 points an hour, later's over 25 hours 3.6.
	factor := `{"short": {"usd_per_pct": 1, "source": "own"}, "long": {"usd_per_pct": 1, "source": "own"}}`
	if err := db.SetMeta(q, "account_factors", `{"at": 1, "accounts": {"soon": `+factor+`, "later": `+factor+`}}`); err != nil {
		t.Fatal(err)
	}
	if got := u.PickAccount([]string{"soon", "later", "never"}, ""); got != "soon" {
		t.Fatalf("%q", got)
	}
	if got := u.PickAccount([]string{"never"}, ""); got != "never" {
		t.Fatalf("a never-run account is a real place to go: %q", got)
	}
	if got := u.PickAccount([]string{}, ""); got != "" {
		t.Fatalf("no candidate picks nobody: %q", got)
	}
	// An agent idle on "later" holds it, so its week is not starved and the dollar gap decides again.
	if err := sessiontest.Set(q, "w0", states.Idle, 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAccount(q, "w0", "later", ""); err != nil {
		t.Fatal(err)
	}
	// Two agents on "soon" keep no start off it; the one being placed is left out of the count.
	for _, a := range []string{"w1", "w2"} {
		_ = sessiontest.Set(q, a, states.Running, 0, "")
		db.SetAccount(q, a, "soon", "")
	}
	if got := u.PickAccount([]string{"soon", "later"}, ""); got != "soon" {
		t.Fatalf("no cap: %q", got)
	}
	if n := activeOn(t, u, q, "soon", "w1"); n != 1 {
		t.Fatalf("%d", n)
	}
	_ = sessiontest.Set(q, "w3", states.Running, 0, "")
	db.SetAccount(q, "w3", "later", "")
	if got := u.MidTurn(q, "w1"); !slices.Equal(slices.Sorted(slices.Values(got)), []string{"w2", "w3"}) {
		t.Fatalf("mid-turn on every account, the agent left out: %v", got)
	}
	_ = sessiontest.Set(q, "w3", states.Idle, 0, "")
	if !u.Admit("soon", "w1", "claude", "").Fits || !u.Admit("soon", "", "claude", "").Fits {
		t.Fatalf("fit, however many are on it")
	}
	if adm := u.Admit("soon", "w1", "opencode", ""); adm.Fits || len(adm.Reasons) != 1 {
		t.Fatalf("another vendor's account does not fit, with its reason: %+v", adm)
	}
	if !u.NotFor("soon", "opencode") || u.NotFor("soon", "claude") {
		t.Fatal("another vendor's account is not for this agent")
	}
	st := u.Read("later")
	if !st.Exists || st.Stale || st.ShortTrusted == nil || *st.ShortTrusted != 5 || st.ShortLabel != "5h" || st.LongLabel != "7d" {
		t.Fatalf("%+v", st)
	}
}

// With no account an agent may run on, the pick names none: an empty candidate list is not "every account", which put a person's seat on
// another person's account.
func TestAPickAmongNoCandidatesPicksNothing(t *testing.T) {
	env := usageHome(t, map[string]map[string]any{"a": liveAccount(5, 10, 3600), "b": liveAccount(5, 10, 3600)})
	u := &UsageAdapter{Env: env, Q: openDB(t)}
	for name, candidates := range map[string][]string{"nil": nil, "empty": {}} {
		if got := u.PickAccount(candidates, ""); got != "" {
			t.Errorf("%s: picked %q", name, got)
		}
		if got := u.PickBeside(candidates, ""); got != "" {
			t.Errorf("%s beside: picked %q", name, got)
		}
	}
}

func TestALoadNobodyCanReadPicksNothing(t *testing.T) {
	env := usageHome(t, map[string]map[string]any{"a": liveAccount(5, 5, 90000)})
	q := openDB(t)
	u := &UsageAdapter{Env: env, Q: q}
	q.(interface{ Close() error }).Close()
	if r := u.PickReasons([]string{"a"}, ""); r != nil {
		t.Fatalf("reasons from a load nobody could read: %v", r)
	}
	if got := u.PickAccount([]string{"a"}, ""); got != "" {
		t.Fatalf("a pick on an unreadable load: %q", got)
	}
	if _, err := u.Env.ActiveAgents(q, ""); err == nil {
		t.Fatal("an unreadable count read without an error")
	}
	if why := u.StartFit("a", ""); why == "" {
		t.Fatal("an unreadable load fits")
	}
	if s := u.Standing("a", ""); s.Known || !math.IsInf(s.RunwayS, 1) {
		t.Fatalf("an unreadable load stands: %+v", s)
	}
	if got := u.MidTurn(q, ""); got != nil {
		t.Fatalf("an unreadable count names nobody: %v", got)
	}
}

func TestTheUsageAdapterReadsWhichAccountIsPaused(t *testing.T) {
	env := usageHome(t, map[string]map[string]any{"rest": liveAccount(5, 5, 90000), "on": liveAccount(5, 5, 90000)})
	q, err := storetest.OpenAt(t, filepath.Join(env.Home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	if err := usage.SetAccount(q, "rest", map[string]any{"paused": true}); err != nil {
		t.Fatal(err)
	}
	u := &UsageAdapter{Env: env, Q: q}
	if !u.Read("rest").Paused || u.Read("on").Paused {
		t.Fatalf("rest %+v, on %+v", u.Read("rest"), u.Read("on"))
	}
}

// activeOn is how many agents are mid-turn on the account, failing the test on a count that cannot be read.
func activeOn(t *testing.T, u *UsageAdapter, q db.Q, acct, agent string) int {
	t.Helper()
	by, err := u.Env.ActiveAgents(q, agent)
	if err != nil {
		t.Fatal(err)
	}
	return by[acct]
}

// A turn refused at the limit is newer than a reading with room: no wake, start or pick goes to the account until a newer reading or the
// window's reset says otherwise.
func TestAnAccountThatRefusedATurnSinceItsReadingIsAtItsLimit(t *testing.T) {
	kept := liveAccount(84, 10, 90000)
	kept["said_at"] = usageNow - 600 // what a vendor's own file kept since, read again now
	env := usageHome(t, map[string]map[string]any{"a": liveAccount(84, 10, 90000), "old": liveAccount(100, 10, 90000), "kept": kept})
	q := openDB(t)
	env.Refused = func(acct string, since int64) int64 {
		at, err := db.LimitRefusedSince(q, acct, since)
		if err != nil {
			t.Fatal(err)
		}
		return at
	}
	u := &UsageAdapter{Env: env, Q: q}
	l := &Launcher{Q: q, Home: env.Home, Ports: LaunchPorts{Usage: u}}
	limit := func(acct, payload string, at int64) {
		t.Helper()
		if _, err := q.Exec("INSERT INTO events(ts, agent, account, kind, payload) VALUES(?, 'w', ?, 'StopFailure', ?)", at, acct, payload); err != nil {
			t.Fatal(err)
		}
	}
	limit("a", `{"error": "rate_limit", "limit": "rate_limit"}`, usageNow-60) // before the reading
	limit("a", `{"error": "rate_limit", "error_code": "credits_required"}`, usageNow-1)
	if got := u.PickAccount([]string{"a"}, ""); got != "a" || l.wallOf("a", "w", measured) != nil {
		t.Fatalf("a refusal before the reading, or for credits, is no wall: %q %+v", got, l.wallOf("a", "w", measured))
	}
	limit("kept", `{"error": "rate_limit", "limit": "rate_limit"}`, usageNow-60)
	if l.wallOf("kept", "w", measured) == nil {
		t.Fatal("figures older than the refusal, read again after it, are no newer reading")
	}
	limit("a", `{"error": "rate_limit", "limit": "rate_limit"}`, usageNow-2)
	w := l.wallOf("a", "w", measured)
	if w == nil || w.Window != "5h" || w.Pct != 100 || w.Reset != usageNow+3600 || w.IsLong {
		t.Fatalf("the wall: %+v", w)
	}
	if got := u.PickAccount([]string{"a"}, ""); got != "" || u.Admit("a", "w", "claude", "").Fits {
		t.Fatalf("picked %q", got)
	}
	env.Now = func() float64 { return float64(usageNow + 3600) }
	if w := l.wallOf("a", "w", measured); w != nil {
		t.Fatalf("after the reset: %+v", w)
	}
	// A reading at 100% that went stale is still the wall until its reset, for the wait as for the pick.
	env.Now = func() float64 { return float64(usageNow + 1800) }
	if w := l.wallOf("old", "w", measured); w == nil || w.Reset != usageNow+3600 || u.Admit("old", "w", "claude", "").Fits {
		t.Fatalf("a stale reading at the wall: %+v", w)
	}
}

// The week's line an account is left at comes with its reading: under the fast policy, its limit.
func TestTheUsageAdapterCarriesTheWeekLineOfTheUsagePolicy(t *testing.T) {
	env := usageHome(t, map[string]map[string]any{"a": liveAccount(10, 99, 3600)})
	u := &UsageAdapter{Env: env, Q: openDB(t)}
	if got := u.Read("a").WeekLine; got != states.MoveBeforeWeekPct {
		t.Fatalf("pace keeps the last of the week: %d", got)
	}
	env.Config = func() usage.Config { return usage.Config{config.UsagePolicy.Name: config.PolicyFast} }
	if got := u.ReadAs("a", "x").WeekLine; got != states.WeekWallPct {
		t.Fatalf("fast runs the week to its limit: %d", got)
	}
}

// countingQ counts the reads a Q is asked.
type countingQ struct {
	db.Q
	queries int
}

func (c *countingQ) Query(query string, args ...any) (*sql.Rows, error) {
	c.queries++
	return c.Q.Query(query, args...) //nolint:gocritic
}

func (c *countingQ) QueryRow(query string, args ...any) *sql.Row {
	c.queries++
	return c.Q.QueryRow(query, args...) //nolint:gocritic
}

func TestAScopedUsageAdapterReadsEveryAccountsLoadOnceForAllItsAgents(t *testing.T) {
	env := usageHome(t, map[string]map[string]any{"soon": liveAccount(50, 10, 3600)})
	base := openDB(t)
	if err := sessiontest.Set(base, "w1", states.Running, 0, ""); err != nil {
		t.Fatal(err)
	}
	if err := db.SetAccount(base, "w1", "soon", ""); err != nil {
		t.Fatal(err)
	}
	asks := func(u *UsageAdapter, q *countingQ) int {
		for _, a := range []string{"w1", "idle1", "idle2", "idle3", "idle4"} {
			u.StartFit("soon", a)
		}
		return q.queries
	}
	each := &countingQ{Q: base}
	perAsk := asks(&UsageAdapter{Env: env, Q: each}, each)
	scopedQ := &countingQ{Q: base}
	scoped := (&UsageAdapter{Env: env, Q: scopedQ}).Scoped()
	got := asks(scoped, scopedQ)
	once := &countingQ{Q: base}
	(&UsageAdapter{Env: env, Q: once}).Scoped().StartFit("soon", "idle1")
	if got != once.queries || got >= perAsk {
		t.Fatalf("scoped asks read %d times, one ask reads %d, unscoped asks read %d", got, once.queries, perAsk)
	}
}
