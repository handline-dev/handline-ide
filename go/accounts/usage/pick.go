package usage

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/timefmt"
)

// The runway and the pick: how long an account's headroom lasts, and which account takes the next agent.

var posInf = math.Inf(1)

const (
	// LiveRefreshMaxPerCall caps how many candidates one pick may ask fresh: one success per tick, mirrored as one attempt per call.
	LiveRefreshMaxPerCall = 1
)

func spanF(secs float64) string {
	if math.IsInf(secs, 0) || secs > 1e12 {
		return "unbounded"
	}
	return timefmt.Span(int64(secs), false)
}

// NotFor is why no agent of vendor is ever placed on this account, whatever its room: it is another vendor's, its month cycle has
// ended, it is paused, or it cannot be read. "" when it may be.
func (e *Env) NotFor(acct, vendor string) string {
	if theirs := team.AccountVendor(e.Home, acct); theirs != vendor {
		return fmt.Sprintf("a %s account, not %s", theirs, vendor)
	}
	if why := e.EndedWhy(acct); why != "" {
		return why
	}
	if why := e.PausedWhy(acct); why != "" {
		return why
	}
	if !e.metered(acct) {
		return UnmeteredWhy
	}
	return ""
}

// PausedWhy is why a paused account takes no agent, "" while it is not paused.
func (e *Env) PausedWhy(acct string) string {
	cfg := e.config()
	if cfg.RowsUnreadable() {
		return "the account settings could not be read this tick - not picked"
	}
	if !cfg.Paused(acct) {
		return ""
	}
	return "paused - not picked; resume it in the app's settings for " + cfg.LabelOf(acct)
}

// EndedWhy is why the account is out for good now, "" while it is not.
func (e *Env) EndedWhy(acct string) string {
	cfg, now := e.config(), time.Unix(int64(e.now()), 0)
	end, ok := cfg.EndOf(acct)
	if !ok || now.Before(end) {
		return ""
	}
	return fmt.Sprintf("subscription ended %s (month cycle) - not picked; after resubscribing, set the new end day in the app's settings for %s",
		cfg.EndDate(acct), cfg.LabelOf(acct))
}

// Runway is an estimate of how long an account's headroom lasts.
type Runway struct {
	LeftShort int
	LeftLong  *int
	EtaS      *float64 // seconds to the wall at the current burn
	Burning   bool     // false: no burn reading
	PastReset bool     // the shortest window rolls over before the line is reached
	LongS     *float64 // how long the week lasts, when known and the week does not roll over first
	LongLabel string
}

// RunwayOf is whichever window runs out first, the shortest at the current burn, the week by LongRunwayS. nil when the
// reading is stale or unknown: no figure is better than one drawn from a reading that stopped describing the account.
func RunwayOf(st *AccountStatus, burn *float64, now float64, ld *Load) *Runway {
	pct := st.ShortTrusted()
	if pct == nil {
		return nil
	}
	left := max(0, ShortBlock-*pct)
	var left7 *int
	if week := st.LongTrusted(); week != nil {
		l := max(0, LongBlock-*week)
		left7 = &l
	}
	longS := LongRunwayS(st, ld, now)
	if burn == nil || *burn <= 0 {
		return &Runway{LeftShort: left, LeftLong: left7, LongS: longS, LongLabel: st.Long.Label()}
	}
	eta := float64(left) / *burn
	var past bool
	switch {
	case st.Short.Reset != 0:
		past = now+eta > float64(st.Short.Reset)
	case st.Short.Minutes != 0:
		past = eta > float64(st.Short.Minutes*60)
	}
	return &Runway{LeftShort: left, LeftLong: left7, EtaS: &eta, Burning: true, PastReset: past, LongS: longS, LongLabel: st.Long.Label()}
}

