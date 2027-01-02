package tick

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/workrank"
	"github.com/handline/handline/go/kit/hold"
)

// world scripts every port the tick reaches and keeps what it was asked, in order. The fakes embed their port interface and override what
// the cases touch, so a port a case should not reach panics on the nil.
type world struct {
	t     *testing.T
	calls []string
	logs  []string

	refusal string

	agents      []string
	alive       map[string]bool
	idle        bool
	reading     *AccountReading
	running     string
	status      Status
	ctxLimit    int
	atLimit     *Limit
	need        *Need
	wakeOK      bool
	wakeWhy     string
	startSaid   string
	startAlive  bool // a start leaves a session running
	waiting     bool
	resumable   bool
	relocates   bool
	shouldClose bool
	hold        bool
	closeOK     bool
	closeWhy    string
	cold        *bool
	triggers    bool     // TriggersApply
	cannotStart string   // a device's clause, "" when it can start
	ended       []string // SettleEnding
	movable     map[string]bool
	movePlan    string
	noMove      string // why MovePlan found nowhere, with movePlan ""
	moved       bool
	performOK   bool
	compactWait bool
	onHandoff   func() // runs as a handoff is performed
	onRestart   func() // runs as a restart is under way
	bgWork      bool
	subagents   string // SubagentWait's answer
	delivered   bool
	restartOK   bool
	restartSaid string
	present     bool
	statusOf    map[string]Status // ReadForAgent by account, status when absent
	labels      map[string]string // Label by account, the key when absent
}

