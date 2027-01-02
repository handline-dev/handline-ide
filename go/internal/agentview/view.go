// Package agentview writes the stored view of each structured agent (agent_view), which agents.list and agent.get serve. A terminal
// agent's row is never touched.
package agentview

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/status"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

// DetailCap bounds the text drawn beside a state word (the contract's state_detail).
const DetailCap = 40

// titleCap bounds needs_you's title; textCap its text and detail, which the card wraps: generous, but a raw reason cannot grow the view,
// its log or a push without end.
const (
	titleCap = 40
	textCap  = 1000
)

// Sessions is the structured sessions the daemon owns.
type Sessions interface {
	Structured(agent string) bool
	Alive(agent string) bool
	// Busy: a turn is running or waits on a permission answer.
	Busy(agent string) bool
}

// Background is what the supervisor knows of an agent's background work and why typing at it would only spend quota.
type Background interface {
	HasBackgroundWork(q db.Q, agent string) (bool, error)
	BgSince(q db.Q, agent string) (int64, bool, error)
	BgStale(q db.Q, agent string, now int64) (bool, error)
	BgToldAt(q db.Q, agent string) (int64, error)
	// BgOwesNothing: no queued request, no open ask, no task it is doing. Background work then leaves it idle, else it is working.
	BgOwesNothing(q db.Q, agent string) (bool, error)
	WallReason(q db.Q, agent string, row *db.AgentState) (string, error)
}

// Wakes is the lifecycle's judgement of a closed agent.
type Wakes interface {
	WouldWake(row *db.AgentState) (bool, error)
	CacheExpired(agent string) (bool, error)
	RestartRetryNote(agent string, row *db.AgentState) (string, error)
}

// Prompts is the permission prompts an agent has open.
type Prompts interface {
	OpenBlockOf(agent string) (*prompts.Block, error)
}

// NeedsYou is a decision only a person at the agent's terminal can make, as the spec's needs_you says it: what kind, since when, one line
// of what it is, and which signal told (hook or session). It comes from the hooks and the session's own file, never from the screen.
type NeedsYou struct {
	Kind, Source, Title, Text string
	Since                     int64
	// Detail is the daemon's own words behind Text (a launcher's reason), for a Details fold; "" for none.
	Detail string
}

// Env is everything a view is made from. The function fields are the facts that live outside the database.
type Env struct {
	Q    db.Q
	Home string
	// ToolUpdate is an old CLI that holds this agent's next session, if any.
	ToolUpdate func(agent string) any
	Sessions
	Background
	Wakes
	Prompts
	// NeedsYou is the decision an agent waits on, nil for none. Nil is no source: no agent needs anyone.
	NeedsYou  func(agent string) *NeedsYou
	Agents    func() []string
	Config    func(agent string) (model, effort string, ok bool)
	Account   func(agent string) (string, error)
	CacheLeft func(agent string, now float64) (left float64, ok bool, err error)
	CtxPct    func(agent, account string) *int // nil: no trusted reading
	// PaneRuns is whether the terminal pane agent's row names is up with something other than its shell in front: the launch typed into a
	// pane's shell, so a claude that died leaves the pane up with the shell. Nil is never, so nothing reads as starting.
	PaneRuns func(agent string) bool
	Now      func() int64
	Log      func(string)
	// Registered is every registered agent, structured or not: an agent is gone when it is not in it. Nil is Agents.
	Registered func() []string
	// Holds is every condition that holds agent now (package hold): the pause, its machine, an account's wall or a blocking task, read
	// again at each ask. Nil holds nothing.
	Holds func(agent string, row *db.AgentState) hold.List
	// LoginStatus returns the seat's wait reason and the login that would allow a new session.
	LoginStatus func(agent string, row *db.AgentState) (why string, login any)
	// Reading, when set, gives one pass over every agent (Refresh) the three facts above that weigh the accounts, answering from one reading
	// of their loads: asked one by one, each waiting agent reads them all again, and many waiting at once make the pass take seconds.
	Reading func() Facts
	// Doing is the running turn's newest tool call (its line and when it began), ok false for none. Nil is none.
	Doing func(agent string) (text string, at int64, ok bool)
	// Subagents names agent's own subagents still running past its turn ("its 2 subagents"), "" for none. Nil is none.
	Subagents func(agent string, now int64) string
	// Jobs is what runs behind agent's prompt now, oldest first (AgentView.background). Nil is nothing.
	Jobs func(agent string, now int64) []Job
	// Servers is the TCP servers agent's processes listen on, lowest port first (AgentView.servers). Nil is none.
	Servers func(agent string) []procload.Server
	// ServerJobs is which listed job runs each server, by port: the job whose process group holds the server's process. Nil is none.
	ServerJobs func(agent string, jobs []Job, servers []procload.Server) map[int]string
	// Screens is the agent's open screen sources and whether each is in use (AgentView.screens). Nil is none.
	Screens func(agent string) []any
	// LimitWait is the wait at a usage limit agent is in, nil for none: the status and limit_wait are made from the one answer. Nil is
	// never.
	LimitWait func(agent string, row *db.AgentState) *LimitWait
	// Away is the machine agent's session is on while that machine is offline, and since when (unix seconds); "" while it is not. Nil is
	// never.
	Away func(agent string) (machine string, since int64)
	// HeldOn is AgentView.held_on: the other machine agent's session is on, nil on this one. Nil is never.
	HeldOn func(agent string) any
	// LimitDialogOwned is whether the dialog on agent's screen is the usage-limit one and the daemon is handling that wall, so it is no
	// person's to answer. Nil is never.
	LimitDialogOwned func(agent string) bool

	writing sync.Map // agent -> *sync.Mutex held while its view is worked out and stored
}