// Describe is the runway in words.
func (r *Runway) Describe() string {
	if r == nil {
		return ""
	}
	if r.LeftShort == 0 {
		return "at the wall"
	}
	if r.LeftLong != nil && *r.LeftLong == 0 {
		return fmt.Sprintf("at the %s wall", r.LongLabel)
	}
	var five *float64
	if r.Burning && !r.PastReset {
		five = r.EtaS
	}
	if r.LongS != nil && (five == nil || *r.LongS < *five) {
		return fmt.Sprintf("~%s to %s", spanF(*r.LongS), r.LongLabel)
	}
	if !r.Burning {
		return "no recent burn"
	}
	if r.PastReset {
		return "outlasts reset"
	}
	return fmt.Sprintf("~%s to wall", spanF(*r.EtaS))
}

// WeekEndsIn is the seconds until the week stops mattering: its reset, or the end of the subscription when that comes first. ok false
// where the reset is unknown and no end is set.
func WeekEndsIn(st *AccountStatus, now float64) (float64, bool) {
	var ends []float64
	if st.Long.Reset != 0 {
		ends = append(ends, float64(st.Long.Reset))
	}
	if st.SubEnd != 0 {
		ends = append(ends, st.SubEnd)
	}
	if len(ends) == 0 {
		return 0, false
	}
	m := ends[0]
	for _, t := range ends[1:] {
		m = math.Min(m, t)
	}
	return m - now, true
}

// AgentBurn is what one more agent costs, percent of the shortest window per second: the measured cost of agent's kind, a typical
// agent's when none is named, the starting value where nothing is measured.
func AgentBurn(ld *Load, agent string) float64 {
	if ld != nil && ld.Costs != nil {
		return ld.Costs.PerS(ld.Account, agent)
	}
	return TypicalAgentBurnPerS
}

func loadBurn(ld *Load) float64 {
	if ld != nil && ld.Burn != nil {
		return *ld.Burn
	}
	return 0
}

// startCost is what the starts the account's reading cannot show yet cost it, the newcomer's own (Costs.StartPts) and those placed since
// the reading (Load.Starts), points of its 5-hour window.
func startCost(ld *Load, agent string) float64 {
	if ld == nil || ld.Costs == nil {
		return 0
	}
	return ld.Starts + ld.Costs.StartPts(ld.Account, agent)
}

// LongStretchS is how long the week's headroom lasts with one more agent on this account: the shortest window's arithmetic on the
// week, converted by the plan's measured ratio. ok false where the week or the ratio is unknown.
func LongStretchS(st *AccountStatus, ld *Load, agent string) (float64, bool) {
	week := st.LongTrusted()
	if week == nil || ld == nil || ld.Costs == nil {
		return 0, false
	}
	ratio, ok := ld.Costs.LongPerShort(ld.Account)
	if !ok {
		return 0, false
	}
	fill := loadBurn(ld) * ratio
	return StretchS(float64(LongBlock-*week), fill, AgentBurn(ld, agent)*ratio), true
}

// LongRunwayS is how long the week lasts, for the runway column: at the current fill when the account is filling; an idle account
// shows the week only where the pick shut it out on the week. nil where unknown, or the week rolls over first.
func LongRunwayS(st *AccountStatus, ld *Load, now float64) *float64 {
	week := st.LongTrusted()
	if week == nil || ld == nil || ld.Costs == nil {
		return nil
	}
	ratio, ok := ld.Costs.LongPerShort(ld.Account)
	if !ok {
		return nil
	}
	fill := loadBurn(ld) * ratio
	var lasts float64
	switch {
	case fill > 0:
		lasts = float64(LongBlock-*week) / fill
	case NoLongRoom(st, ld, "") != "":
		lasts, _ = LongStretchS(st, ld, "")
	default:
		return nil
	}
	resetIn, ok := WeekEndsIn(st, now)
	if !ok {
		resetIn = float64(st.Long.Minutes * 60)
	}
	if resetIn <= lasts {
		return nil
	}
	return &lasts
}

