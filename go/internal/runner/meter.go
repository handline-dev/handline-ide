package runner

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/accounts/usagepoll"
	"github.com/handline/handline/go/data/team"
)

// Meter asks an account's CLI for its plan limits, and spends one real turn on it (usagepoll.Meter): only this machine holds the logins
// of its accounts, so only it can read them.
type Meter interface {
	Read(ctx context.Context, acct string) (r *usage.Reading, authFailed bool)
	Local(acct string) bool
	RunModel(ctx context.Context, acct, prompt, model string) (ok bool, out, errType string)
}

// The one real turn that earns a refused login back, as the master spends it (lifecycle.RecoverPrompt, RecoverModel).
const (
	recoverPrompt = "hi"
	recoverModel  = "haiku"
)

// metered is what this runner knows of one account folder's limits, while it is logged in as email: its newest reading, whether its
// login was refused even after a real turn, when to ask next and how many asks failed in a row, and the window resets a real turn was
// spent past. Kept in memory: a runner has no board.
type metered struct {
	email       string
	reading     *usage.Reading
	loginAt     time.Time
	loginFailed bool
	next, fails int64
	pinged      map[string]int64
}

// meters is the runner's usagepoll.State: the account folders it reads, by name.
type meters struct {
	sync.Mutex
	home  string // whose account folders: Config.AccountsHome
	meter Meter
	by    map[string]*metered
	// only is the folders the master's last heartbeat answer named for this machine to read (nodes.Registry.meterFolders); nil when
	// it named none (an older master): every folder.
	only []string
	// asks is, by folder, when the master's last heartbeat answer said a person asked to read it; answered is the ask each folder's
	// last read answered, so an ask is read once whatever the two clocks say.
	asks, answered map[string]int64
	// reading is, by folder, the ask a read under way answers (Asked to Answered): a newer ask told meanwhile is read again.
	reading map[string]int64
}

var _ usagepoll.State = (*meters)(nil)

const (
	loginRefused = true
	loginGood    = false
)

// meter reads one due account every BeatEvery: the heartbeat after it carries the reading.
func (r *Runner) meter() {
	defer r.wg.Done()
	// Out of r.wg: a close does not wait on the CLI's run.
	go team.KeepModelLists(r.cfg.AccountsHome, func() []string { return loggedIn(r.cfg.AccountsHome) }, r.stop, r.cfg.Log)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	tick := time.NewTicker(BeatEvery)
	defer tick.Stop()
	for {
		select {
		case <-r.stop:
			return
		case <-tick.C:
		}
		r.MeterOne(ctx)
	}
}

// MeterOne is one tick of the usage poller (usagepoll.Poller) over this machine's account folders.
func (r *Runner) MeterOne(ctx context.Context) {
	if r.cfg.Meter == nil {
		return
	}
	p := &usagepoll.Poller{State: &r.meters, Meter: r.cfg.Meter, Log: func(format string, args ...any) { r.cfg.Log("runner:"+format, args...) }}
	p.Tick(ctx)
}

// keepMeter keeps the account folders a heartbeat's answer named for this machine to read; an answer naming none (an older master)
// leaves every folder read.
func (r *Runner) keepMeter(raw any) {
	list, ok := raw.([]any)
	var only []string
	for _, v := range list {
		if f, _ := v.(string); f != "" {
			only = append(only, f)
		}
	}
	if ok && only == nil {
		only = []string{}
	}
	r.meters.Lock()
	r.meters.only = only
	r.meters.Unlock()
}

// keepAsks keeps the folders a heartbeat's answer named asked to be read now, with when.
func (r *Runner) keepAsks(raw any) {
	got, _ := raw.(map[string]any)
	asks := map[string]int64{}
	for f, v := range got {
		if at, ok := v.(float64); ok && at > 0 {
			asks[f] = int64(at)
		}
	}
	r.meters.Lock()
	r.meters.asks = asks
	r.meters.Unlock()
}

// held is the folder's entry; the caller holds the lock.
func (m *meters) held(acct string) *metered {
	if m.by == nil {
		m.by = map[string]*metered{}
	}
	e := m.by[acct]
	if e == nil {
		e = &metered{}
		m.by[acct] = e
	}
	return e
}

// Accounts is the logged-in folders the master left this machine to read. A folder logged in as another email than before starts
// again: nothing known of it.
func (m *meters) Accounts() []string {
	m.Lock()
	only := m.only
	m.Unlock()
	var out []string
	for _, a := range LoggedInAccounts(m.home) {
		if only != nil && !slices.Contains(only, a.Name) {
			continue
		}
		m.Lock()
		if e := m.held(a.Name); e.email != a.Email {
			m.by[a.Name] = &metered{email: a.Email, loginAt: e.loginAt, loginFailed: e.loginFailed}
		}
		m.Unlock()
		out = append(out, a.Name)
	}
	return out
}

// Status is the folder's newest reading as the poller judges it: its shortest and longest window.
func (m *meters) Status(acct string) *usage.AccountStatus {
	m.Lock()
	defer m.Unlock()
	st := &usage.AccountStatus{Account: acct}
	rd := m.held(acct).reading
	if rd == nil || len(rd.Windows) == 0 {
		return st
	}
	ws := slices.Clone(rd.Windows)
	slices.SortStableFunc(ws, func(a, b usage.ReadingWindow) int { return a.Minutes - b.Minutes })
	window := func(w usage.ReadingWindow) usage.AcctWindow {
		at := rd.At
		return usage.AcctWindow{Minutes: w.Minutes, Pct: w.Pct, Reset: w.Reset, At: &at, Readable: true}
	}
	st.Exists, st.Short, st.Long = true, window(ws[0]), window(ws[len(ws)-1])
	return st
}