// Facts is Env's Holds, LoginStatus and LimitWait as one view or one pass reads them.
type Facts struct {
	Holds       func(agent string, row *db.AgentState) hold.List
	LoginStatus func(agent string, row *db.AgentState) (why string, login any)
	LimitWait   func(agent string, row *db.AgentState) *LimitWait
}

func (e *Env) facts() Facts { return Facts{e.Holds, e.LoginStatus, e.LimitWait} }

// LimitWait is AgentView.limit_wait with what only the view makes of it.
type LimitWait struct {
	Account, Cause string
	// Since and Until are unix seconds, Until 0 when not known.
	Since, Until         int64
	Text                 string // the status line
	Accounts, OtherTools []string
	First                *AccountReset
}

// AccountReset is an account at its limit and when it is free, 0 when not known.
type AccountReset struct {
	Account string
	Until   int64
}

func (e *Env) limitWait(agent string, row *db.AgentState, facts Facts) *LimitWait {
	if row == nil || facts.LimitWait == nil {
		return nil
	}
	return facts.LimitWait(agent, row)
}

func limitWaitView(w *LimitWait) any {
	if w == nil {
		return nil
	}
	until := func(at int64) any {
		if at == 0 {
			return nil
		}
		return stamp(at)
	}
	var first any
	if w.First != nil {
		first = map[string]any{"account": w.First.Account, "until": until(w.First.Until)}
	}
	return map[string]any{"account": w.Account, "since": stamp(w.Since), "until": until(w.Until),
		"accounts": append([]string{}, w.Accounts...), "other_tools": append([]string{}, w.OtherTools...), "first_reset": first}
}

// Job is one BackgroundJob: kind shell, monitor or subagent, a shell's job id ("" when not recorded), its label, when it started, and
// for a subagent whether the turn waits on it.
type Job struct {
	Kind, ID, Label string
	Since           int64
	Foreground      *bool
	Server          int // the port of the server it runs, 0 for none: the server's row is where it shows
}

func (e *Env) jobs(agent string, now int64) []Job {
	if e.Jobs == nil {
		return nil
	}
	return e.Jobs(agent, now)
}

func serversView(servers []procload.Server, jobOf map[int]string) []any {
	out := []any{}
	for _, s := range servers {
		m := map[string]any{"port": s.Port, "address": s.Addr, "command": s.Command, "pid": s.PID, "since": stamp(s.Since), "page": s.Page}
		if id := jobOf[s.Port]; id != "" {
			m["job"] = id
		}
		out = append(out, m)
	}
	return out
}

func jobsView(jobs []Job) []any {
	out := []any{}
	for _, j := range jobs {
		m := map[string]any{"kind": j.Kind, "label": j.Label, "since": stamp(j.Since)}
		if j.ID != "" {
			m["id"] = j.ID
		}
		if j.Foreground != nil {
			m["foreground"] = *j.Foreground
		}
		if j.Server > 0 {
			m["server"] = j.Server
		}
		out = append(out, m)
	}
	return out
}

// jobsText names the work for the status's background text: the labels, joined.
func jobsText(jobs []Job) string {
	labels := make([]string, len(jobs))
	for i, j := range jobs {
		labels[i] = j.Label
	}
	return strings.Join(labels, " · ")
}

// servers is agent's servers for its view, and marks each job that runs one with its port.
func (e *Env) servers(agent string, jobs []Job) []any {
	if e.Servers == nil {
		return []any{}
	}
	listed := e.Servers(agent)
	var jobOf map[int]string
	if e.ServerJobs != nil && len(jobs) > 0 && len(listed) > 0 {
		jobOf = e.ServerJobs(agent, jobs, listed)
		for i := range jobs {
			for port, id := range jobOf {
				if id != "" && id == jobs[i].ID && (jobs[i].Server == 0 || port < jobs[i].Server) { // of several, the lowest port
					jobs[i].Server = port
				}
			}
		}
	}
	return serversView(listed, jobOf)
}