// NoLongRoom is why the week cannot carry one more agent: it would run out in less than a start is worth and before the week rolls
// over. "" when it can. A stale week reading is unknown here, so only the shortest window is judged.
func NoLongRoom(st *AccountStatus, ld *Load, agent string) string {
	lasts, ok := LongStretchS(st, ld, agent)
	if !ok || lasts >= MinStretchS {
		return ""
	}
	left, haveLeft := WeekEndsIn(st, st.NowS())
	if haveLeft && left <= lasts {
		return ""
	}
	ends := "resets"
	if st.SubEnd != 0 && (st.Long.Reset == 0 || st.SubEnd < float64(st.Long.Reset)) {
		ends = "ends"
	}
	reset := ""
	if haveLeft && left > 0 {
		reset = fmt.Sprintf(", %s in %s", ends, spanF(left))
	}
	return fmt.Sprintf("%s %d%%%s: one more agent lasts ~%s of it - under the %s a start is worth",
		st.Long.Label(), *st.LongTrusted(), reset, spanF(lasts), spanF(MinStretchS))
}

func perMin(rate float64, places int) string { return fmt.Sprintf("%.*f%%/min", places, rate*60) }

func stretchReason(st *AccountStatus, ld *Load, lasts float64, pct int, agent string) string {
	agents, starts := "", ""
	if ld != nil {
		agents = fmt.Sprintf(", %d agents", ld.Active)
	}
	if c := startCost(ld, agent); c >= 0.05 {
		starts = fmt.Sprintf(" +%.1f%% for starts", c)
	}
	return fmt.Sprintf("%s %d%%%s, fill %s%s, one more agent (%s) lasts ~%s", st.Short.Label(), pct, starts, perMin(loadBurn(ld), 1), agents,
		perMin(AgentBurn(ld, agent), 2), spanF(lasts))
}

// LastsS is how long the 5-hour window takes from used to line percent at rate percent per second, its reset resetIn seconds away (0 or
// less unknown): a reset before the line starts it again from 0.
func LastsS(used, line, rate, resetIn float64) float64 {
	if rate <= 0 {
		return posInf
	}
	lasts := max(0, line-used) / rate
	if resetIn > 0 && lasts > resetIn {
		return resetIn + line/rate
	}
	return lasts
}

// ShortFit is (why the 5-hour window would not carry one more agent, how long it would last), "" when it would or the fill pct is
// unknown. From pct plus the starts its reading cannot show (startCost), at the agents working on it plus the newcomer, each at its
// cost, the window must last MinStretchS before line, the percent agents move off at. A start is never held on it: the pick puts an
// account that fits first. agent prices the newcomer by its own pace and start.
func ShortFit(st *AccountStatus, ld *Load, pct *int, agent string, line int) (string, *float64) {
	if pct == nil {
		return "", nil
	}
	resetIn := 0.0
	if st.Short.Reset != 0 {
		resetIn = float64(st.Short.Reset) - st.NowS()
	}
	lasts := LastsS(float64(*pct)+startCost(ld, agent), float64(line), loadBurn(ld)+AgentBurn(ld, agent), resetIn)
	if lasts < MinStretchS {
		return stretchReason(st, ld, lasts, *pct, agent) + fmt.Sprintf(" to %d%% - under the %s a start is worth", line, spanF(MinStretchS)), &lasts
	}
	return "", &lasts
}

// Wall is the window an account is at its limit in: its figure, its name ("5h"), when it rolls over (0 unknown) and whether it is the
// longest window.
type Wall struct {
	Pct   int
	Label string
	Reset int64
	Long  bool
	// Refused: the vendor refused a turn at the limit, and no reading has come since.
	Refused bool
	// Until is when a refusal with no known reset stops holding the account, 0 otherwise.
	Until int64
}

// Words is the wall as the reason an account is not started on.
func (w *Wall) Words() string {
	switch {
	case w.Refused:
		return "a turn was refused there at its usage limit since the last reading"
	case w.Long:
		return fmt.Sprintf("%s usage %d%% at the wall", w.Label, w.Pct)
	}
	return fmt.Sprintf("%s usage at the wall (%d%%)", w.Label, w.Pct)
}

