package usagepoll

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/kit/timefmt"
)

// Reader is what a poll asks the CLI.
type Reader interface {
	Read(ctx context.Context, acct string) (r *usage.Reading, authFailed bool)
	// Local is whether reading acct only looks at its CLI's own files here (Meter.Local): free, and nil means no turn yet, not a failure.
	Local(acct string) bool
}

// State is where a Poller keeps what it knows of each account, and how it earns one back with a real turn: the board on the master
// (Board), memory on a runner, which has no board.
type State interface {
	// Accounts is the accounts to poll.
	Accounts() []string
	// Status is what is held of the account: its newest reading, and whether its vendor reports usage at all.
	Status(acct string) *usage.AccountStatus
	// TurnSince is whether a turn was taken on the account at or after at.
	TurnSince(acct string, at int64) bool
	// Asked is whether the founder asked to read the account now (AskRead); Answered drops the ask.
	Asked(acct string) bool
	Answered(acct string)
	// Next is the unix second the account may be asked from; an error reads as not yet.
	Next(acct string) (int64, error)
	SetNext(acct string, at int64)
	// Fails is how many reads of the account failed in a row; 0 forgets them.
	Fails(acct string) int64
	SetFails(acct string, n int64)
	// Pinged is the reset of the account's window labelled label that a real turn was spent past, 0 for none.
	Pinged(acct, label string) int64
	SetPinged(acct, label string, reset int64)
	LoggedIn(acct string) bool
	// Recover earns an account back, why it needs it, with one real turn and records the reading itself.
	Recover(ctx context.Context, acct string, why Lost) (ok bool, msg string)
	Record(r *usage.Reading)
}

// Lost is why a Poller asks State.Recover for a real turn.
type Lost int

const (
	// Unreadable: the CLI gave no reading, and did not say its login was refused.
	Unreadable Lost = iota
	// Refused: the CLI said its login was refused.
	Refused
	// WindowEnded: a window held as ended may need a turn to roll over.
	WindowEnded
)

// Poller asks the accounts that are due for a reading, one success at a time.
type Poller struct {
	State State
	Meter Reader
	// Now is unix seconds; nil is the wall clock.
	Now func() int64
	Log func(format string, args ...any)

	running  atomic.Bool
	inFlight sync.WaitGroup
}

func (p *Poller) logf(format string, args ...any) {
	if p.Log != nil {
		p.Log(format, args...)
	}
}

func (p *Poller) now() int64 {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now().Unix()
}

// Start runs a Tick in the background unless one still runs, and returns at once: a reading is a CLI process and a network round trip
// (seconds; a recovery's real turn, minutes), which the daemon's loop does not wait on. Its decisions read the readings recorded by then.
func (p *Poller) Start(ctx context.Context) (started bool) {
	if !p.running.CompareAndSwap(false, true) {
		return false
	}
	p.inFlight.Add(1)
	go func() {
		defer p.inFlight.Done()
		defer p.running.Store(false)
		p.Tick(ctx)
	}()
	return true
}

// Wait returns once the read Start began has ended: the daemon closes the database only after.
func (p *Poller) Wait() { p.inFlight.Wait() }

// Tick asks at most one account for a reading that succeeds. An account the founder asked to read (AskRead) goes first, then the oldest
// reading: with one success per tick a fixed order let the accounts early in the list take every slot whenever ticks ran slow, and the
// rest went unread and were refused work as stale. A failing account keeps its own cursor moving and is backed off exponentially, so it
// costs less of the tick the longer it keeps failing. One read from this machine's own files (Reading.Said) starts no process, so it does
// not take the tick's one success.
func (p *Poller) Tick(ctx context.Context) {
	now := p.now()
	accts := append([]string(nil), p.State.Accounts()...)
	at := map[string]int64{}
	asked := map[string]bool{}
	for _, a := range accts {
		if s := p.State.Status(a).Short.At; s != nil {
			at[a] = *s
		}
		asked[a] = p.State.Asked(a)
	}
	sort.SliceStable(accts, func(i, j int) bool {
		if asked[accts[i]] != asked[accts[j]] {
			return asked[accts[i]]
		}
		return at[accts[i]] < at[accts[j]]
	})
	for _, a := range accts {
		if ctx.Err() != nil || p.pollAccount(ctx, a, now) {
			return
		}
	}
}

// Due is why this account's limits need asking about, "" when they do not. The figures move when a turn is taken and at no
// other time, and a turn is something the hooks already record; an account nobody works on is asked only when its cadence comes round.
func (p *Poller) Due(acct string, st *usage.AccountStatus, now int64) string {
	if !st.Exists || st.Short.At == nil {
		return "no reading yet"
	}
	if age := now - *st.Short.At; age >= states.UsageMaxAgeS {
		return "last read " + timefmt.Ago(age) + " ago"
	}
	for _, w := range []usage.AcctWindow{st.Short, st.Long} {
		if w.Reset != 0 && w.Reset <= now {
			return "its " + w.Label() + " window has ended"
		}
	}
	if p.State.TurnSince(acct, *st.Short.At) {
		return "a turn since the last reading"
	}
	return ""
}