func (e *Env) heldOn(agent string) any {
	if e.HeldOn == nil {
		return nil
	}
	return e.HeldOn(agent)
}

func (e *Env) screens(agent string) []any {
	if e.Screens == nil {
		return []any{}
	}
	return e.Screens(agent)
}

func (e *Env) now() int64 {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now().Unix()
}

func (e *Env) logf(msg string) {
	if e.Log != nil {
		e.Log(msg)
	}
}

func stamp(epoch int64) any {
	return time.Unix(epoch, 0).UTC().Format("2006-01-02T15:04:05Z")
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		s = string(r[:n])
		if open := strings.LastIndex(s, "<@"); open > strings.LastIndex(s, ">") {
			s = strings.TrimRight(s[:open], " (,") // a <@key> ref cut in two is dropped, not half shown
		}
	}
	return s
}

// roleLine is the first line of the agent's role that is not blank and not a heading, as one line.
func (e *Env) roleLine(name string) string {
	b, err := team.AgentInstruction(e.Q, name, db.PartRole)
	if err != nil {
		return ""
	}
	for _, ln := range strings.Split(b, "\n") {
		if t := strings.TrimSpace(ln); t != "" && !strings.HasPrefix(strings.TrimLeft(ln, " \t"), "#") {
			return clip(textsafe.Oneline(t), 160)
		}
	}
	return ""
}

// promptHeadline is what an open prompt is, in one line; dir is the agent's own folder.
func promptHeadline(b *prompts.Block, dir string) string {
	if b.Kind == "permission" {
		tool, _ := b.Detail["tool"].(string)
		if tool == "" {
			tool = "tool"
		}
		cmd, _ := b.Detail["command"].(string)
		return AskLine(tool, cmd, dir)
	}
	if b.Title != "" {
		return b.Title
	}
	return b.Kind
}

// must panics with err, which Compute turns back into its returned error.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func must2[A, B any](a A, b B, err error) (A, B) {
	if err != nil {
		panic(err)
	}
	return a, b
}

func (e *Env) backgroundDetail(agent string, now int64) string {
	since, has := must2(e.BgSince(e.Q, agent))
	out := "background work"
	if has && since != 0 {
		out = "background " + timefmt.Ago(now-since)
	}
	if must(e.BgStale(e.Q, agent, now)) {
		out += ", stale"
	}
	if must(e.BgToldAt(e.Q, agent)) != 0 {
		out += ", told to finish or stop it"
	}
	return out
}

func (e *Env) needs(agent string) *NeedsYou {
	if e.NeedsYou == nil {
		return nil
	}
	return e.NeedsYou(agent)
}

// word is the state word the screens draw (RUNNING, IDLE, PENDING, MOVING, DIALOG, FATAL) and its detail.
func (e *Env) word(agent string, row *db.AgentState, now int64, needs *NeedsYou, prompt *prompts.Block) (string, string) {
	if row == nil {
		return "IDLE", ""
	}
	if prompt != nil {
		return "DIALOG", clip(textsafe.Oneline(promptHeadline(prompt, worktreepaths.RecordedPath(row.Worktree.String))), DetailCap)
	}
	if needs != nil {
		return "DIALOG", clip(textsafe.Oneline(needs.Text), DetailCap)
	}
	state, detail := row.State, row.Detail.String
	if state == states.Stalled {
		return "FATAL", clip(textsafe.Oneline(detail), DetailCap)
	}
	if down := must(e.RestartRetryNote(agent, row)); down != "" {
		return "PENDING", clip(textsafe.Oneline(down), DetailCap)
	}
	switch state {
	case states.Running, states.Handoff:
		return "RUNNING", ""
	case states.Queued:
		if states.ParkReason(row) == verdict.ParkMoving {
			return "MOVING", ""
		}
		if e.Busy(agent) && e.Alive(agent) {
			return "RUNNING", ""
		}
		if sub := e.subagents(agent, now); sub != "" {
			return "RUNNING", sub
		}
		if must(e.HasBackgroundWork(e.Q, agent)) {
			return e.backgroundWord(agent, now)
		}
		return "PENDING", ""
	case states.Parked, states.Degraded:
		if states.ParkReason(row) == verdict.ParkMoving {
			return "MOVING", ""
		}
		if e.Alive(agent) && e.Busy(agent) { // a message woke it: the turn runs whatever the parked row says
			return "RUNNING", ""
		}
		if !row.WakeAt.Valid || row.WakeAt.Int64 == 0 {
			return "PENDING", ""
		}
		if state == states.Parked && states.ParkReason(row) != verdict.ParkByHand && must(db.UnreachedCount(e.Q, agent)) == 0 {
			return "IDLE", ""
		}
		if row.WakeAt.Int64 <= now {
			return "PENDING", "due"
		}
		return "PENDING", timefmt.Stamp(row.WakeAt.Int64, timefmt.Clock)
	}
	closed := row.Closed()
	if state == states.Idle && !closed && e.Alive(agent) && e.Busy(agent) {
		return "RUNNING", ""
	}
	if state == states.Idle && closed && must(e.WouldWake(row)) { // work waits for it: it is not off, its start is pending
		return "PENDING", ""
	}
	if sub := e.subagents(agent, now); state == states.Idle && !closed && sub != "" {
		return "RUNNING", sub
	}
	if state == states.Idle && must(e.HasBackgroundWork(e.Q, agent)) {
		return e.backgroundWord(agent, now)
	}
	return "IDLE", ""
}