// AtWall is the one answer to whether an account is at its limit, nil when it is not; the shortest window first. A reading at the wall
// counts, a stale one too while its window lasts: one older than the window cannot describe it, and so does a turn the vendor refused
// at a limit since the reading (refusedWall). A missing or stale reading below the wall is the account nobody has run on lately, and the
// session about to start writes a fresh one. The start, the wake's wait, the
// pick and a launch by hand all ask it.
func (s *AccountStatus) AtWall() *Wall {
	if pct := s.ShortTrusted(); pct != nil && *pct >= ShortBlock {
		return &Wall{Pct: *pct, Label: s.Short.Label(), Reset: s.Short.Reset}
	}
	if s.Short.Pct != nil && *s.Short.Pct >= ShortBlock {
		full := false
		if s.Short.Reset != 0 {
			full = float64(s.Short.Reset) > s.NowS()
		} else {
			age := s.AgeS()
			full = age != nil && *age < float64(s.Short.Minutes*60)
		}
		if full {
			return &Wall{Pct: *s.Short.Pct, Label: s.Short.Label(), Reset: s.Short.Reset}
		}
	}
	if week := s.LongTrusted(); week != nil && *week >= LongBlock {
		return &Wall{Pct: *week, Label: s.Long.Label(), Reset: s.Long.Reset, Long: true}
	}
	return s.refusedWall()
}

// refusedLongPct is how full the longest window must have read for a refusal to be put down to it: a session fills the shortest window
// many times faster, and a wrong guess at the longest would hold the account for days.
const refusedLongPct = 90

// refusedWall is the wall a turn refused since the reading stands for (RefusedAt), nil without one. The vendor does not say which window
// refused it: it is the shortest, or the longest when that read fuller and near its end, until that one resets. When the shortest is not
// known to have been open then, the refusal stands for StaleAfterS, and the next one starts that again.
func (s *AccountStatus) refusedWall() *Wall {
	if s.RefusedAt == 0 {
		return nil
	}
	wall := &Wall{Label: "usage", Pct: WallPct, Refused: true}
	if short := s.Short; short.Pct != nil && short.Reset > s.RefusedAt {
		wall.Label, wall.Reset = short.Label(), short.Reset
		if long := s.Long; long.Pct != nil && long.Reset > s.RefusedAt && *long.Pct >= refusedLongPct && *long.Pct > *short.Pct {
			wall.Label, wall.Reset, wall.Long = long.Label(), long.Reset, true
		}
	}
	until := wall.Reset
	if until == 0 {
		until = s.RefusedAt + StaleAfterS
		wall.Until = until
	}
	if float64(until) <= s.now() {
		return nil
	}
	return wall
}

// wallFact is AtWall in the pick's words, "" when the account is not at its limit.
func wallFact(st *AccountStatus) string {
	if w := st.AtWall(); w != nil {
		return w.Words()
	}
	return ""
}

// Unfit is why a session should not be started here, when what is known says so ("" otherwise): its wall.
func Unfit(st *AccountStatus) string { return wallFact(st) }

// FitAdmission is verdict.Admit's Fits tier for one account and agent: not this vendor's, then what is known of its reading as it
// applies to the agent's model. The pick's own tiers are left to Pick.
func (e *Env) FitAdmission(acct, agent, vendor string) verdict.Admission {
	return verdict.Admit(verdict.Account{NotFor: e.NotFor(acct, vendor), Assignable: true, Wall: wallFact(e.ReadAs(acct, agent))})
}

// Reason is one account's line in a pick: why it was refused, or where it ranks. Kind is what refused it, "" for a candidate.
type Reason struct{ Account, Why, Kind string }

// The kinds of Reason.Kind.
const (
	KindEnded       = "subscription_ended"
	KindWeekCap     = "week_cap"
	KindFiveHourCap = "five_hour_cap"
	KindLogin       = "login"
	KindPaused      = "paused"
	KindOther       = "other"
	KindUnfit       = "unfit" // may take work, but another account fits a new start (startUnfit)
)

