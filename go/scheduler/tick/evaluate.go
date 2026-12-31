package tick

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/workrank"
	"github.com/handline/handline/go/kit/addr"
)

// Result is one tick: when it ran and what it did.
type Result struct {
	Now     int64
	Actions []string
}

// Tick is what one tick decides for each agent and the passes after them. Its fields are the ports; the unexported ones are
// state kept across ticks for the life of the process, so its log lines do not repeat after the first tick.
type Tick struct {
	Q   db.Q
	Log func(string)
	Now func() int64

	Host      Host
	Usage     Usage
	Delivery  Delivery
	Messaging Messaging
	Lifecycle Lifecycle
	Handoff   Handoff
	Login     Login
	Reconcile Reconciler
	Sweeps    Sweeps
	Passes    []NamedSweep // the guarded passes after the per-agent turns, in order
	Observe   Observe
	// View stores an agent's view at once, after SuperviseNow; nil leaves it to the next agent-view pass.
	View func(agent string)
	// Hold keeps what the tick reads of the machine (its terminals, its process table) for one Run, so its phases share one read; nil
	// holds nothing.
	Hold func() (release func())
	// Load is the machine's load average now, named on a slow tick; nil or 0 names none.
	Load func() float64
	// OnSlow takes the line a slow tick logs; nil takes none.
	OnSlow func(line string)

	recovered       bool // one account recovery per pass, so the next pick sees the new start's load
	said, saidClose map[string]string
	spans           []span // this tick's stages and what each took (timed)
}

// NamedSweep is one of the tick's guarded passes: its name is how a failure is logged.
type NamedSweep struct {
	Name string
	Run  func(q db.Q, now int64) error
}

func (t *Tick) logf(format string, a ...any) { t.Log(fmt.Sprintf(format, a...)) }

// check and must turn a database error inside one agent's turn into that agent's failure, caught in Run.
type failure struct{ err error }

func check(err error) {
	if err != nil {
		panic(failure{err})
	}
}

func must[T any](v T, err error) T {
	check(err)
	return v
}

func must2[A, B any](a A, b B, err error) (A, B) {
	check(err)
	return a, b
}

func must3[A, B, C any](a A, b B, c C, err error) (A, B, C) {
	check(err)
	return a, b, c
}

// guard runs f and returns the error it panicked with through check, nil otherwise.
func guard(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if fl, ok := r.(failure); ok {
				err = fl.err
			} else if e, ok := r.(error); ok {
				err = e // a port that fails by panicking is this agent's failure
			} else {
				err = fmt.Errorf("panic: %v", r)
			}
		}
	}()
	f()
	return nil
}

func (t *Tick) init() {
	if t.said == nil {
		t.said, t.saidClose = map[string]string{}, map[string]string{}
	}
}

// sayOnce logs what holds key's restart back, once per reason: it comes round every tick.
func (t *Tick) sayOnce(key, why string) {
	t.init()
	if t.saidClose[key] != why {
		t.saidClose[key] = why
		t.logf("%s", why)
	}
}

// QueuedOrIdle writes QUEUED when an agent with no open session has something that has not reached it, IDLE otherwise - and returns which.
// Shared by every writer of a due wake_at: QUEUED is waiting to start, which an open session never is.
func QueuedOrIdle(q db.Q, agent, when string) (string, error) {
	n, err := db.UnreachedCount(q, agent)
	if err != nil {
		return "", err
	}
	row, err := db.GetAgentState(q, agent)
	if err != nil {
		return "", err
	}
	_, open := row.Session()
	if open {
		return states.Idle, db.SetAgentState(q, agent, states.Idle, 0, when)
	}
	if n > 0 {
		return states.Queued, db.SetAgentState(q, agent, states.Queued, 0, when)
	}
	return states.Idle, db.SetAgentState(q, agent, states.Idle, 0, when+"; no requests waiting")
}