// subagents is the agent's own subagents running past its turn: it waits for them, whatever it owes.
func (e *Env) subagents(agent string, now int64) string {
	if e.Subagents == nil {
		return ""
	}
	return e.Subagents(agent, now)
}

// backgroundWord is the screen word of an agent at its prompt with background work, with what runs: RUNNING while it owes something,
// since it may be waiting on the work to carry on, else IDLE. The only RUNNING with a detail, which is how status tells it from a turn.
func (e *Env) backgroundWord(agent string, now int64) (string, string) {
	if !must(e.BgOwesNothing(e.Q, agent)) {
		return "RUNNING", e.backgroundDetail(agent, now)
	}
	return "IDLE", e.backgroundDetail(agent, now)
}

// wire is the spec's lower-case word for a screen word. A PENDING row is parked when a wake time stands in the way and queued when
// only the next tick does; an idle row with no live session is no_terminal, the spec's word for nothing to show.
func (e *Env) wire(agent string, row *db.AgentState, word, detail string) (string, string) {
	switch word {
	case "RUNNING":
		return "running", detail
	case "DIALOG":
		return "waiting", detail
	case "FATAL":
		return "stalled", detail
	case "MOVING":
		return "parked", states.MovingMark
	case "PENDING":
		timed := row != nil && (row.State == states.Parked || row.State == states.Degraded) &&
			row.WakeAt.Valid && row.WakeAt.Int64 != 0 && must(e.RestartRetryNote(agent, row)) == ""
		if timed {
			return "parked", detail
		}
		return "queued", detail
	}
	if row == nil || !e.Alive(agent) {
		return "no_terminal", detail
	}
	return "idle", detail
}

// LaunchShellGraceS is how long a launch the daemon began reads as starting while its pane still shows a shell: the launch line runs at
// that shell, through hl's bash wrapper, and under load it can take many seconds to become claude.
const LaunchShellGraceS = 60

// starting is whether a launch of agent is in progress, from what is recorded: the daemon began it (a launching event) or hl launch kept
// the start (session_starts) just before it became claude, and nothing of db.LaunchOver has come since. The pane must still run something
// other than its shell, as a launch that died is back at the shell, except within LaunchShellGraceS of the daemon's own launching event.
func (e *Env) starting(agent string) bool {
	if e.PaneRuns == nil {
		return false
	}
	kept, ok := must2(db.LastSessionStartTS(e.Q, agent))
	begun, began := must2(db.LastEventTS(e.Q, agent, "launching"))
	if !ok && !began {
		return false
	}
	if last, over := must2(db.LastEventOfTS(e.Q, agent, db.LaunchOver)); over && last >= max(kept, begun) {
		return false
	}
	return (began && begun >= kept && e.now()-begun < LaunchShellGraceS) || e.PaneRuns(agent)
}

// MakingGraceS is how long a worktree being made reads as making while no launch follows: the project's setup in it can take minutes.
const MakingGraceS = 900

// makingDetail is the detail of a starting agent whose worktree is being made.
const makingDetail = "making its worktree"

// making is whether agent's worktree is being made for its start (db.MakingWorktree), no launch nor session begun since, nor the start
// over (a launch that ended, or no worktree to start in).
func (e *Env) making(agent string) bool {
	at, ok := must2(db.LastEventTS(e.Q, agent, db.MakingWorktree))
	if !ok || e.now()-at >= MakingGraceS {
		return false
	}
	kept, _ := must2(db.LastSessionStartTS(e.Q, agent))
	begun, _ := must2(db.LastEventTS(e.Q, agent, "launching"))
	over, _ := must2(db.LastEventOfTS(e.Q, agent, append([]string{db.NoWorktree}, db.LaunchOver...)))
	return at >= max(kept, begun) && at > over
}

// waiting is who waits for the person on agent, and the prompt open in its session: read once, so the word and needs_you agree; an agent
// with no row waits for nobody.
func (e *Env) waiting(agent string, row *db.AgentState, facts Facts) (needs *NeedsYou, prompt *prompts.Block) {
	if row != nil {
		needs = e.needs(agent)
	}
	prompt = must(e.OpenBlockOf(agent))
	if e.ownsLimitDialog(agent, row, needs, prompt) {
		prompt = nil
		if needs != nil && needs.Source != "daemon" {
			needs = nil
		}
	}
	return needs, prompt
}

