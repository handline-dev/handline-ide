package adminwrites

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/accounts/usagepoll"
	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// An account's alias, usage recovery, month cycle, plan fee and pause (AccountWrite, for setting.set at the account scope).
// account.add and account.remove are in accountadmin.go.

const labelMax = settingsreg.LabelMax

func flagParam(p map[string]any, key string) (v, given bool, err error) {
	if p[key] == nil {
		return false, false, nil
	}
	b, ok := p[key].(bool)
	if !ok {
		return false, false, badParam(key+" is true or false", key)
	}
	return b, true, nil
}

// feeParam is the plan_fee param: a monthly fee in US dollars from 0 to usage.MaxFee, or null for the plan's listed one.
func feeParam(p map[string]any) (fee any, given bool, err error) {
	v, in := p["plan_fee"]
	if !in || v == nil {
		return nil, in, nil
	}
	var f float64
	ok := true
	switch n := v.(type) {
	case float64:
		f = n
	case json.Number:
		var perr error
		f, perr = n.Float64()
		ok = perr == nil
	default:
		ok = false
	}
	if !ok || !(f >= 0 && f <= usage.MaxFee) {
		return nil, false, badParam(fmt.Sprintf("plan_fee is a monthly fee in US dollars from 0 to %d, or null", usage.MaxFee), "plan_fee")
	}
	return f, true, nil
}

// AccountWrite writes the account's row by p (account, and any of label, recover, paused, cycle, cycle_end, plan_fee) and says what
// changed, "" for nothing. A retry writes the same again.
func (e *Env) AccountWrite(p map[string]any) (string, error) {
	acct, err := e.accountNamed(p)
	if err != nil {
		return "", err
	}
	ch, err := accountChangeOf(p)
	if err != nil {
		return "", err
	}
	cfg, err := e.readAccount(acct)
	if err != nil {
		return "", refused(err.Error(), "")
	}
	said, err := ch.apply(cfg, acct)
	if err != nil || len(said) == 0 {
		return "", err
	}
	if err := usage.SetAccount(e.DB, acct, cfg.changed); errors.Is(err, actor.ErrNoOwner) {
		return "", refused("this install has no owner yet: start the daemon once", "state")
	} else if err != nil {
		return "", refused(err.Error(), "")
	}
	return strings.Join(said, "; "), nil
}

// accountChange is AccountWrite's params, checked: each value with whether it was given.
type accountChange struct {
	label, end                                        string
	recover, cycle, paused                            bool
	hasLabel, hasRecover, hasCycle, hasPaused, hasEnd bool
	fee                                               any
	hasFee                                            bool
}

func accountChangeOf(p map[string]any) (ch accountChange, err error) {
	if ch.recover, ch.hasRecover, err = flagParam(p, "recover"); err != nil {
		return ch, err
	}
	if ch.cycle, ch.hasCycle, err = flagParam(p, "cycle"); err != nil {
		return ch, err
	}
	if ch.paused, ch.hasPaused, err = flagParam(p, "paused"); err != nil {
		return ch, err
	}
	label, hasLabel := p["label"].(string)
	if p["label"] != nil && (!hasLabel || textsafe.HasUnsafe(strings.TrimSpace(label)) || len([]rune(strings.TrimSpace(label))) > labelMax) {
		return ch, badParam(fmt.Sprintf("label is one plain line of at most %d characters", labelMax), "label")
	}
	ch.label, ch.hasLabel = strings.TrimSpace(label), hasLabel
	if v, in := p["cycle_end"]; in {
		ch.hasEnd = true
		if v != nil {
			s, ok := v.(string)
			if _, perr := time.Parse("2006-01-02", s); !ok || perr != nil {
				return ch, badParam("cycle_end is a date as YYYY-MM-DD, or null", "cycle_end")
			}
			ch.end = s
		}
	}
	ch.fee, ch.hasFee, err = feeParam(p)
	return ch, err
}