// confirmedReading is the reading, unless the running process is on another account: the column names where a move sent the agent, the
// process is where it is, so the process wins and the column is set right.
func (t *Tick) confirmedReading(agent string, reading *AccountReading) *AccountReading {
	actual := t.Host.RunningAccount(agent)
	if reading == nil || actual == "" || actual == reading.Account {
		return reading
	}
	t.logf("  %s: recorded on %s but its process is on %s - judging it there", agent, reading.Account, actual)
	must(db.AddEvent(t.Q, agent, "account_mismatch", db.KV{K: "recorded", V: reading.Account}, db.KV{K: "running", V: actual}))
	check(db.SetAccount(t.Q, agent, actual, "recorded"))
	return &AccountReading{actual, "recorded"}
}

func (t *Tick) accountReading(agent string) *AccountReading {
	r, ok := t.Usage.AccountReading(t.Q, agent)
	if !ok {
		return nil
	}
	return &r
}

// Supervise is one agent's turn in a tick, its own function so that all of it sits inside the single guard in Run that treats a failure
// as this agent's failure.
func (t *Tick) Supervise(agent string, now int64, actions *[]string) {
	t.supervise(agent, now, actions, false)
}

// compactAsked is who asked this agent to compact (session.compact), "" when no one did or a handoff or a fresh session the daemon
// started came after the ask (a resume, or Claude Code's own compaction, does not count). A level read, as FreshDue is: a turn under way, a
// note not written yet or a handoff too soon after the last only put it off to a later tick.
func compactAsked(q db.Q, agent string) string {
	_, payload, ok := must3(db.LastEvent(q, agent, states.CompactAskedKind))
	if !ok {
		return ""
	}
	at, _ := must2(db.LastEventTS(q, agent, states.CompactAskedKind))
	var fresh int
	check(q.QueryRow("SELECT COUNT(*) FROM session_starts WHERE agent = ? AND resumed = 0 AND ts >= ?", agent, at).Scan(&fresh))
	if fresh > 0 {
		return ""
	}
	if h := must(db.LatestHandoff(q, agent)); h != nil && h.Updated > at {
		return ""
	}
	if by, _ := payload["by"].(string); by != "" {
		return by
	}
	return must(addr.OwnerOf(q, agent))
}

// handOff performs the handoff trig fired, to dest when it is set, stalls an agent whose recovery keeps failing, and starts the next
// session at once when the park's wake is already due.
func (t *Tick) handOff(agent string, trig Trigger, dest string, actions *[]string) bool {
	q := t.Q
	ok := t.Handoff.PerformHandoff(q, agent, trig, dest)
	suffix := ""
	if !ok {
		suffix = " -> degraded"
	}
	*actions = append(*actions, fmt.Sprintf("%s: handoff (%s)%s", agent, trig.Kind, suffix))

	// 8.6: raise to the founder only after repeated automatic recovery failed. A handoff that went well is no failure to stall on; the
	// failure that did not clear was written as a try of the agent's stop (Mover.park), which stalls it at the third.
	if row := must(db.GetAgentState(q, agent)); !ok && row != nil && row.State == states.Stalled {
		*actions = append(*actions, fmt.Sprintf("%s: STALLED after %d failures", agent, row.StopTries))
		t.logf("  %s: STALLED - needs a human", agent)
	}
	// A handoff parks the agent with its wake already due: start the new session now, not at the next poll.
	if fresh := must(db.GetAgentState(q, agent)); fresh != nil && fresh.State == states.Parked && fresh.WakeAt.Valid &&
		fresh.WakeAt.Int64 != 0 && fresh.WakeAt.Int64 <= t.Now() {
		t.supervise(agent, t.Now(), actions, true)
	}
	return ok
}