func (w *world) call(format string, a ...any) { w.calls = append(w.calls, fmt.Sprintf(format, a...)) }
func (w *world) did(prefix string) bool {
	for _, c := range w.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

type wHost struct {
	Host
	w *world
	q db.Q
}

func (h wHost) Agents() []string           { return h.w.agents }
func (h wHost) Accounts() []string         { return nil }
func (h wHost) SessionAlive(a string) bool { return h.w.alive[a] }
func (h wHost) SessionIdle(string) bool    { return h.w.idle }
func (h wHost) MidTurn(a string) bool {
	row, _ := db.GetAgentState(h.q, a)
	return row != nil && row.State == states.Running
}
func (h wHost) RunningAccount(string) string { return h.w.running }

type wUsage struct {
	Usage
	w *world
}

func (u wUsage) AccountReading(db.Q, string) (AccountReading, bool) {
	if u.w.reading == nil {
		return AccountReading{}, false
	}
	return *u.w.reading, true
}
func (u wUsage) ReadForAgent(_, acct string) Status {
	if st, ok := u.w.statusOf[acct]; ok {
		return st
	}
	return u.w.status
}
func (u wUsage) Label(acct string) string {
	if l, ok := u.w.labels[acct]; ok {
		return l
	}
	return acct
}
func (u wUsage) ContextLimit(string, string, int64) int { return u.w.ctxLimit }
func (u wUsage) AtLimit(db.Q, string) *Limit            { return u.w.atLimit }
func (u wUsage) Settle(db.Q, string)                    { u.w.call("settle") }

type wDelivery struct {
	Delivery
	w *world
}

func (d wDelivery) NoteFailure(a, why string)                                 { d.w.call("failure %q", why) }
func (d wDelivery) TrackBackgroundWork(db.Q, string, *db.AgentState)          {}
func (d wDelivery) DeliverQueued(db.Q, string) bool                           { d.w.call("queued"); return d.w.delivered }
func (d wDelivery) NudgeForgottenResolve(db.Q, string, *db.AgentState, int64) { d.w.call("nudge") }
func (d wDelivery) SessionPresent(string) bool                                { return d.w.present }
func (d wDelivery) HasBackgroundWork(db.Q, string) bool                       { return d.w.bgWork }
func (d wDelivery) SubagentWait(string, int64) string                         { return d.w.subagents }

type wMessaging struct {
	Messaging
	w *world
}

func (m wMessaging) LandingSweep(db.Q, string)    {}
func (m wMessaging) TellUndelivered(db.Q, string) {}

type wLifecycle struct {
	Lifecycle
	w *world
}

func (l wLifecycle) WaitingFor(db.Q, string) bool { return l.w.waiting }
func (w *world) relocatesFn(string) bool          { return w.relocates }

func (l wLifecycle) Relocates(string) bool                        { return l.w.relocates }
func (l wLifecycle) ResumableWithoutTerminal(*db.AgentState) bool { return l.w.resumable }
func (l wLifecycle) WakeAgent(_ db.Q, a string) (bool, string) {
	l.w.call("wake %s", a)
	return l.w.wakeOK, l.w.wakeWhy
}
func (l wLifecycle) StartOrWakeNeeded(db.Q, string, *db.AgentState) *Need { return l.w.need }
func (l wLifecycle) WorkRank(db.Q, string, *db.AgentState) (workrank.WorkRank, error) {
	return workrank.WorkRank{Tier: 5}, nil
}
func (l wLifecycle) StartForWork(_ db.Q, a string) string {
	l.w.call("start %s", a)
	if l.w.startAlive {
		l.w.alive[a] = true
	}
	return l.w.startSaid
}
func (l wLifecycle) ColdBeforeSend(db.Q, string, *db.AgentState, int64, Status) *bool {
	return l.w.cold
}
func (l wLifecycle) ShouldClose(db.Q, string, string, *db.AgentState, int64, Status) bool {
	return l.w.shouldClose
}
func (l wLifecycle) CloseAgent(_ db.Q, a string, _ Status) (bool, string) {
	l.w.call("close %s", a)
	return l.w.closeOK, l.w.closeWhy
}
func (l wLifecycle) RestartAgent(_ db.Q, a string, _ Status, by string, applying []string, cause string, fresh bool) (bool, string) {
	how := ""
	if fresh {
		how = " fresh"
	}
	l.w.call("restart%s %s by %s for %s (%s)", how, a, by, strings.Join(applying, ","), cause)
	if l.w.onRestart != nil {
		l.w.onRestart()
	}
	return l.w.restartOK, l.w.restartSaid
}
func (l wLifecycle) RestartNow(_ db.Q, a string, _ Status, by string, applying []string, cause string) (bool, string) {
	l.w.call("restart now %s by %s for %s (%s)", a, by, strings.Join(applying, ","), cause)
	return l.w.restartOK, l.w.restartSaid
}
func (l wLifecycle) ModelRefusal(string) string { return l.w.refusal }
func (l wLifecycle) CannotStart(string) hold.Reason {
	if l.w.cannotStart == "" {
		return hold.Reason{}
	}
	return hold.Reason{Kind: hold.DeviceOffline, Cause: l.w.cannotStart}
}
func (l wLifecycle) TriggersApply(*db.AgentState) bool { return l.w.triggers }

type wHandoff struct {
	Handoff
	w *world
}

func (h wHandoff) SettleEnding(_ db.Q, a string)                  { h.w.ended = append(h.w.ended, a) }
func (h wHandoff) SettleOwedClear(db.Q, string) bool              { return false }
func (h wHandoff) RunPendingMove(db.Q, string) bool               { return false }
func (h wHandoff) Movable(kind string) bool                       { return h.w.movable[kind] }
func (h wHandoff) MovePlan(db.Q, string, string) (string, string) { return h.w.movePlan, h.w.noMove }
func (h wHandoff) MoveToRoom(db.Q, string, Trigger) bool          { h.w.call("moveroom"); return h.w.moved }
func (h wHandoff) PerformHandoff(_ db.Q, a string, t Trigger, dest string) bool {
	h.w.call("handoff %s %s %s", a, t.Kind, dest)
	if h.w.onHandoff != nil {
		h.w.onHandoff()
	}
	return h.w.performOK
}
func (h wHandoff) CompactWaits(db.Q, string) bool              { return h.w.compactWait }
func (h wHandoff) NoteHold(db.Q, string, int64) bool           { return h.w.hold }
func (h wHandoff) NoteAtCacheEdge(db.Q, string, int64, Status) { h.w.call("cacheedge") }

// newWorld is a tick over scripted ports at time 10_000 with one open agent, "a", in IDLE.
func newWorld(t *testing.T) (*Tick, *world) {
	t.Helper()
	w := &world{t: t, agents: []string{"a"}, alive: map[string]bool{"a": true}, movable: map[string]bool{}, ctxLimit: 200_000,
		triggers: true, present: true}
	q := openDB(t)
	tk := &Tick{Q: q, Log: func(s string) { w.logs = append(w.logs, s) }, Now: func() int64 { return 10_000 },
		Host: wHost{w: w, q: q}, Usage: wUsage{w: w}, Delivery: wDelivery{w: w}, Messaging: wMessaging{w: w}, Lifecycle: wLifecycle{w: w},
		Handoff: wHandoff{w: w}}
	return tk, w
}

func (w *world) logged(sub string) bool {
	for _, l := range w.logs {
		if strings.Contains(l, sub) {
			return true
		}
	}
	return false
}

func has(actions []string, sub string) bool {
	for _, a := range actions {
		if strings.Contains(a, sub) {
			return true
		}
	}
	return false
}