// apply sets on cfg what ch changes, and says each change.
func (ch accountChange) apply(cfg *accountRow, acct string) ([]string, error) {
	var said []string
	if ch.hasLabel && ch.label != currentLabel(cfg, acct) {
		if ch.label != "" {
			cfg.set("label_"+acct, ch.label)
			said = append(said, "alias "+ch.label)
		} else {
			cfg.set("label_"+acct, nil)
			said = append(said, "alias cleared")
		}
	}
	if ch.hasRecover && ch.recover != (cfg.get("usage_recover_"+acct) != false) {
		if ch.recover {
			cfg.set("usage_recover_"+acct, nil)
		} else {
			cfg.set("usage_recover_"+acct, false)
		}
		said = append(said, "usage recovery "+map[bool]string{true: "on", false: "off"}[ch.recover])
	}
	if ch.hasEnd {
		if ch.end == "" {
			cfg.set("sub_end_"+acct, nil)
			said = append(said, acct+": end day cleared")
		} else {
			cfg.set("month_cycle_"+acct, true)
			cfg.set("sub_end_"+acct, ch.end)
			said = append(said, fmt.Sprintf("%s: last day %s", acct, ch.end))
		}
	}
	if ch.hasCycle {
		if ch.cycle && cfg.get("sub_end_"+acct) == nil {
			// A cycle with no end day never ends, so turning one on only means something with a day.
			return nil, refused("turning the month cycle on needs an end day: give cycle_end", "state")
		}
		cfg.set("month_cycle_"+acct, ch.cycle)
		said = append(said, fmt.Sprintf("%s: month cycle %s", acct, map[bool]string{true: "on", false: "off"}[ch.cycle]))
	}
	if ch.hasFee && fmt.Sprint(ch.fee) != fmt.Sprint(cfg.get("plan_fee_"+acct)) {
		cfg.set("plan_fee_"+acct, ch.fee)
		if ch.fee == nil {
			said = append(said, acct+": plan fee is the plan's")
		} else {
			said = append(said, fmt.Sprintf("%s: plan fee $%v a month", acct, ch.fee))
		}
	}
	if ch.hasPaused && ch.paused != (cfg.get("paused_"+acct) == true) {
		if ch.paused {
			cfg.set("paused_"+acct, true)
			said = append(said, acct+": paused")
		} else {
			cfg.set("paused_"+acct, nil)
			said = append(said, acct+": resumed")
		}
	}
	return said, nil
}

// account.read_usage asks the poller to read the account at its next tick (usagepoll.AskRead), so the one read per tick holds: the
// master's own, or the runner's that reads it, which the ask reaches with its next heartbeat's answer.
func (e *Env) accountReadUsage(c *rpc.Conn, p map[string]any) (any, error) {
	acct, err := e.accountNamed(p)
	if err != nil {
		return nil, err
	}
	if !usage.Metered(e.Home, acct) {
		return nil, refused(acct+": its vendor has no limits to read", "state")
	}
	if !(team.Logins{Home: e.Home, Runners: e.NodeLoggedIn}).LoggedIn(acct) {
		return nil, refused(acct+": not logged in on any machine, or STALLED", "state")
	}
	if err := usagepoll.AskRead(e.DB, acct, time.Now().Unix()); err != nil {
		return nil, refused(err.Error(), "")
	}
	return wrote(c, acct+": usage is read at the next tick", nil)
}

// accountRow is AccountWrite's view of one account's row: get and set by Config's key (usage.AccountKeys), cur and changed by column.
type accountRow struct {
	acct    string
	cur     usage.Config
	changed map[string]any
}

func (e *Env) readAccount(acct string) (*accountRow, error) {
	rows, err := usage.ReadAccountRows(e.DB)
	if err != nil {
		return nil, err
	}
	cur := rows[acct]
	if cur == nil {
		cur = map[string]any{}
	}
	return &accountRow{acct: acct, cur: cur, changed: map[string]any{}}, nil
}

// column is the accounts column a Config key of this account is held in.
func (r *accountRow) column(k string) string {
	acct, col := usage.AccountSetting(k)
	if acct != r.acct {
		panic("not a setting of " + r.acct + ": " + k)
	}
	return col
}

func (r *accountRow) get(k string) any { return r.cur[r.column(k)] }

func (r *accountRow) set(k string, v any) {
	col := r.column(k)
	if v == nil {
		delete(r.cur, col)
	} else {
		r.cur[col] = v
	}
	r.changed[col] = v
}

// currentLabel is the alias shown for the account, "" when it is shown under its own name.
func currentLabel(cfg *accountRow, acct string) string {
	if s, ok := cfg.get("label_" + acct).(string); ok && strings.TrimSpace(s) != "" {
		if s != acct {
			return s
		}
	}
	return ""
}

// account.login starts the vendor's login as a child with no terminal, on the machine given (this one when none), and answers the URL
// it printed. The code comes later, by account.login_code; the end of the login is the accounts topic's. Nothing the child prints is
// kept but that URL, which is not logged.
func (e *Env) accountLogin(c *rpc.Conn, p map[string]any) (any, error) {
	acct, err := e.accountNamed(p)
	if err != nil {
		return nil, err
	}
	node, ok := p["machine"].(string)
	if v, given := p["machine"]; given && v != nil && (!ok || node == "") {
		return nil, badParam("machine is a node id", "machine")
	}
	if err := e.mayUseAccount(c, acct); err != nil {
		return nil, err
	}
	if err := e.mayLogInOn(c, node); err != nil {
		return nil, err
	}
	l, err := e.Logins.StartOn(acct, node)
	var no *weblogin.Refusal
	if errors.As(err, &no) {
		return nil, refused(no.Reason, "state")
	}
	if err != nil {
		return nil, refused("the login could not be started", "")
	}
	return wrote(c, "login started on "+acct, map[string]any{"login_id": l.ID, "state": l.State})
}