// stateOf is the view's state and detail from the word of agent's row.
func (e *Env) stateOf(agent string, row *db.AgentState, word, detail string, handoff any) (string, string) {
	if word == "IDLE" && detail == "" && row != nil {
		wait := must(db.ChildWait(e.Q, agent))
		if wait == "" {
			wait = must(db.BlockWait(e.Q, agent))
		}
		detail = clip(textsafe.Oneline(wait), DetailCap)
	}
	state, detail := e.wire(agent, row, word, detail)
	// A restart parks the agent only until its next session begins: it waits for no time, so it is queued, and starting once launched.
	if h, ok := handoff.(map[string]any); ok && state == "parked" && h["phase"] == "starting" && h["cause"] != "move" {
		state, detail = "queued", ""
	}
	if state == "no_terminal" || state == "idle" || state == "queued" {
		switch {
		case e.starting(agent):
			state, detail = "starting", ""
		case e.making(agent):
			state, detail = "starting", makingDetail
		}
	}
	return state, detail
}

// doingTask is the task agent holds in doing, nil for none: current_task is set at delivery and cleared after done, so it can name a
// queued or ended one.
func (e *Env) doingTask(agent string) any {
	if tid, ok := must2(db.CurrentTask(e.Q, agent)); ok {
		if t := must(db.GetTask(e.Q, tid)); t != nil && must(db.TaskState(e.Q, t)) == "doing" {
			return map[string]any{"id": t.ID, "title": t.Title}
		}
	}
	return nil
}

// Compute is the view of one agent.
func (e *Env) Compute(agent string) (map[string]any, error) { return e.compute(agent, e.facts()) }

func (e *Env) compute(agent string, facts Facts) (view map[string]any, err error) {
	defer func() {
		if r := recover(); r != nil {
			re, ok := r.(error)
			if !ok {
				panic(r)
			}
			view, err = nil, re
		}
	}()
	now := e.now()
	row := must(db.GetAgentState(e.Q, agent))
	needs, prompt := e.waiting(agent, row, facts)
	word, detail := e.word(agent, row, now, needs, prompt)
	handoff := must(e.handoffView(agent, row, now))
	state, detail := e.stateOf(agent, row, word, detail, handoff)

	var model, effort any
	if e.Config != nil {
		if m, f, ok := e.Config(agent); ok {
			model, effort = m, f
		}
	}
	var since any
	if row != nil {
		since = stamp(row.Updated)
	}
	var bg any
	if at, has := must2(e.BgSince(e.Q, agent)); has {
		bg = stamp(at)
	}
	var compactWaiting any
	if at := must(db.CompactDueSince(e.Q, agent)); at != 0 {
		compactWaiting = stamp(at)
	}
	var cache any
	warm := false
	if e.CacheLeft != nil {
		if left, ok, err := e.CacheLeft(agent, float64(now)); err != nil {
			return nil, err
		} else if ok {
			cache, warm = stamp(now+int64(left)), left > 0
		}
	}
	task := e.doingTask(agent)
	var account, ctx any
	if e.Account != nil {
		if a := must(e.Account(agent)); a != "" {
			// At rest past its cache's life it is on no account: its next wake goes wherever has the most headroom.
			if warm || state == "running" || state == "starting" {
				account = a
			}
			if e.CtxPct != nil {
				if p := e.CtxPct(agent, a); p != nil {
					ctx = *p
				}
			}
		}
	}
	if startingView(handoff) && facts.Holds != nil && facts.Holds(agent, row).HoldsAll() {
		handoff = nil // nothing is starting while no machine can take it: the status says why
	}
	wait := e.limitWait(agent, row, facts)
	st := e.status(facts.Holds, wait, agent, row, state, detail, handoff, now)
	away := e.away(agent, &st)
	if st.Reason != status.Wall { // something outranks the limit: it is not what the agent waits for
		wait = nil
	}
	var doing any
	if e.Doing != nil && state == "running" && st.Reason != status.Background && !away { // no turn runs: what it last did is not what it does
		if text, at, ok := e.Doing(agent); ok {
			doing = map[string]any{"text": text, "at": stamp(at)}
		}
	}
	var jobs []Job
	if !away { // what ran there is not known while its machine is not heard from
		jobs = e.jobs(agent, now)
	}
	if st.Reason == status.Background && len(jobs) > 0 && e.subagents(agent, now) == "" { // a wait for its subagents is said as one
		st.Text = jobsText(jobs)
		if st.State == status.Running {
			st.Text = "waiting for " + st.Text
		}
	}
	servers := e.servers(agent, jobs) // before the jobs are listed: it marks the ones that run a server
	seatWait, loginNeed := loginStatus(facts.LoginStatus, agent, row)
	var toolUpdate any
	if e.ToolUpdate != nil {
		toolUpdate = e.ToolUpdate(agent)
	}
	return map[string]any{
		"name": agent, "role": e.roleLine(agent), "model": model, "effort": effort, "running": must(e.runningView(agent, model, effort)), "setting_switch": must(e.settingSwitchView(agent)),
		"state": state, "state_detail": detail, "state_since": since,
		"wall_reason": wallBanner(must(e.WallReason(e.Q, agent, row)), st), "background_since": bg,
		"compact_waiting_since": compactWaiting,
		"would_wake":            row != nil && must(e.WouldWake(row)),
		"account":               account, "task": task, "cache_until": cache, "cache_expired": must(e.CacheExpired(agent)), "ctx_pct": ctx,
		"has_dialog": word == "DIALOG", "needs_you": needsView(needs), "handoff": handoff, "doing": doing,
		"account_switch": must(e.switchView(row, now)), "limit_wait": limitWaitView(wait), "pending_move": must(e.pendingMove(row, now)), "status": st.Map(), "background": jobsView(jobs), "servers": servers,
		"screens": e.screens(agent), "held_on": e.heldOn(agent), "seat_wait": seatWait, "needs_login": loginNeed,
		"model_refused_on": e.modelRefusedOn(agent), "needs_github": e.githubNeed(agent), "move_failed": e.moveFailed(agent), "tool_update": toolUpdate,
	}, nil
}

