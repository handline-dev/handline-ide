package usagepoll

import (
	"context"
	"strconv"
	"strings"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

// Board is the master's State: readings in the accounts' status files, the cadence and the backoff in the board's cursors and meta.
type Board struct {
	DB   db.Q
	Env  *usage.Env
	Home string
	// Recoverer earns a dead or ended account back with one real turn and records the reading itself (lifecycle.Recoverer.Recover).
	Recoverer func(acct string) (ok bool, msg string)
	Login     func(acct string) bool
	// List lists the account names; nil is every directory under Home/accounts.
	List func() []string
	Log  func(format string, args ...any)
}

var _ State = (*Board)(nil)

func (b *Board) logf(format string, args ...any) {
	if b.Log != nil {
		b.Log(format, args...)
	}
}

func (b *Board) Accounts() []string {
	if b.List != nil {
		return b.List()
	}
	return paths.ListAccounts(b.Home)
}

func (b *Board) Status(acct string) *usage.AccountStatus { return b.Env.Read(acct) }

// TurnSince is always true for an account whose limits each machine keeps its own figures of: the reading held may be another machine's,
// and one read after a turn here does not hold that turn.
func (b *Board) TurnSince(acct string, at int64) bool {
	if team.LocalLimits(team.AccountVendor(b.Home, acct)) {
		return true
	}
	last, ok, err := db.LastAccountActivity(b.DB, acct)
	return err == nil && ok && last >= at
}

// readAskKey is the meta name of the founder's ask to read the account now; its value is when it was asked, for a reader of the table.
func readAskKey(acct string) string { return "usage-read-now:" + acct }

// AskRead is account.read_usage: read the account at the next tick. Asks before that read ends are one.
func AskRead(q db.Q, acct string, at int64) error {
	return db.SetMeta(q, readAskKey(acct), strconv.FormatInt(at, 10))
}

// AskedAt is when the account was asked to be read (AskRead), 0 when it is not: a runner that reads it is told so with its heartbeat.
func AskedAt(q db.Q, acct string) int64 {
	v, ok, err := db.Meta(q, readAskKey(acct))
	if err != nil || !ok {
		return 0
	}
	at, _ := strconv.ParseInt(v, 10, 64)
	return at
}

// AnsweredBy drops the ask to read the account when a reading taken at at, by another machine, answers it: one taken after the ask's
// second, as at is told in whole seconds of age.
func AnsweredBy(q db.Q, acct string, at int64) error {
	if asked := AskedAt(q, acct); asked == 0 || at <= asked {
		return nil
	}
	return db.ClearMeta(q, readAskKey(acct))
}

// Asked is an ask this machine can answer: one for an account not logged in here is left for the runner that reads it (AskedAt).
func (b *Board) Asked(acct string) bool {
	_, ok, err := db.Meta(b.DB, readAskKey(acct))
	return err == nil && ok && b.Login(acct)
}

func (b *Board) Answered(acct string) {
	if err := db.ClearMeta(b.DB, readAskKey(acct)); err != nil {
		b.logf("  usage: %s: could not clear the ask to read it: %v", acct, err)
	}
}

func (b *Board) Next(acct string) (int64, error) { return db.Cursor(b.DB, "usage-poll:"+acct) }

func (b *Board) SetNext(acct string, at int64) { _ = db.SetCursor(b.DB, "usage-poll:"+acct, at) }

func (b *Board) Fails(acct string) int64 {
	v, _, err := db.Meta(b.DB, "usage-fail:"+acct)
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}

func (b *Board) SetFails(acct string, n int64) {
	if n == 0 {
		_ = db.ClearMeta(b.DB, "usage-fail:"+acct)
		return
	}
	_ = db.SetMeta(b.DB, "usage-fail:"+acct, strconv.FormatInt(n, 10))
}

func (b *Board) Pinged(acct, label string) int64 {
	v, _, _ := db.Meta(b.DB, "reset-ping:"+acct+":"+label)
	n, _ := strconv.ParseInt(v, 10, 64)
	return n
}

func (b *Board) SetPinged(acct, label string, reset int64) {
	_ = db.SetMeta(b.DB, "reset-ping:"+acct+":"+label, strconv.FormatInt(reset, 10))
}

func (b *Board) LoggedIn(acct string) bool { return b.Login(acct) }

// Recover spends the turn whatever was lost: on the master a reading that is not there is a dead token until a real turn says otherwise.
func (b *Board) Recover(_ context.Context, acct string, _ Lost) (bool, string) { return b.Recoverer(acct) }

// Record keeps the reading in the account's status file, and forgets the models it refused whose window rolled over since.
func (b *Board) Record(r *usage.Reading) {
	usage.Record(b.Home, *r)
	b.liftRefusals(r.Account, r)
}

// liftRefusals forgets that acct refused a model once the account's own weekly window for that model's family has rolled over since:
// the refusal was that window used up, and a new window has room.
func (b *Board) liftRefusals(acct string, r *usage.Reading) {
	if len(r.Models) == 0 {
		return
	}
	refused, err := db.RefusalsOn(b.DB, acct)
	if err != nil {
		return
	}
	for model, at := range refused {
		for _, w := range r.Models {
			began := w.Reset - int64(w.Minutes)*60
			if !strings.EqualFold(w.Name, usage.Family(model)) || w.Reset == 0 || began <= at || w.Pct == nil ||
				*w.Pct >= usage.LongBlock {
				continue
			}
			if db.ClearRefusals(b.DB, acct, model) == nil {
				b.logf("  usage: %s: its %s window rolled over - it may run %s again", acct, w.Name, model)
			}
		}
	}
}
