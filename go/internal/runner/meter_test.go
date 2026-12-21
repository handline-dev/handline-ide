package runner

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/accounts/usagepoll"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

// fakeMeter reads each folder as readings says, refused when it has none unless it is unreadable; a turn sets the reading turned gives,
// when any, and fails when turnFails.
type fakeMeter struct {
	mu         sync.Mutex
	readings   map[string]*usage.Reading
	turned     map[string]*usage.Reading
	unreadable map[string]bool
	turnFails  bool
	asked    []string
	turns    []string
}

func (m *fakeMeter) Read(_ context.Context, acct string) (*usage.Reading, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.asked = append(m.asked, acct)
	r := m.readings[acct]
	return r, r == nil && !m.unreadable[acct]
}

func (m *fakeMeter) Local(string) bool { return false }

func (m *fakeMeter) RunModel(_ context.Context, acct, _, _ string) (bool, string, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.turns = append(m.turns, acct)
	if m.turnFails {
		return false, "the session did not open", ""
	}
	if r := m.turned[acct]; r != nil {
		m.readings[acct] = r
	}
	return true, "", ""
}

func (m *fakeMeter) took() (asked, turns []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	asked, turns, m.asked, m.turns = m.asked, m.turns, nil, nil
	return asked, turns
}

func meteredRunner(t *testing.T, logins map[string]string) (*Runner, *fakeMeter, string) {
	t.Helper()
	home := t.TempDir()
	for name, email := range logins {
		login(t, home, name, email)
	}
	m := &fakeMeter{readings: map[string]*usage.Reading{}, turned: map[string]*usage.Reading{}, unreadable: map[string]bool{}}
	return &Runner{cfg: Config{AccountsHome: home, Meter: m, Log: t.Logf}, meters: meters{home: home, meter: m}}, m, home
}