// moveFailed is AgentView.move_failed: the newest move of agent that could not run, nil for none.
func (e *Env) moveFailed(agent string) any {
	m, err := reads.FailedMoveOf(e.Q, agent)
	if err != nil {
		e.logf("agent view: " + agent + "'s failed move not read: " + err.Error())
	}
	return m
}

// githubNeed is AgentView.needs_github: the machine and repository its last push was refused on, nil for none.
func (e *Env) githubNeed(agent string) any {
	r, ok, err := db.GitHubRefusalOf(e.Q, agent)
	if err != nil {
		e.logf("agent view: " + agent + "'s GitHub refusal not read: " + err.Error())
		return nil
	}
	if !ok {
		return nil
	}
	name, err := db.NodeName(e.Q, r.Node, sysres.MachineName())
	if err != nil || name == "" {
		name = r.Node
	}
	return map[string]any{"machine": r.Node, "machine_name": name, "repo": r.Repo}
}

// modelRefusedOn is AgentView.model_refused_on: the accounts agent's model cannot run on without usage credits, by name. One that cannot
// be read is none, as the launcher reads it.
func (e *Env) modelRefusedOn(agent string) []any {
	refused, err := team.RefusedAccounts(e.Q, team.NewRosterOn(e.Q, e.Home), agent)
	if err != nil {
		e.logf("agent view: " + agent + "'s model refusals not read: " + err.Error())
	}
	out := []any{}
	for _, acct := range slices.Sorted(maps.Keys(refused)) {
		out = append(out, map[string]any{"account": acct, "why": refused[acct].Short()})
	}
	return out
}

func loginStatus(of func(string, *db.AgentState) (string, any), agent string, row *db.AgentState) (wait, login any) {
	if of == nil {
		return nil, nil
	}
	why, login := of(agent, row)
	if why != "" {
		wait = why
	}
	return wait, login
}

// ownsLimitDialog is whether what would say a person must answer is only the usage-limit dialog the daemon is handling. The screen is read
// only when something says a dialog is up. A stalled agent is out of the daemon's hands, and a modal is the one block a dialog makes.
func (e *Env) ownsLimitDialog(agent string, row *db.AgentState, needs *NeedsYou, prompt *prompts.Block) bool {
	if e.LimitDialogOwned == nil || row == nil || row.State == states.Stalled {
		return false
	}
	raised := prompt != nil || (needs != nil && needs.Source != "daemon")
	return raised && e.LimitDialogOwned(agent)
}

// causeWord is a trigger's word as the wire says it (handoffView's and AgentView.account_switch's cause).
func causeWord(kind string) string {
	switch kind {
	case "context":
		return "context_full"
	case "forced":
		return "move"
	}
	return kind
}

// switchView is AgentView.account_switch, the move under way, nil for none: a wait at a limit is limit_wait's to say. waits is what a
// saving switch waits for before its move.
func (e *Env) switchView(row *db.AgentState, now int64) (any, error) {
	s, err := db.LiveSwitch(e.Q, row, now)
	if err != nil || s == nil || s.Pending() || s.Phase == db.SwitchWaiting {
		return nil, err
	}
	var to, waits any
	if s.To != "" {
		to = s.To
	}
	if s.Waits != "" {
		waits = s.Waits
	}
	return map[string]any{"cause": causeWord(s.Cause), "phase": s.Phase, "from": s.From, "to": to, "since": stamp(s.Since), "waits": waits}, nil
}