// earlyTrigger fires once the agent's account is at states.MoveBeforePct of its 5-hour window or its week line (states.WeekLine), and
// MovePlan picks an account under both, which is dest; never on an assumed account.
func (t *Tick) earlyTrigger(agent string, reading *AccountReading, st Status) (Trigger, string) {
	if reading == nil || reading.Source == "assumed" {
		return Trigger{}, ""
	}
	at := func(v *int, line int) bool { return v != nil && *v >= line }
	over := func(s Status) bool {
		return at(s.ShortTrusted, states.MoveBeforePct) || at(s.LongTrusted, states.WeekLine(s.WeekLine))
	}
	if !over(st) || !t.Handoff.Movable(states.EarlyUsageTrigger) {
		return Trigger{}, ""
	}
	dest, _ := t.Handoff.MovePlan(t.Q, agent, states.EarlyUsageTrigger)
	if dest == "" || over(t.Usage.ReadForAgent(agent, dest)) {
		return Trigger{}, ""
	}
	why := fmt.Sprintf("5h window %d%% >= %d", *st.ShortTrusted, states.MoveBeforePct)
	if !at(st.ShortTrusted, states.MoveBeforePct) {
		why = fmt.Sprintf("weekly window %d%% >= %d", *st.LongTrusted, states.WeekLine(st.WeekLine))
	}
	return Trigger{true, states.EarlyUsageTrigger, why}, dest
}

// StartWaiting is, at daemon start, bringing up at once every agent that has work waiting and no session: the tick would, but only after
// its usage polls and each agent in turn, and a reboot leaves every agent in that state. It runs the sweep first, so a terminal the reboot
// killed is dropped and the agent started in its worktree.
func (t *Tick) StartWaiting() []string {
	t.init()
	var actions []string
	t.Reconcile.Sweep(t.Q, &actions)
	for _, agent := range t.rankedAgents(t.Host.Agents()) {
		err := guard(func() {
			row := must(db.GetAgentState(t.Q, agent))
			need := t.Lifecycle.StartOrWakeNeeded(t.Q, agent, row)
			switch {
			case need != nil && need.Kind == "start":
				actions = append(actions, t.Lifecycle.StartForWork(t.Q, agent))
			case need != nil:
				if ok, why := t.Lifecycle.WakeAgent(t.Q, agent); ok {
					actions = append(actions, agent+": woken at start")
				} else if why != WakePending {
					actions = append(actions, fmt.Sprintf("%s: could not wake - %s", agent, why))
				}
			}
		})
		if err != nil { // one agent's failure is not the start's
			t.logf("  %s: start for waiting work failed: %v", agent, err)
		}
	}
	return actions
}

// Sweep is the reconcile pass alone, between ticks.
func (t *Tick) Sweep() {
	t.init()
	var actions []string
	t.Reconcile.Sweep(t.Q, &actions)
}

// SuperviseNow is the turns of those of the agents the tick supervises, between ticks, on the last tick's readings.
func (t *Tick) SuperviseNow(agents []string) {
	now := t.Now()
	var actions []string
	for _, agent := range t.rankedAgents(t.Host.Agents()) {
		if !slices.Contains(agents, agent) {
			continue
		}
		if err := guard(func() { t.Supervise(agent, now, &actions) }); err != nil {
			t.Reconcile.StallAgent(t.Q, agent, &actions, err, "error")
		}
		if t.View != nil {
			t.View(agent)
		}
	}
}

// guarded runs one of the tick's passes: its failure is logged under its name and is not the tick's failure.
func (t *Tick) guarded(name string, f func() error) {
	var err error
	t.timed(name, func() {
		if p := guard(func() { err = f() }); p != nil {
			err = p
		}
	})
	if err != nil {
		t.logf("  %s: %v", name, err)
	}
}

