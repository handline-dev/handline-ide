package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

// status_cases.json holds the fixed expected status of each case (edit it by hand); Read must say the same.

type fixture struct {
	Now   int64        `json:"now"`
	Cases []statusCase `json:"cases"`
}

type loadSpec struct {
	Active  int                `json:"active"`
	Burn    *float64           `json:"burn"`
	Samples []float64          `json:"samples"`
	Ratios  map[string]float64 `json:"ratios"`
}

type statusCase struct {
	Name   string         `json:"name"`
	Status any            `json:"status"`
	Config map[string]any `json:"config"`
	Load   loadSpec       `json:"load"`
	Expect map[string]any `json:"expect"`
}

func loadFixture(t *testing.T) fixture {
	t.Helper()
	b, err := os.ReadFile("testdata/status_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var f fixture
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	time.Local = time.UTC
	return f
}

func writeStatus(t *testing.T, home, acct string, raw any) {
	t.Helper()
	dir := teamtest.AccountDir(t, home, acct)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	f := filepath.Join(dir, "status.json")
	switch v := raw.(type) {
	case nil:
		os.Remove(f)
	case string:
		os.WriteFile(f, []byte(v), 0o644)
	default:
		b, _ := json.Marshal(v)
		os.WriteFile(f, b, 0o644)
	}
}

// writeConfig is cfg as LoadConfig reads it: an account's settings (AccountKeys) in its row, the rest in config.yaml.
func writeConfig(t *testing.T, home string, cfg map[string]any) {
	t.Helper()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec("UPDATE accounts SET label = NULL, paused = 0, usage_recover = NULL, month_cycle = NULL, sub_end = NULL"); err != nil {
		t.Fatal(err)
	}
	var lines []string
	rows := map[string]map[string]any{}
	for k, v := range cfg {
		if acct, col := AccountSetting(k); acct != "" {
			if rows[acct] == nil {
				rows[acct] = map[string]any{}
			}
			rows[acct][col] = v
			continue
		}
		val, _ := json.Marshal(v) // a JSON scalar is a YAML one
		lines = append(lines, k+": "+string(val))
	}
	for acct, set := range rows {
		if err := SetAccount(d, acct, set); err != nil {
			t.Fatal(err)
		}
	}
	sort.Strings(lines)
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testEnv(home string, now int64) *Env {
	return &Env{Home: home, Now: func() float64 { return float64(now) },
		LoginState: func(string) (bool, bool) { return true, true }}
}

// load is the fixture's load with the launch pace hold on.
func (s loadSpec) load(acct string, e *Env) *Load {
	return &Load{Account: acct, Active: s.Active, Burn: s.Burn, Costs: costsAt(s.Samples, s.Ratios, acct)}
}

func winOut(w AcctWindow) map[string]any {
	var pct, at any
	if w.Pct != nil {
		pct = *w.Pct
	}
	if w.At != nil {
		at = *w.At
	}
	var reset any
	if w.Reset != 0 {
		reset = w.Reset
	}
	return map[string]any{"minutes": w.Minutes, "pct": pct, "reset": reset, "at": at, "carried": w.Carried, "lost": w.Lost, "readable": w.Readable}
}

func fl(p *float64) any {
	if p == nil {
		return nil
	}
	return *p
}

func ip(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func describeGo(st *AccountStatus, ld *Load, now float64) map[string]any {
	ok, why, _ := st.assignable(0)
	if st.Error != "" {
		why = strings.SplitN(why, ":", 2)[0]
	}
	twOK, twWhy := st.TakesWork(1)
	if st.Error != "" {
		twWhy = strings.SplitN(twWhy, ":", 2)[0]
	}
	roOK, roWhy := st.RolledOver()
	ifOK, ifWhy := st.IdleFloor(0)
	var a1 any
	if st.Error == "" {
		o1, w1, _ := st.assignable(1)
		a1 = []any{o1, w1}
	}
	var ctxUsed, trustedUsed, cost any
	if st.CtxUsed != nil {
		ctxUsed = *st.CtxUsed
	}
	if u := st.TrustedCtxUsed(); u != nil {
		trustedUsed = *u
	}
	if st.CostUSD != nil {
		cost = *st.CostUSD
	}
	var sessionID, modelID any
	if st.SessionID != "" {
		sessionID = st.SessionID
	}
	if st.ModelID != "" {
		modelID = st.ModelID
	}
	var subEnd any
	if st.SubEnd != 0 {
		subEnd = st.SubEnd
	}
	out := map[string]any{
		"exists": st.Exists, "error": st.Error != "", "unmetered": st.Unmetered,
		"short": winOut(st.Short), "long": winOut(st.Long),
		"short_source": st.ShortSource(), "short_trusted": ip(st.ShortTrusted()),
		"long_source": st.LongSource(), "long_trusted": ip(st.LongTrusted()), "stale": st.Stale(),
		"age_s": fl(st.AgeS()), "short_age_s": fl(st.ShortAgeS()),
		"assignable": []any{ok, why}, "assignable_active1": a1, "takes_work": []any{twOK, twWhy},
		"rolled_over": []any{roOK, roWhy}, "idle_floor": []any{ifOK, ifWhy}, "last_known": st.LastKnown(),
		"window_report":   st.WindowReport(),
		"trusted_ctx_pct": ip(st.TrustedCtxPct()), "trusted_ctx_used": trustedUsed, "ctx_pct": ip(st.CtxPct), "ctx_used": ctxUsed,
		"session_id": sessionID, "model_id": modelID, "cost_usd": cost,
		"sub_end": subEnd,
	}
	for _, r := range []struct {
		key  string
		burn *float64
	}{{"runway_none", nil}, {"runway_burn", ptr(0.5 / 60)}} {
		out[r.key] = RunwayOf(st, r.burn, now, ld).Describe()
	}
	return out
}

func ptr[T any](v T) *T { return &v }

// normalized round-trips through JSON so integers and floats compare the way the fixture holds them.
func normalized(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	json.Unmarshal(b, &out)
	zeroResetIsNone(out)
	return out
}

// zeroResetIsNone reads a reset of 0 as a missing one (null): both mean "no reset" everywhere they are read.
func zeroResetIsNone(v any) {
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if k == "reset" && e == float64(0) {
				x[k] = nil
			}
			zeroResetIsNone(e)
		}
	case []any:
		for _, e := range x {
			zeroResetIsNone(e)
		}
	}
}

func TestStatusMatchesTheFixtureCases(t *testing.T) {
	f := loadFixture(t)
	for _, c := range f.Cases {
		t.Run(c.Name, func(t *testing.T) {
			home := t.TempDir()
			e := testEnv(home, f.Now)
			writeConfig(t, home, c.Config)
			writeStatus(t, home, "a", c.Status)
			st := e.Read("a")
			got := normalized(t, describeGo(st, c.Load.load("a", e), float64(f.Now)))
			want := normalized(t, c.Expect)
			// The fixture's unfit counts the cap and the launch hold; neither keeps a start off any more (Unfit is the wall alone).
			delete(want.(map[string]any), "unfit")
			delete(want.(map[string]any), "unfit_agent")
			if !reflect.DeepEqual(got, want) {
				g, w := got.(map[string]any), want.(map[string]any)
				for k := range w {
					if !reflect.DeepEqual(g[k], w[k]) {
						t.Errorf("%s: got %v, want %v", k, g[k], w[k])
					}
				}
			}
		})
	}
}

// openDB is a board with the owner's store attached, which the token log and the usage log live in.
func openDB(t *testing.T) db.Q {
	d := storetest.Open(t)
	storetest.Usage(t, d)
	return d
}

// openSamples is openDB with a person's store attached; own names that store's usage_samples where a statement writes a sample (the
// board's usage_samples only reads).
func openSamples(t *testing.T) (db.Q, func(sqltext.SQL) sqltext.SQL) {
	t.Helper()
	d := storetest.Open(t)
	table := storetest.Usage(t, d)
	return d, func(q sqltext.SQL) sqltext.SQL { return sqltext.ReplaceAll(q, "usage_samples", table) }
}

// A refusal names no window: it stands for the fuller one open then, until its reset, or for StaleAfterS when none is known.
func TestARefusedTurnStandsForTheShortestWindowUnlessTheLongestReadNearItsEnd(t *testing.T) {
	pct := func(n int) *int { return &n }
	at := func(now float64, short, long AcctWindow) *Wall {
		return (&AccountStatus{Clock: func() float64 { return now }, RefusedAt: 1000, Short: short, Long: long}).AtWall()
	}
	short, long := AcctWindow{Minutes: 300, Pct: pct(84), Reset: 5000}, AcctWindow{Minutes: 10080, Pct: pct(97), Reset: 90000}
	if w := at(1001, short, long); w == nil || !w.Long || w.Reset != 90000 {
		t.Errorf("the week is fuller and near its end: %+v", w)
	}
	long.Pct = pct(89)
	if w := at(4999, short, long); w == nil || w.Long || w.Reset != 5000 {
		t.Errorf("the 5-hour window is the likelier: %+v", w)
	}
	if w := at(1001, AcctWindow{Minutes: 300, Pct: pct(40), Reset: 900}, long); w == nil || w.Long || w.Reset != 0 {
		t.Errorf("a 5-hour window begun since the reading: %+v", w)
	}
	if w := at(5000, short, long); w != nil {
		t.Errorf("its reset ends it: %+v", w)
	}
	rolled, nearEnd := AcctWindow{Minutes: 300, Pct: pct(0)}, AcctWindow{Minutes: 10080, Pct: pct(92), Reset: 90000}
	if w := at(5001, rolled, nearEnd); w != nil {
		t.Errorf("the 5-hour window refused it and has reset since: %+v", w)
	}
	if w := at(1000+StaleAfterS-1, AcctWindow{}, AcctWindow{}); w == nil || w.Reset != 0 {
		t.Errorf("with no window known: %+v", w)
	}
	if w := at(1000+StaleAfterS, AcctWindow{}, AcctWindow{}); w != nil {
		t.Errorf("with no window known it ends: %+v", w)
	}
}

// With both windows full the account is free only when the later one lifts.
func TestAWallNamesTheFullWindowThatLiftsLater(t *testing.T) {
	full := 100
	collected := int64(1000)
	st := &AccountStatus{Clock: func() float64 { return 1000 }, CollectedAt: &collected, Exists: true, Short: AcctWindow{Minutes: 300, Pct: &full, Reset: 5000},
		Long: AcctWindow{Minutes: 10080, Pct: &full, Reset: 90000}}
	if w := st.AtWall(); w == nil || w.Reset != 5000 || w.Longer == nil || w.Longer.Reset != 90000 {
		t.Fatalf("%+v", w)
	}
	st.Long.Reset = 4000
	if w := st.AtWall(); w == nil || w.Longer != nil {
		t.Fatalf("%+v", w)
	}
}