// pendingMove is AgentView.pending_move: a person's move waiting for the turn to end or for the note, nil when there is none.
func (e *Env) pendingMove(row *db.AgentState, now int64) (any, error) {
	s, err := db.LiveSwitch(e.Q, row, now)
	if err != nil || !s.Pending() {
		return nil, err
	}
	out := map[string]any{"to": s.To, "since": stamp(s.Since), "phase": s.Phase}
	model, _, err := db.Meta(e.Q, db.MoveModelMeta(row.Agent))
	if model != "" {
		out["model"] = model
	}
	return out, err
}

// wallBanner is the chat's limit banner: the wait the agent's wake is in, nil while it moves to another account or the limit holds nothing
// yet. why is the supervisor's wall, which still refuses typing either way.
func wallBanner(why string, st status.Status) any {
	switch {
	case why == "":
		return nil
	case st.Reason == status.Wall: // the account its wake is tied to, in the launcher's words
		return st.Text
	case st.Reason == status.Clock:
		return "waits for its account's usage window, back at " + timefmt.Stamp(st.Until, timefmt.Clock)
	}
	return nil
}

func needsView(n *NeedsYou) any {
	if n == nil {
		return nil
	}
	var text any
	if t := clip(textsafe.Oneline(n.Text), textCap); t != "" {
		text = t
	}
	v := map[string]any{"kind": n.Kind, "since": stamp(n.Since), "title": clip(textsafe.Oneline(n.Title), titleCap), "text": text, "source": n.Source}
	if n.Detail != "" {
		v["detail"] = clip(textsafe.Oneline(n.Detail), textCap)
	}
	return v
}

const upsert = "INSERT INTO agent_view(agent, view, updated) VALUES(?, ?, ?) " +
	"ON CONFLICT(agent) DO UPDATE SET view = excluded.view, updated = excluded.updated WHERE view != excluded.view"

// RefreshOne stores a fresh view for one structured agent now. A terminal agent's row is left alone, and a view that cannot be worked
// out keeps the last one.
func (e *Env) RefreshOne(agent string) { e.refreshOne(agent, e.facts()) }

func (e *Env) refreshOne(agent string, facts Facts) {
	if !e.Structured(agent) {
		return
	}
	// One at a time per agent: a slow tick's view, worked out before a prompt went, is not written over the one written when it went.
	mu, _ := e.writing.LoadOrStore(agent, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()
	view, err := e.compute(agent, facts)
	if err != nil {
		e.logf("  agent view: " + agent + ": " + err.Error())
		return
	}
	b, _ := json.Marshal(view)
	if _, err := e.Q.Exec(upsert, agent, string(b), e.now()); err != nil {
		e.logf("  agent view: " + agent + ": " + err.Error())
	}
}

// Refresh stores a fresh view for every structured agent, each failing alone, and drops the row of an agent that is gone.
func (e *Env) Refresh() error {
	names := e.Agents()
	facts := e.facts()
	if e.Reading != nil {
		facts = e.Reading()
	}
	known := make(map[string]bool, len(names))
	for _, n := range names {
		known[n] = true
		e.refreshOne(n, facts)
	}
	if e.Registered != nil {
		for _, n := range e.Registered() {
			known[n] = true // a terminal agent's row is not written here, and it is not gone
		}
	}
	rows, err := e.Q.Query("SELECT agent FROM agent_view")
	if err != nil {
		return err
	}
	var gone []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return err
		}
		if !known[n] {
			gone = append(gone, n)
		}
	}
	rows.Close()
	for _, n := range gone {
		if _, err := e.Q.Exec("DELETE FROM agent_view WHERE agent = ?", n); err != nil {
			return err
		}
	}
	return nil
}

// runningView is what the agent's running session was launched with (model, effort, since), beside the configured ones; switches names
// each of the two a change owed to it will reach (team.SwitchTurnEnd, team.SwitchNextOpen). Nil for no open session or no record of one.
func (e *Env) runningView(agent string, model, effort any) (any, error) {
	r, err := team.RunningLaunchOf(e.Q, agent)
	if err != nil || r == nil {
		return nil, err
	}
	switches := map[string]any{}
	configured := map[string]any{"model": model, "effort": effort}
	for _, key := range []string{"model", "effort"} {
		to, _ := configured[key].(string)
		if owes, err := team.OwesSetting(e.Q, agent, key); err != nil {
			return nil, err
		} else if owes && r.Differs(key, to) { // a change put back leaves nothing to wait for
			if switches[key], err = team.SwitchOf(e.Q, agent); err != nil {
				return nil, err
			}
		}
	}
	v := map[string]any{"model": r.Of("model"), "effort": r.Of("effort"), "switches": switches}
	if r.At != 0 {
		v["since"] = stamp(r.At)
	}
	return v, nil
}