// Run is one tick.
func (t *Tick) Run() (Result, error) {
	t.recovered = false
	t.init()
	began, cpu := time.Now(), ProcessCPU()
	defer func() { t.logSlow(time.Since(began), ProcessCPU()-cpu) }()
	if t.Hold != nil {
		defer t.Hold()()
	}
	now := t.Now()
	var actions []string
	q := t.Q

	// Before anything is decided on what we believe, check what is true.
	t.timed("reconcile", func() { t.Reconcile.Sweep(q, &actions) })

	// And what is true includes the two readings every decision below is made on. Both are pulls (D11), so they start here; the usage
	// read runs beside the loop and its reading counts from the tick after it lands.
	var snapErr error
	t.timed("snapshots", func() { snapErr = t.Sweeps.CollectSnapshot(q) })
	if snapErr != nil {
		return Result{now, actions}, fmt.Errorf("collect snapshots: %w", snapErr)
	}
	var pollErr error
	t.timed("usage poll", func() { pollErr = t.Sweeps.PollUsage(q) })
	if pollErr != nil { // a failure outside any one account is not the tick's failure either
		t.logf("  usage: poll failed: %v", pollErr)
	}

	// Link a file added to shared/.claude into accounts registered before it.
	if t.Sweeps.RelinkAccounts != nil {
		if relinked, err := t.Sweeps.RelinkAccounts(); err != nil {
			t.logf("  relink: %v", err)
		} else {
			for _, acct := range sortedKeys(relinked) {
				t.logf("  relinked %s: %s", acct, strings.Join(relinked[acct], ", "))
			}
		}
	}

	// A handoff past its deadline must fail here, not only at startup.
	actions = append(actions, t.Reconcile.ExpireHandoffs(q)...)

	for _, agent := range t.rankedAgents(t.Host.Agents()) {
		var err error
		t.timed("supervise", func() { err = guard(func() { t.Supervise(agent, now, &actions) }) })
		if err != nil {
			// A real failure, not a resource shortage: bad config, unreadable status, a host call that failed. Catching it per agent is
			// the point - supervising one agent is not allowed to end supervision of every agent after it in the list.
			t.Reconcile.StallAgent(q, agent, &actions, err, "error")
		}
	}

	t.guarded("no room", t.noRoomOver)
	t.timed("blocked sweep", func() { t.Sweeps.BlockedSweep(q, now) })
	for _, s := range t.Passes {
		s := s
		t.guarded(s.Name, func() error { return s.Run(q, now) })
	}
	t.timed("observe", t.observe)
	return Result{now, actions}, nil
}

// rankedAgents orders starts without letting one unreadable agent stop the pass.
func (t *Tick) rankedAgents(agents []string) []string {
	type ranked struct {
		agent string
		rank  workrank.WorkRank
	}
	items := make([]ranked, 0, len(agents))
	for _, agent := range agents {
		item := ranked{agent: agent, rank: workrank.WorkRank{Tier: 5}}
		err := guard(func() {
			row := must(db.GetAgentState(t.Q, agent))
			item.rank = must(t.Lifecycle.WorkRank(t.Q, agent, row))
		})
		if err != nil {
			t.sayOnce("rank:"+agent, fmt.Sprintf("%s: could not rank waiting work: %v", agent, err))
		}
		items = append(items, item)
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i].rank, items[j].rank
		if a.Tier != b.Tier {
			return a.Tier < b.Tier
		}
		return a.Tier < 5 && a.Since < b.Since
	})
	out := make([]string, len(items))
	for i, item := range items {
		out[i] = item.agent
	}
	return out
}

// observe records each account's reading and learns from them and the token log: the usage samples, the dollar pace and the account
// factors. After the agents, so it sees the states this tick left.
func (t *Tick) observe() {
	q := t.Q
	accounts := t.Host.Accounts()
	for _, acct := range accounts {
		st := t.Observe.ReadAccount(acct)
		if err := t.Observe.RecordUsageSample(q, acct, st); err != nil {
			t.logf("  sample: %s: %v", acct, err)
		}
	}
	if err := t.Observe.PruneUsageSamples(q); err != nil {
		t.logf("  sample: prune failed: %v", err)
	}
	for _, acct := range accounts {
		if err := t.Observe.IngestTokens(q, acct); err != nil {
			t.logf("  tokens: %s: %v", acct, err)
		}
	}
	if err := t.Observe.PruneTokens(q); err != nil {
		t.logf("  tokens: prune failed: %v", err)
	}
	if err := t.Observe.RefreshDollarPace(q); err != nil {
		t.logf("  sample: dollar pace failed: %v", err)
	}
	if err := t.Observe.RefreshFactors(q); err != nil {
		t.logf("  sample: account factors failed: %v", err)
	}
}

func sortedKeys(m map[string][]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