// TurnSince is always true: a runner keeps no record of the turns taken, so each cadence may have had one.
func (m *meters) TurnSince(string, int64) bool { return true }

// Asked is whether the master named the folder asked to be read and no read here answered that ask yet.
func (m *meters) Asked(acct string) bool {
	m.Lock()
	defer m.Unlock()
	at := m.asks[acct]
	if at == 0 || m.answered[acct] == at {
		return false
	}
	if m.reading == nil {
		m.reading = map[string]int64{}
	}
	m.reading[acct] = at
	return true
}

func (m *meters) Answered(acct string) {
	m.Lock()
	defer m.Unlock()
	if m.answered == nil {
		m.answered = map[string]int64{}
	}
	m.answered[acct] = m.reading[acct]
}

func (m *meters) Next(acct string) (int64, error) {
	m.Lock()
	defer m.Unlock()
	return m.held(acct).next, nil
}

func (m *meters) SetNext(acct string, at int64) {
	m.Lock()
	defer m.Unlock()
	m.held(acct).next = at
}

func (m *meters) Fails(acct string) int64 {
	m.Lock()
	defer m.Unlock()
	return m.held(acct).fails
}

func (m *meters) SetFails(acct string, n int64) {
	m.Lock()
	defer m.Unlock()
	m.held(acct).fails = n
}

func (m *meters) Pinged(acct, label string) int64 {
	m.Lock()
	defer m.Unlock()
	return m.held(acct).pinged[label]
}

func (m *meters) SetPinged(acct, label string, reset int64) {
	m.Lock()
	defer m.Unlock()
	e := m.held(acct)
	if e.pinged == nil {
		e.pinged = map[string]int64{}
	}
	e.pinged[label] = reset
}

// LoggedIn is true: Accounts lists logged-in folders only.
func (m *meters) LoggedIn(string) bool { return true }

// Recover spends one real turn on a refused login or an ended window, which makes the CLI renew its token or roll the window over, and
// asks again; a read that failed with no refusal is only backed off, and another vendor's account than Claude's takes no such turn. A refused login whose turn did not run, or that is still refused
// after it, is marked so until a reading comes.
func (m *meters) Recover(ctx context.Context, acct string, why usagepoll.Lost) (bool, string) {
	if why == usagepoll.Unreadable {
		return false, ""
	}
	if v := team.AccountVendor(m.home, acct); v != team.DefaultVendor {
		return false, "a " + v + " account takes none"
	}
	mark := func() {
		if why == usagepoll.Refused {
			m.noteLogin(acct, loginRefused, time.Now())
		}
	}
	if ok, out, _ := m.meter.RunModel(ctx, acct, recoverPrompt, recoverModel); !ok {
		mark()
		return false, "the turn that renews its login did not run: " + out
	}
	rd, refused := m.meter.Read(ctx, acct)
	if rd == nil {
		if refused {
			mark()
			return false, "its login was still refused after a real turn"
		}
		return false, "still unreadable after a real turn"
	}
	m.Record(rd)
	return true, acct + ": recovered - " + usagepoll.Describe(rd)
}

func (m *meters) Record(rd *usage.Reading) {
	m.Lock()
	defer m.Unlock()
	e := m.held(rd.Account)
	e.reading, e.loginAt, e.loginFailed = rd, time.Now(), false
}

// noteLogin keeps the newest evidence on the runner's clock, even when a hook is replayed from disk.
func (m *meters) noteLogin(acct string, failed bool, at time.Time) (recovered bool) {
	m.Lock()
	defer m.Unlock()
	entry := m.held(acct)
	if !at.Before(entry.loginAt) {
		recovered = entry.loginFailed && !failed
		entry.loginAt, entry.loginFailed = at, failed
	}
	return recovered
}

// reading is the account folder's newest reading while logged in as email, on the wire, and whether its login was refused.
func (r *Runner) reading(name, email string) (*BeatReading, bool) {
	meters := &r.meters
	meters.Lock()
	entry := meters.by[name]
	if entry == nil {
		meters.Unlock()
		return nil, false
	}
	failed, observed := entry.loginFailed, entry.loginAt
	var reading *usage.Reading
	if entry.email == email {
		reading = entry.reading
	}
	meters.Unlock()
	if failed && (team.Accounts{Home: meters.home}).CredentialWrittenAfter(name, observed) {
		meters.Lock()
		entry = meters.held(name)
		if entry.loginAt.Equal(observed) {
			entry.loginAt, entry.loginFailed = time.Now(), false
		}
		failed = entry.loginFailed
		meters.Unlock()
	}
	if reading == nil {
		return nil, failed
	}
	now := time.Now().Unix()
	out := &BeatReading{AgeS: max(0, now-reading.At), Plan: reading.Plan}
	if reading.Said != 0 {
		said := max(0, now-reading.Said)
		out.SaidAgeS = &said
	}
	for _, w := range reading.Windows {
		out.Windows = append(out.Windows, BeatWindow{Minutes: w.Minutes, Pct: w.Pct, Reset: w.Reset})
	}
	if x := reading.Extra; x != nil {
		out.Extra = &BeatExtra{On: x.On, Cap: x.Cap, Spent: x.Spent, Currency: x.Currency}
	}
	return out, failed
}