// handoffView is the handoff the agent is in the middle of, nil for none: its note is awaited or its record taken (writing), or the
// session is closed for it and the next not yet shown as a New session line, which needs its session id (starting). A handoff that
// parks the agent until a usage window resets is not starting. The cause is session.cause's word.
func (e *Env) handoffView(agent string, row *db.AgentState, now int64) (any, error) {
	active, err := sessionstate.CurrentEnd(e.Q, agent)
	if err != nil {
		return nil, err
	}
	h, err := db.LatestHandoff(e.Q, agent)
	if err != nil {
		return nil, err
	}
	view := func(kind, phase string, since int64) any {
		return map[string]any{"cause": causeWord(kind), "phase": phase, "since": stamp(since)}
	}
	if active != nil && !active.OnlyNamesAccount() {
		if active.Step == "starting" && active.Start != "" {
			return e.restartView(agent, row, now)
		}
		phase := "writing"
		if active.Step == "starting" || active.Step == "ending" && active.PID != 0 {
			if active.Why == "usage" || active.Why == "usage_7d" || active.Why == states.ByHandMark {
				return nil, nil
			}
			phase = "starting"
		}
		return view(active.Why, phase, active.Began), nil
	}
	// A close during the wait keeps its mark, for the wake to start fresh by: nobody writes in a closed session.
	if kind, since, ok, err := db.NoteWaitKept(e.Q, agent, now); err != nil {
		return nil, err
	} else if ok && (row == nil || row.ClosedAt.Int64 == 0) {
		return view(kind, "writing", since), nil
	}
	if v, err := e.restartView(agent, row, now); err != nil {
		return nil, err
	} else if v != nil {
		return v, nil
	}
	if h == nil || row == nil || (row.State != states.Parked && row.ClosedAt.Int64 == 0) || now-h.Updated > db.NoteWaitStaleS {
		return nil, nil
	}
	if k := h.TriggerKind.String; k == "usage" || k == "usage_7d" || k == states.ByHandMark {
		return nil, nil
	}
	// A move that landed started its next session before its last step was written. One that did not is parked, and starts another.
	since := handoffBegan(h)
	if row.State == states.Parked {
		since = h.Updated
	}
	last, err := db.LastBoundSessionStart(e.Q, agent)
	if err != nil || last >= since {
		return nil, err
	}
	// A wake that gave up after it (held at its machine's CPU limit, or failed) starts nothing now: the status says what holds it.
	if gaveUp, _, err := db.LastEventOfTS(e.Q, agent, []string{"wake_dropped", "wake_failed"}); err != nil || gaveUp >= h.Updated {
		return nil, err
	}
	return view(h.TriggerKind.String, "starting", h.Updated), nil
}

// startingView is whether handoffView's answer says the next session is starting.
func startingView(handoff any) bool {
	h, ok := handoff.(map[string]any)
	return ok && h["phase"] == "starting"
}

// handoffBegan is when the handoff's row was opened.
func handoffBegan(h *db.HandoffRow) int64 {
	if h.Deadline.Valid {
		return h.Deadline.Int64 - states.HandoffDeadlineS
	}
	return h.Updated
}

// restartView is a restart for changed settings, or one a person asked for, in the handoff's shape with the settings it applies: waiting
// while a settings restart waits for the turn under way to end, then starting from the restart until the new session's start is
// recorded (for NoteWaitStaleS at most). Nil for none.
func (e *Env) restartView(agent string, row *db.AgentState, now int64) (map[string]any, error) {
	if row == nil {
		return nil, nil
	}
	end, err := sessionstate.CurrentEnd(e.Q, agent)
	if err != nil {
		return nil, err
	}
	if end != nil && end.Step == "starting" && end.Start != "" {
		var p map[string]any
		if err := json.Unmarshal([]byte(end.Start), &p); err != nil {
			return nil, err
		}
		cause, _ := p["cause"].(string)
		var settings []string
		if list, ok := p["applying"].([]any); ok {
			for _, s := range list {
				if s, ok := s.(string); ok {
					settings = append(settings, s)
				}
			}
		}
		return restartPhase(cause, "starting", end.StepAt, settings), nil
	}
	if row.State != states.Running && e.subagents(agent, now) == "" || row.Closed() {
		return nil, nil
	}
	booked, err := sessionstate.BookedSwitch(e.Q, agent)
	if err != nil || booked == nil { // owed until a fresh start is no restart to wait for
		return nil, err
	}
	o, err := db.GetSettingsOwed(e.Q, agent)
	if err != nil || o == nil {
		return nil, err
	}
	return restartPhase("settings_applied", "waiting", o.Since, o.Settings), nil
}

func restartPhase(cause, phase string, since int64, settings []string) map[string]any {
	v := map[string]any{"cause": cause, "phase": phase, "since": stamp(since)}
	if len(settings) > 0 {
		v["settings"] = settings
	}
	return v
}