// freshLogin adds to account.login's reply, once it is kept, the login's state as it is now and, while it waits, its URL (and device
// code): the kept reply never holds them.
func (e *Env) freshLogin(_ *rpc.Conn, reply map[string]any) error {
	id, _ := reply["login_id"].(string)
	if l, ok := e.Logins.ByID(id); ok {
		reply["state"] = l.State
		if l.State == weblogin.Waiting {
			reply["url"] = l.URL
			if l.DeviceCode != "" {
				reply["device_code"] = l.DeviceCode
			}
		}
	}
	return nil
}

// account.login_cancel kills the login's process group. Cancelling a login that ended is accepted. An account added with its login still
// to come that was never logged in is removed with it (dropUnused), so a cancelled Add leaves no account behind.
func (e *Env) accountLoginCancel(c *rpc.Conn, p map[string]any) (any, error) {
	id, ok := p["login_id"].(string)
	if !ok || id == "" {
		return nil, badParam("login_id is a login's id", "login_id")
	}
	if err := e.mayUseLogin(c, id); err != nil {
		return nil, err
	}
	l, ok := e.Logins.ByID(id)
	if err := e.Logins.Cancel(id); err != nil || !ok {
		return nil, notFound("login", id, "no such login: "+id)
	}
	dropped := false
	// A login on another machine may have ended done there since the last poll, so only one here, its child reaped, removes the account.
	if l.Machine == "" && e.Logins.Settle(id) {
		var err error
		if dropped, err = e.dropUnused(l.Account); err != nil {
			return nil, err
		}
	}
	if !dropped {
		return wrote(c, "login cancelled", nil)
	}
	return wrote(c, fmt.Sprintf("login cancelled; account '%s' removed, as it was never logged in", l.Account),
		map[string]any{"account_removed": l.Account})
}

// dropUnused removes acct when it was added and has never been logged in (weblogin.Manager.Unused), and it is logged in neither here (a
// code sent just before the cancel, or a login from a terminal) nor on another machine. A removal refused (an agent put on it meanwhile)
// leaves it as it was.
func (e *Env) dropUnused(acct string) (bool, error) {
	unused := func() bool {
		return e.Logins.Unused(acct) && !(team.Accounts{Home: e.Home}).LoggedIn(acct) &&
			(e.NodeLoggedIn == nil || len(e.NodeLoggedIn()[acct]) == 0)
	}
	if !unused() {
		return false, nil
	}
	var elsewhere map[string][]string
	if e.LoginsElsewhere != nil {
		var err error
		if elsewhere, err = e.LoginsElsewhere(acct); err != nil {
			return false, err
		}
	}
	run := e.Run
	if run == nil {
		run = team.RunLogout
	}
	if !unused() { // a login started meanwhile
		return false, nil
	}
	_, err := team.Accounts{Home: e.Home}.Remove(e.DB, acct, run, elsewhere)
	var no *team.RemoveRefused
	if errors.As(err, &no) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	e.Logins.Forget(acct)
	if e.LogOutLeft != nil {
		e.LogOutLeft()
	}
	return true, nil
}

// account.login_code hands the one-time code to the login's stdin. The code is write-only: the method is Unkept, so no reply or params are
// stored for a retry, and the answer, the event and every error leave it out.
func (e *Env) accountLoginCode(c *rpc.Conn, p map[string]any) (any, error) {
	id, ok := p["login_id"].(string)
	if !ok || id == "" {
		return nil, badParam("login_id is a login's id", "login_id")
	}
	code, ok := p["code"].(string)
	if !ok {
		return nil, badParam("code is a string", "code")
	}
	if err := e.mayUseLogin(c, id); err != nil {
		return nil, err
	}
	err := e.Logins.SendCode(id, code)
	var no *weblogin.Refusal
	switch {
	case errors.Is(err, weblogin.ErrUnknown):
		return nil, notFound("login", id, "no such login: "+id)
	case errors.Is(err, weblogin.ErrBadCode):
		return nil, badParam("code is one line of text", "code")
	case errors.As(err, &no):
		return nil, refused(no.Reason, "state")
	case err != nil:
		return nil, refused("the code could not be handed to the login", "")
	}
	return map[string]any{"accepted": true, "said": "code handed to the login"}, nil
}
