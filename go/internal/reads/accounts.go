package reads

import (
	"encoding/json"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

const movesShown = 20

// windowView is a Window; outlook is its verdict, given the percent used and its reset (0 unknown).
func windowView(w usage.Window, outlook func(usedPct float64, reset int64) string) any {
	if w.Pct == nil {
		return nil
	}
	source := "measured"
	if w.Carried {
		source = "estimated"
	}
	var reset any
	var at int64
	if w.Reset != nil {
		reset, at = ts(*w.Reset), *w.Reset
	}
	return map[string]any{"used_pct": float64(*w.Pct), "resets_at": reset, "source": source,
		"outlook": outlook(float64(*w.Pct), at)}
}

// accountMoves are the newest moved_account events that name the account.
func (e *Env) accountMoves(acct string) []any {
	rows, _ := query(e.DB, "SELECT ts, agent, payload FROM events WHERE kind = 'moved_account' ORDER BY id DESC LIMIT 500")
	out := []any{}
	for _, r := range rows {
		var p map[string]any
		if json.Unmarshal([]byte(r.str("payload")), &p) != nil || p == nil {
			if r.str("payload") != "" {
				continue
			}
			p = map[string]any{}
		}
		from, _ := p["from"].(string)
		to, _ := p["to"].(string)
		if from != acct && to != acct {
			continue
		}
		out = append(out, map[string]any{"at": ts(r.i("ts")), "agent": r.str("agent"), "from": p["from"], "to": to,
			"reason": valueText(p["trigger"])})
		if len(out) == movesShown {
			break
		}
	}
	return out
}

// valueText is a value a trigger holds as text: "" for nil, a string as it is, anything else its JSON.
func valueText(v any) string {
	switch s := v.(type) {
	case nil:
		return ""
	case string:
		return s
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func (e *Env) currentAccount(agent string) string {
	r, _ := queryOne(e.DB, "SELECT account FROM agent_state WHERE agent = ?", agent)
	return r.str("account")
}

// placedOn is the account each agent is on as its view says (AgentView.account), so one at rest past its cache's life is on none; an
// agent with no view yet goes by the account it last ran on.
func (e *Env) placedOn(names []string) map[string]string {
	stored, _ := e.storedViews()
	on := make(map[string]string, len(names))
	for _, n := range names {
		raw, ok := stored[n]
		if !ok {
			on[n] = e.currentAccount(n)
			continue
		}
		var v struct{ Account string }
		json.Unmarshal(raw, &v)
		on[n] = v.Account
	}
	return on
}

func loginWord(in, known bool) string {
	if !known {
		return "unknown"
	}
	if in {
		return "ok"
	}
	return "needs_login"
}

// accountsList is accounts.list: every account with its login, usage windows, agents, recent moves, label and cycle.
func (e *Env) accountsList(c *rpc.Conn, params map[string]any) (any, error) {
	withUsage, err := rpc.OptBool(params, "usage")
	if err != nil {
		return nil, err
	}
	withRoster, err := rpc.OptBool(params, "roster")
	if err != nil {
		return nil, err
	}
	rows, err := e.accounts(withUsage, withRoster, emailFor(c))
	if err != nil {
		return nil, err
	}
	accts := make([]any, len(rows))
	for i, r := range rows {
		accts[i] = r
	}
	return map[string]any{"accounts": accts}, nil
}

// emailFor is whose accounts' emails the caller sees: an owner every account's, a member only their own ("" when they are none's), anyone
// else none. The email never reaches an agent: it would reach their transcripts and what they send.
func emailFor(c *rpc.Conn) func(holder string) bool {
	if c == nil {
		return func(string) bool { return false }
	}
	if c.Caller.Role == "owner" {
		return func(string) bool { return true }
	}
	me := ""
	if c.Caller.Role == "member" {
		me = devices.PersonOf(c)
	}
	return func(holder string) bool { return me != "" && holder == me }
}

// accounts are accounts.list's rows; withEmail, given the key of the person an account is kept for, says whether its row has the email.
func (e *Env) accounts(withUsage, withRoster bool, withEmail func(holder string) bool) ([]map[string]any, error) {
	var err error
	recorded := team.Accounts{Home: e.Home}
	names := paths.ListAccounts(e.Home)
	v := e.accountView(names)
	var loads map[string]*usage.Load
	var notPicked map[string]any
	if withUsage {
		if loads, err = v.ue.ReadAll(e.DB, ""); err != nil {
			return nil, err
		}
		if v.factors, err = usage.Factors(e.DB); err != nil {
			return nil, err
		}
		if notPicked, err = v.notPicked(loads); err != nil {
			return nil, err
		}
	}
	var midTurn map[string][]string
	if withRoster {
		if midTurn, err = v.ue.ActiveByAccount(e.DB); err != nil {
			return nil, err
		}
	}
	accts := make([]map[string]any, 0, len(names))
	machines := e.machines()
	for _, a := range names {
		acct := v.of(a)
		acct["machines"] = machines(a)
		if withRoster {
			if err := v.addRoster(acct, a, midTurn); err != nil {
				return nil, err
			}
		}
		if withEmail(v.holders[a].Key) {
			acct["email"] = nil
			if email := recorded.Email(a); email != "" {
				acct["email"] = email
			}
		}
		if withUsage {
			v.addUsage(acct, a, loads[a])
			acct["not_picked"] = notPicked[a]
		}
		accts = append(accts, acct)
	}
	return accts, nil
}

// machines is Account.machines of an account: this daemon's own node when the account's login here is good, then the runners whose
// newest heartbeat names it logged in (team.Logins.Where).
func (e *Env) machines() func(account string) []string {
	self := joined.NodeIDOf(e.Home)
	logins := e.logins()
	if e.NodeLoggedIn != nil {
		runners := e.NodeLoggedIn()
		logins.Runners = func() map[string][]string { return runners }
	}
	return func(a string) []string {
		out := []string{}
		in, known, runners := logins.Where(a)
		if in && known && self != "" {
			out = append(out, self)
		}
		for _, n := range runners {
			if n != self {
				out = append(out, n)
			}
		}
		return out
	}
}

// AccountsWithUsage is every account as accounts.list {usage, roster} shows it to anyone but the founder (no email): what the accounts
// topic sends when an account's usage moves.
func (e *Env) AccountsWithUsage() ([]map[string]any, error) {
	const withUsage, withRoster = true, true
	return e.accounts(withUsage, withRoster, emailFor(nil))
}

// addRoster adds agents_assigned, agents_running (ActiveByAccount) and agents_background (none mid-turn). An
// agent mid-turn counts on the account it runs on, whatever its view says.
func (v *accountView) addRoster(acct map[string]any, a string, midTurn map[string][]string) error {
	busy := map[string]bool{}
	for _, ns := range midTurn {
		for _, n := range ns {
			busy[n] = true
		}
	}
	assigned, background := len(midTurn[a]), 0
	for _, n := range v.names {
		if v.on[n] != a || busy[n] { // mid-turn ones are counted on the account they run on
			continue
		}
		assigned++
		if v.e.Delivery == nil {
			continue
		}
		bg, err := v.e.Delivery.HasBackgroundWork(v.e.DB, n)
		if err != nil {
			return err
		}
		if bg {
			background++
		}
	}
	acct["agents_assigned"], acct["agents_running"] = assigned, len(midTurn[a])
	if v.e.Delivery != nil {
		acct["agents_background"] = background
	}
	return nil
}

// Account is the spec's Account of one account, as accounts.list shows it; false when there is no such account.
func (e *Env) Account(name string) (map[string]any, bool) {
	for _, a := range paths.ListAccounts(e.Home) {
		if a == name {
			return e.accountView([]string{a}).of(a), true
		}
	}
	return nil, false
}

// accountView is what the accounts of one call are read with.
type accountView struct {
	e     *Env
	cfg   usage.Config
	ue    *usage.Env
	names []string
	on    map[string]string // agent -> the account it is on
	now   time.Time
	pool  usage.Pool
	login func(string) (bool, bool)
	// holders are the people the accounts are kept for, by account.
	holders map[string]team.Holder
	// factors are the accounts' dollars per point, read with usage only.
	factors map[string]usage.AccountFactors
}

// usageEnv is the usage package over this daemon's home and its config as it reads now.
func (e *Env) usageEnv() *usage.Env {
	cfg := usage.LoadConfig(e.Home)
	return &usage.Env{Home: e.Home, LoginState: e.loginState, Config: func() usage.Config { return cfg }, Refused: e.limitRefused}
}

// limitRefused is usage.Env.Refused: when a turn on the account was last refused at a usage limit since since, 0 for none or unread.
func (e *Env) limitRefused(acct string, since int64) int64 {
	at, _ := db.LimitRefusedSince(e.DB, acct, since)
	return at
}

func (e *Env) accountView(accounts []string) *accountView {
	ue := e.usageEnv()
	names, now := paths.ListAgents(e.Home), time.Now()
	holders, _ := team.AccountHolders(e.DB)
	login := e.accountLogins(accounts)
	return &accountView{e: e, cfg: ue.Config(), ue: ue, names: names, on: e.placedOn(names), now: now,
		pool: poolTogether(e.weeksNow(now.Unix(), login)), login: login, holders: holders}
}

func (v *accountView) of(a string) map[string]any {
	e, cfg := v.e, v.cfg
	st := usage.ReadStatus(e.Home, a)
	in, known := v.login(a)
	on := []any{}
	for _, n := range v.names {
		if v.on[n] == a {
			on = append(on, n)
		}
	}
	now := v.now.Unix()
	five := func(usedPct float64, reset int64) string {
		return usage.WindowOutlook(usedPct, usage.SpanOf(reset, int64(st.Short.Minutes)*60), now)
	}
	week := func(usedPct float64, reset int64) string {
		if known && !in {
			return usage.OutlookOut
		}
		return v.pool.Weeks[a].WeekOutlook(usedPct, reset, now)
	}
	var end any
	if d := cfg.EndDate(a); d != "" {
		end = d
	}
	acct := map[string]any{
		"name": a, "login_state": loginWord(in, known), "five_hour": windowView(st.Short, five), "weekly": windowView(st.Long, week),
		"agents": on, "moves": e.accountMoves(a), "label": cfg.LabelOf(a), "vendor": team.AccountVendor(e.Home, a),
		"recover": cfg.RecoverEnabled(a), "paused": cfg.Paused(a),
		"cycle": map[string]any{"on": cfg.CycleOn(a), "end": end, "end_is_default": cfg.EndIsDefault(a)}}
	if l := e.loginOf(a); l != nil {
		acct["login"] = l
	}
	_ = e.withLastAction(acct, a, actions.KindLogin) // how its last login ended, kept after the window that ran it is closed; unread, the row has none
	acct["stalled"] = stallOf(team.Accounts{Home: e.Home}.Stalled(a))
	acct["person"], acct["placement_ask"] = nil, false
	if h, ok := v.holders[a]; ok {
		acct["person"], acct["placement_ask"] = map[string]any{"key": h.Key, "display_name": h.Name}, h.Ask
	}
	return acct
}

// stallOf is Account.stalled: the reason a row shows beside STALLED, the StopFailure error, the turn that showed it and since when;
// nil while the account is usable.
func stallOf(s *team.Stall) any {
	if s == nil {
		return nil
	}
	errType := s.Error
	if errType == "" {
		errType = "authentication_failed"
	}
	return map[string]any{"reason": team.StallWord(errType), "error": errType, "detail": s.Why, "since": ts(s.At)}
}

// notPicked is Account.not_picked of every account: its own vendor's pick, as placement asks it (bootstrap included), nil for a
// candidate. A logged-out account is left out of the pick and refused for its login, whatever else is true of it.
func (v *accountView) notPicked(loads map[string]*usage.Load) (map[string]any, error) {
	out := map[string]any{}
	byVendor := map[string][]string{}
	for _, a := range paths.ListAccounts(v.e.Home) {
		if in, known := v.e.loginState(a); known && !in {
			out[a] = map[string]any{"kind": usage.KindLogin, "text": "not logged in"}
			continue
		}
		vendor := team.AccountVendor(v.e.Home, a)
		byVendor[vendor] = append(byVendor[vendor], a)
	}
	for vendor, accts := range byVendor {
		_, reasons, err := v.ue.Pick(v.e.DB, usage.PickOpts{Candidates: accts, Bootstrap: true, Load: loads, Vendor: vendor})
		if err != nil {
			return nil, err
		}
		for _, r := range reasons {
			if r.Kind != "" {
				out[r.Account] = map[string]any{"kind": r.Kind, "text": r.Why}
			}
		}
	}
	return out, nil
}

// addUsage adds what `hl account list` shows beside the windows: the plan, the windows' report, the context figure, the age of the
// read, the runway in words, and whether one more agent may start and why. The plan is the one recorded: no read asks claude.
func (v *accountView) addUsage(acct map[string]any, a string, ld *usage.Load) {
	st := v.ue.Read(a)
	active := 0
	if ld != nil {
		active = ld.Active
	}
	allowed, why := st.TakesWork(active)
	if allowed {
		if bad := usage.Unfit(st); bad != "" {
			allowed, why = false, bad
		}
	}
	var burn *float64
	if ld != nil {
		burn = ld.Burn
	}
	var plan any
	sub, tier := team.Accounts{Home: v.e.Home}.RecordedPlan(a)
	if p := usage.PlanName(team.AccountVendor(v.e.Home, a), sub, tier); p != "" {
		plan = p
	}
	var ctx, age any
	if st.CtxPct != nil {
		ctx = *st.CtxPct
	}
	if s := st.AgeS(); s != nil {
		age = *s
	}
	acct["plan"], acct["windows"], acct["ctx_pct"], acct["age_s"] = plan, st.WindowReport(), ctx, age
	acct["runway"] = usage.RunwayOf(st, burn, st.NowS(), ld).Describe()
	acct["assignable"], acct["assign_reason"] = allowed, why
	acct["pace"] = paceOf(v.ue.PaceNow(a))
	acct["factors"] = nil
	if f, ok := v.factors[a]; ok {
		acct["factors"] = f
	}
}

// paceOf is Account.pace, nil when the account's week is not known.
func paceOf(p *usage.Pace) any {
	if p == nil {
		return nil
	}
	return map[string]any{"state": p.State, "line_pct": p.Line, "used_pct": p.Used, "rate_pct_h": p.RateH}
}

// loginOf is the account's latest web login as the accounts topic shows it, nil when none was started. It never has the authorize URL: only the founder's account.login reply does.
func (e *Env) loginOf(acct string) map[string]any {
	if e.Login == nil {
		return nil
	}
	l := e.Login(acct)
	if l == nil {
		return nil
	}
	out := map[string]any{"login_id": l.ID, "state": l.State}
	if l.Machine != "" {
		out["machine"] = l.Machine
	}
	if l.Reason != "" {
		out["reason"] = l.Reason
	}
	return out
}