// StaleEndNote is added to an ended account's reason while it is logged in and its usage reads fresh: the subscription was likely
// renewed and the end day not changed.
const StaleEndNote = " - but it is logged in and its usage reads fresh, so this end day may be out of date"

// outrightReason is the reason of an account refused before its room is weighed; an ended one notes an end day that may be stale.
func (e *Env) outrightReason(n string, facts verdict.Account, read func(string) *AccountStatus) Reason {
	why := verdict.Admit(facts).Reasons[0]
	if !facts.Removing && !facts.Excluded && facts.NotFor == e.PausedWhy(n) {
		return Reason{n, why, KindPaused}
	}
	if facts.Removing || facts.Excluded || facts.NotFor != e.EndedWhy(n) {
		return Reason{n, why, KindOther}
	}
	if in, known := e.loginState(n); known && in {
		if !read(n).Stale() {
			why += StaleEndNote
		}
	}
	return Reason{n, why, KindEnded}
}

// pickReason is a candidate's line: its 5-hour window, its week and its standing (gap and runway), tag added.
func pickReason(st *AccountStatus, ld *Load, lasts *float64, s Standing, tag, agent string) string {
	week := st.LongTrusted()
	weekS := "unknown"
	if week != nil {
		weekS = fmt.Sprintf("%d%%", *week)
	}
	active := 0
	if ld != nil {
		active = ld.Active
	}
	if ok, why := st.RolledOver(); ok {
		return why + tag
	}
	if ok, why := st.IdleFloor(active); ok {
		return why + tag
	}
	when := "unknown"
	if st.Long.Reset != 0 {
		when = timefmt.Ago(int64(math.Max(0, float64(st.Long.Reset)-st.NowS())))
	}
	// Neither stale case above fired, so the account is live and its trusted figure is there; 0 stands for a fail-closed miss.
	trusted := 0
	if t := st.ShortTrusted(); t != nil {
		trusted = *t
	}
	var base string
	if lasts != nil {
		base = stretchReason(st, ld, *lasts, trusted, agent)
	} else {
		base = fmt.Sprintf("%s %d%%", st.Short.Label(), trusted)
	}
	return fmt.Sprintf("%s; %s %s (resets in %s); %s", base, st.Long.Label(), weekS, when, s.Words()) + tag
}

// PickOpts are what Pick is asked with.
type PickOpts struct {
	Candidates []string // nil: every account not known to be logged out
	// Bootstrap makes a logged-in account with no status file at all pickable as a last resort: nothing else could ever give it one.
	Bootstrap bool
	Exclude   map[string]string // accounts to skip and why
	Load      map[string]*Load  // nil reads it
	Agent     string
	// LiveRefresh asks one stale candidate fresh before it is refused or admitted on an old floor; only a caller about to place an
	// agent sets it, a display must not cost a network call.
	LiveRefresh bool
	Vendor      string // which vendor to pick for when no agent names one; Agent wins
}