func login(t *testing.T, home, name, email string) {
	t.Helper()
	dir := filepath.Join(paths.AccountsDir(home), paths.Unregistered, name, ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"`+email+`"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fiveHour(acct string, pct int, reset int64) *usage.Reading {
	week := 10
	return &usage.Reading{Account: acct, At: time.Now().Unix(), Windows: []usage.ReadingWindow{
		{Minutes: 300, Pct: &pct, Reset: reset}, {Minutes: 10080, Pct: &week, Reset: time.Now().Unix() + 86400}}}
}

// due makes every folder askable now, as the cadence coming round does.
func (r *Runner) due() {
	r.meters.Lock()
	defer r.meters.Unlock()
	for _, e := range r.meters.by {
		e.next = 0
	}
}

// A runner's poller reads one folder a tick, the one read longest ago first, each again once its cadence comes round.
func TestARunnerReadsTheOldestFolderOneATime(t *testing.T) {
	r, m, _ := meteredRunner(t, map[string]string{"a": "a@example.com", "b": "b@example.com"})
	later := time.Now().Unix() + 3600
	m.readings["a"], m.readings["b"] = fiveHour("a", 1, later), fiveHour("b", 2, later)
	for range 3 {
		r.MeterOne(t.Context())
	}
	if asked, _ := m.took(); !slices.Equal(asked, []string{"a", "b"}) {
		t.Fatalf("asked %v, want each once, then none inside its cadence", asked)
	}
	r.meters.Lock()
	r.meters.by["a"].reading.At -= 100 // b is newer
	r.meters.Unlock()
	r.due()
	r.MeterOne(t.Context())
	if asked, _ := m.took(); !slices.Equal(asked, []string{"a"}) {
		t.Fatalf("asked %v, want the older a", asked)
	}
	if got, failed := r.reading("b", "b@example.com"); got == nil || *got.Windows[0].Pct != 2 || failed {
		t.Fatalf("b's reading on the wire %+v (refused %v)", got, failed)
	}
}

// A refused login gets one real turn and is marked refused when the read after it is too, backed off; a reading clears the mark.
func TestARunnersRefusedLoginGetsOneTurnThenIsMarked(t *testing.T) {
	r, m, _ := meteredRunner(t, map[string]string{"a": "a@example.com"})
	r.MeterOne(t.Context())
	if asked, turns := m.took(); len(asked) != 2 || len(turns) != 1 {
		t.Fatalf("asked %v, turns %v: want a read, one turn, a read", asked, turns)
	}
	if _, failed := r.reading("a", "a@example.com"); !failed {
		t.Fatal("still refused after a real turn is not marked")
	}
	r.MeterOne(t.Context())
	if asked, _ := m.took(); len(asked) != 0 {
		t.Fatalf("asked %v inside its backoff", asked)
	}
	m.turned["a"] = fiveHour("a", 5, time.Now().Unix()+3600)
	r.due()
	r.MeterOne(t.Context())
	if got, failed := r.reading("a", "a@example.com"); got == nil || failed {
		t.Fatalf("a turn that earned a reading leaves %+v, refused %v", got, failed)
	}
}

func TestRunnerCredentialRewriteClearsTheSameFoldersLoginFailure(t *testing.T) {
	const account, email = "named", "test@example.com"
	runner, _, home := meteredRunner(t, map[string]string{account: email})
	config, err := team.AccountConfigDir(home, account)
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(config, ".credentials.json")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	failed := time.Now().Add(-time.Minute)
	rewrite := func(at time.Time) {
		t.Helper()
		if err := os.Chtimes(marker, at, at); err != nil {
			t.Fatal(err)
		}
		(team.Accounts{Home: home}).CredentialChanged(account)
	}
	rewrite(failed.Add(-time.Second))
	runner.meters.noteLogin(account, loginRefused, failed)
	if _, refused := runner.reading(account, email); !refused {
		t.Fatal("the credential from before the failure hid the refusal")
	}
	rewrite(failed.Add(time.Second))
	if _, refused := runner.reading(account, email); refused {
		t.Fatal("rewriting the credential did not clear the refusal")
	}
	runner.meters.noteLogin(account, loginRefused, failed)
	if _, refused := runner.reading(account, email); refused {
		t.Fatal("replaying the same failure restored the refusal")
	}
}

// A window held as ended earns one real turn per reset.
func TestARunnersEndedWindowEarnsOneTurnPerReset(t *testing.T) {
	r, m, _ := meteredRunner(t, map[string]string{"a": "a@example.com"})
	ended := time.Now().Unix() - 10
	m.readings["a"] = fiveHour("a", 90, ended)
	r.MeterOne(t.Context())
	m.readings["a"] = fiveHour("a", 0, ended+18000)
	for range 2 {
		r.due()
		r.MeterOne(t.Context())
	}
	if _, turns := m.took(); len(turns) != 1 {
		t.Fatalf("turns %v, want one for the ended window", turns)
	}
}

// Once the master names the folders to read, only those are read; a folder logged in as another email starts again.
func TestARunnerReadsOnlyTheFoldersTheMasterNamed(t *testing.T) {
	r, m, home := meteredRunner(t, map[string]string{"a": "a@example.com", "b": "b@example.com"})
	later := time.Now().Unix() + 3600
	m.readings["a"], m.readings["b"] = fiveHour("a", 1, later), fiveHour("b", 2, later)
	r.keepMeter([]any{"b"})
	r.MeterOne(t.Context())
	r.due()
	r.MeterOne(t.Context())
	if asked, _ := m.took(); !slices.Equal(asked, []string{"b", "b"}) {
		t.Fatalf("asked %v, want b alone", asked)
	}
	r.keepMeter([]any{})
	r.due()
	r.MeterOne(t.Context())
	if asked, _ := m.took(); len(asked) != 0 {
		t.Fatalf("asked %v when told to read none", asked)
	}
	r.keepMeter(nil)
	login(t, home, "b", "c@example.com")
	if got, _ := r.reading("b", "b@example.com"); got == nil {
		t.Fatal("b's reading is gone before it was read again")
	}
	r.MeterOne(t.Context())
	if got, _ := r.reading("b", "c@example.com"); got != nil {
		t.Fatalf("b, logged in as another email, kept the old reading %+v", got)
	}
}

// A read that failed with no refusal spends no turn; a refused login whose turn does not run is marked refused.
func TestARunnerSpendsATurnOnlyOnARefusedLogin(t *testing.T) {
	r, m, _ := meteredRunner(t, map[string]string{"a": "a@example.com", "b": "b@example.com"})
	m.unreadable["a"], m.turnFails = true, true
	r.MeterOne(t.Context())
	if asked, turns := m.took(); !slices.Equal(asked, []string{"a", "b"}) || !slices.Equal(turns, []string{"b"}) {
		t.Fatalf("asked %v, turns %v: want no turn on the unreadable a, one on the refused b", asked, turns)
	}
	if _, failed := r.reading("a", "a@example.com"); failed {
		t.Fatal("an unreadable login is marked refused")
	}
	if _, failed := r.reading("b", "b@example.com"); !failed {
		t.Fatal("a refused login whose turn did not run is not marked")
	}
}

// A login of another vendor than Claude earns no turn: the turn is Claude's.
func TestARunnerSpendsNoTurnOnAnotherVendorsAccount(t *testing.T) {
	r, m, home := meteredRunner(t, nil)
	dir := filepath.Join(paths.AccountsDir(home), paths.Unregistered, "cx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vendor"), []byte("codex\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if ok, _ := r.meters.Recover(t.Context(), "cx", usagepoll.WindowEnded); ok {
		t.Fatal("recovered")
	}
	if _, turns := m.took(); len(turns) != 0 {
		t.Fatalf("turns %v", turns)
	}
}

// A folder the master names asked to read is read at once, inside its cadence, and once per ask.
func TestARunnerReadsAFolderTheMasterSaysWasAskedOncePerAsk(t *testing.T) {
	r, m, _ := meteredRunner(t, map[string]string{"a": "a@example.com"})
	m.readings["a"] = fiveHour("a", 1, time.Now().Unix()+3600)
	r.MeterOne(t.Context())
	m.took()
	r.keepAsks(map[string]any{"a": float64(100)})
	r.MeterOne(t.Context())
	r.MeterOne(t.Context())
	if asked, _ := m.took(); !slices.Equal(asked, []string{"a"}) {
		t.Fatalf("asked %v, want one read for the ask", asked)
	}
	r.keepAsks(map[string]any{"a": float64(200)})
	r.MeterOne(t.Context())
	if asked, _ := m.took(); !slices.Equal(asked, []string{"a"}) {
		t.Fatalf("asked %v, want one read for the second ask", asked)
	}
}