// backoff waits the account out longer after each failure in a row; why, when known, is what the failure said.
func (p *Poller) backoff(acct string, now int64, why string) {
	streak := p.State.Fails(acct) + 1
	wait := int64(states.UsagePollS)
	for i := int64(1); i < streak && wait < states.UsageFailBackoffCapS; i++ {
		wait *= 2
	}
	wait = min(wait, states.UsageFailBackoffCapS)
	p.State.SetFails(acct, streak)
	p.State.SetNext(acct, now+wait)
	if why != "" {
		why = ": " + why
	}
	p.logf("  usage: %s: could not ask (next try in %ds)%s", acct, wait, why)
}

func (p *Poller) succeeded(acct string, now int64) {
	p.State.SetFails(acct, 0)
	p.State.SetNext(acct, now+states.UsagePollS)
}

// EndedWindow is the (label, reset) whose end is worth a real turn, ok false when none. A window the fresh reading still reports
// exhausted has not reset, whatever the older figure said, and a turn on it is the spend the wall exists to stop.
func EndedWindow(st *usage.AccountStatus, r *usage.Reading, now int64) (label string, reset int64, ok bool) {
	fresh := map[int]usage.ReadingWindow{}
	for _, w := range r.Windows {
		fresh[w.Minutes] = w
	}
	for _, held := range []usage.AcctWindow{st.Short, st.Long} {
		if held.Reset == 0 || held.Reset > now {
			continue
		}
		if w, has := fresh[held.Minutes]; has && w.Pct != nil && *w.Pct >= usage.ShortBlock && (w.Reset == 0 || w.Reset > now) {
			continue
		}
		return held.Label(), held.Reset, true
	}
	return "", 0, false
}

// pollAccount is one account's turn; true when it took the tick's one successful reading.
func (p *Poller) pollAccount(ctx context.Context, acct string, now int64) bool {
	asked := p.State.Asked(acct)
	cur, err := p.State.Next(acct)
	backedOff := err != nil || now < cur
	if asked {
		// A read cut short by the daemon stopping is not an answer: the ask waits for the next start.
		defer func() {
			if ctx.Err() == nil {
				p.State.Answered(acct)
			}
		}()
	} else if backedOff {
		return false
	}
	st := p.State.Status(acct)
	if st.Unmetered {
		return false
	}
	why := "asked from the app"
	if !asked {
		why = p.Due(acct, st, now)
	}
	if why == "" {
		return false
	}
	if !p.State.LoggedIn(acct) {
		p.State.SetNext(acct, now+states.LoginCheckCooldownS)
		return false
	}
	// The CLI renews its own token when it starts, so there is no separate renewal step. A reading it cannot give is a dead token until
	// a real turn says otherwise (the turn is what makes the CLI renew).
	r, refused := p.Meter.Read(ctx, acct)
	if r == nil && p.Meter.Local(acct) {
		// No turn has written its figures here yet: nothing failed, and no turn can make them appear sooner. The cadence is left as it
		// was, so the next tick looks again and takes the figures the first turn writes.
		if p.State.Fails(acct) != 0 {
			p.State.SetFails(acct, 0)
		}
		return false
	}
	if r == nil {
		// The real turn waits out the backoff, so pressing retry on a failing account does not spend one per press.
		if backedOff {
			p.backoff(acct, now, "")
			return false
		}
		lost := Unreadable
		if refused {
			lost = Refused
		}
		ok, msg := p.State.Recover(ctx, acct, lost)
		if ok {
			p.succeeded(acct, now)
			p.logf("  usage: %s", msg)
			return true
		}
		p.backoff(acct, now, msg)
		return false
	}
	if label, reset, ended := EndedWindow(st, r, now); ended && p.State.Pinged(acct, label) != reset {
		// A stale reading can still report success right up to the boundary, and nothing else forces the account to roll over: spend
		// the same real turn a dead token gets. A refusal is not a failure of this poll, the reading just fetched stands. Once per
		// reset, so a server that keeps naming the old one does not get a turn on every poll.
		ok, msg := p.State.Recover(ctx, acct, WindowEnded)
		if ok {
			p.State.SetPinged(acct, label, reset)
			p.succeeded(acct, now)
			p.logf("  usage: %s", msg)
			return true
		}
		p.logf("  usage: %s: the turn past the reset did not run: %s", acct, msg)
	}
	p.succeeded(acct, now)
	p.State.Record(r)
	p.logf("  usage: %s: %s - %s", acct, why, Describe(r))
	return r.Said == 0
}

// Describe is the reading as one line for a log: each window by length, shortest first, then each model's own.
func Describe(r *usage.Reading) string {
	ws := append([]usage.ReadingWindow(nil), r.Windows...)
	sort.SliceStable(ws, func(i, j int) bool { return ws[i].Minutes < ws[j].Minutes })
	var parts []string
	figure := func(label string, pct *int) string {
		if pct == nil {
			return label + " ?"
		}
		return fmt.Sprintf("%s %d%%", label, *pct)
	}
	for _, w := range ws {
		parts = append(parts, figure(usage.WindowLabel(w.Minutes), w.Pct))
	}
	for _, m := range r.Models {
		parts = append(parts, figure(m.Name+" "+usage.WindowLabel(m.Minutes), m.Pct))
	}
	return strings.Join(parts, " ")
}