// Pick picks the account for one more agent: among the accounts a start fits on, the largest positive week gap, else the longest runway
// (compareStanding); with none that fits, the longest runway of the rest.
// Returns the choice ("" when none can, and the caller must refuse: the fail-closed path) and every account's reason, in candidate
// order.
func (e *Env) Pick(q db.Q, o PickOpts) (string, []Reason, error) {
	model := e.modelOf(o.Agent)
	read := func(acct string) *AccountStatus { return e.Read(acct).ForModel(model) }
	names := o.Candidates
	if names == nil {
		for _, a := range paths.ListAccounts(e.Home) {
			if in, known := e.loginState(a); !known || in {
				names = append(names, a)
			}
		}
	}
	picking := o.Vendor
	if picking == "" {
		picking = team.DefaultVendor
	}
	if o.Agent != "" {
		cfg, err := e.agentConfig(o.Agent)
		if err != nil { // unreadable settings pick nowhere
			var out []Reason
			for _, n := range names {
				out = append(out, Reason{n, fmt.Sprintf("agent settings unreadable (%v)", err), KindOther})
			}
			return "", out, nil
		}
		picking, _, _ = team.Parts(cfg)
	}
	loads := o.Load
	if loads == nil {
		var err error
		if loads, err = e.ReadAll(q, ""); err != nil {
			return "", nil, err
		}
	}
	var reasons []Reason
	type cand struct {
		name  string
		st    *AccountStatus
		ld    *Load
		lasts *float64
		unfit string // why it is not a first choice for a new start (startUnfit), "" when it is
		room  int    // points left under its nearer wall: with every account past a line, the runways tie at 0
	}
	var usable []cand
	var blank []string
	refreshLeft := LiveRefreshMaxPerCall
	for _, n := range names {
		why, excluded := o.Exclude[n]
		facts := verdict.Account{Removing: paths.Removing(e.Home, n), Excluded: excluded, ExcludeWhy: why, NotFor: e.NotFor(n, picking)}
		// Before anything about room: neither kind has any to weigh, and both would otherwise reach the bootstrap list.
		if facts.Outright() {
			reasons = append(reasons, e.outrightReason(n, facts, read))
			continue
		}
		st := read(n)
		ld := loads[n]
		active := 0
		if ld != nil {
			active = ld.Active
		}
		if in, known := e.loginState(n); o.LiveRefresh && refreshLeft > 0 && e.Refresh != nil && known && in {
			// The two figures the rest of this function treats specially - a carried_old reading (refused below) and a floor IdleFloor
			// would admit on (sized below) - are asked fresh once, in place, before either decision is made on the old one.
			floor, _ := st.IdleFloor(active)
			if st.ShortSource() == "carried_old" || (st.ShortTrusted() == nil && floor) {
				refreshLeft--
				if e.Refresh(n) {
					st = read(n)
					if ld != nil { // the fresh reading shows the starts placed before it
						fresh := *ld
						fresh.Starts = 0
						ld = &fresh
					}
				}
			}
		}
		var kind string
		facts.Assignable, facts.AssignWhy, kind = st.takesWork(active)
		facts.NoReading = !st.Exists
		var lasts *float64
		var fill *int
		var unfit string
		if facts.Assignable {
			fill = startFill(st, active)
			unfit, lasts = startUnfit(st, ld, fill, o.Agent)
		}
		switch a := verdict.Admit(facts); {
		case a.Best:
			usable = append(usable, cand{n, st, ld, lasts, unfit, room(st, fill)})
		case a.NeverRun && o.Bootstrap:
			blank = append(blank, n)
			reasons = append(reasons, Reason{n, a.Reasons[0] + " (bootstrap candidate, used only if nothing else qualifies)", ""})
		case a.NeverRun:
			reasons = append(reasons, Reason{n, facts.AssignWhy, KindOther})
		default:
			reasons = append(reasons, Reason{n, a.Reasons[0], kind})
		}
	}
	if len(usable) == 0 {
		if len(blank) > 0 {
			return blank[0], reasons, nil
		}
		return "", reasons, nil
	}
	unfitReasons := func(reasons []Reason, rest []cand) []Reason {
		for _, c := range rest {
			reasons = append(reasons, Reason{c.name, c.unfit, KindUnfit})
		}
		return reasons
	}
	var fit, rest []cand
	for _, c := range usable {
		if c.unfit == "" {
			fit = append(fit, c)
		} else {
			rest = append(rest, c)
		}
	}
	if len(fit) == 0 && len(blank) > 0 {
		// A never-run account has its whole window, more than any account that does not fit.
		return blank[0], sortedByCandidate(unfitReasons(reasons, rest), names), nil
	}
	// Each account's standing; an exact tie, as where nothing is measured yet, goes to the fewer agents working there, then to the name,
	// which never moves.
	byGap := len(fit) > 0
	ranked := fit
	if !byGap {
		// None fits: the start is not held but goes where it lasts longest before a move line.
		ranked = rest
	} else {
		reasons = unfitReasons(reasons, rest)
	}
	stand := map[string]Standing{}
	for _, c := range ranked {
		stand[c.name] = standingOf(c.st, c.ld, c.lasts, o.Agent)
	}
	slices.SortStableFunc(ranked, func(a, b cand) int {
		return cmp.Or(compareStanding(stand[a.name], stand[b.name], byGap), cmp.Compare(b.room, a.room), cmp.Compare(activeOf(a.ld), activeOf(b.ld)),
			cmp.Compare(a.name, b.name))
	})
	top := stand[ranked[0].name]
	for i, c := range ranked {
		tag := ""
		switch {
		case i > 0:
		case !byGap:
			tag = " - no account fits, so the longest runway <- picked"
		case top.Known && top.Gap > 0:
			tag = " <- picked"
		default:
			tag = " - no week gap left, so the longest runway <- picked"
		}
		why := c.unfit + fmt.Sprintf("; %s, %d%% left under its wall", stand[c.name].Words(), c.room) + tag
		if byGap {
			why = pickReason(c.st, c.ld, c.lasts, stand[c.name], tag, o.Agent)
		}
		reasons = append(reasons, Reason{c.name, why, ""})
	}
	return ranked[0].name, sortedByCandidate(reasons, names), nil
}

// sortedByCandidate is reasons in the order of names, the candidates.
func sortedByCandidate(reasons []Reason, names []string) []Reason {
	order := map[string]int{}
	for i, n := range names {
		order[n] = i
	}
	sort.SliceStable(reasons, func(i, j int) bool { return order[reasons[i].Account] < order[reasons[j].Account] })
	return reasons
}

// startUnfit is why an account that may take work is not a first choice for a new start, "" when it is: at or past the lines an agent
// moves off early (states.MoveBeforePct of the 5-hour window, MoveBeforeWeekPct of the week), or its 5-hour window would not last MinStretchS
// before its line with one more agent (ShortFit). Also how long that window would last.
func startUnfit(st *AccountStatus, ld *Load, pct *int, agent string) (string, *float64) {
	why, lasts := ShortFit(st, ld, pct, agent, states.MoveBeforePct)
	if pct != nil && *pct >= states.MoveBeforePct {
		why = fmt.Sprintf("%s %d%%, at or past %d%%, where agents move off", st.Short.Label(), *pct, states.MoveBeforePct)
	} else if week := st.LongTrusted(); week != nil && *week >= states.MoveBeforeWeekPct {
		why = fmt.Sprintf("%s %d%%, at or past %d%%, where agents move off", st.Long.Label(), *week, states.MoveBeforeWeekPct)
	}
	return why, lasts
}

// room is what is left under the account's nearer wall in points: min(100 - fill, 100 - weekly use), a nil fill or unknown week as 0 used.
func room(st *AccountStatus, fill *int) int {
	left := func(v *int) int {
		if v == nil {
			return 100
		}
		return 100 - *v
	}
	return min(left(fill), left(st.LongTrusted()))
}

// startFill is the 5-hour fill a new start is judged on, nil once the window has rolled over (a fresh one). A stale reading still inside
// its window counts at the floor it was admitted on, not 0, which would prefer the account we cannot see over one we can see has room.
func startFill(st *AccountStatus, active int) *int {
	if rolled, _ := st.RolledOver(); rolled {
		return nil
	}
	pct := 0
	if t := st.ShortTrusted(); t != nil {
		pct = *t
	} else if ok, _ := st.IdleFloor(active); ok {
		pct = *st.Short.Pct
	}
	return &pct
}

// StartFit is Pick's test of one account for agent's start: why it is not a first choice (startUnfit), "" when it is. A move goes only
// where a new start fits, so the tick does not move the agent off again at once.
func (e *Env) StartFit(acct, agent string, ld *Load) string {
	st := e.ReadAs(acct, agent)
	active := 0
	if ld != nil {
		active = ld.Active
	}
	unfit, _ := startUnfit(st, ld, startFill(st, active), agent)
	return unfit
}
