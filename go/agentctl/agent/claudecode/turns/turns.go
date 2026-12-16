// Package turns says whether a terminal agent is mid-turn from its session's hooks and transcript, not its screen.
// UserPromptSubmit opens a turn; Stop or StopFailure closes it. Esc fires no hook, so an
// open turn's transcript is watched for the entry Claude Code writes on an interrupt, and a CLI killed hard is seen by its process
// exiting. Where no event has said, the turn is Unknown and the caller reads the screen: before a first prompt, after a daemon
// restart until the next hook, and background work after an Esc until the next Stop.
package turns

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
	"time"
)

type State int

const (
	Unknown State = iota
	Working
	Idle
)

// Tracker holds each agent's turn. Agent maps a terminal to its agent; Interrupted is told after an Esc closed a turn.
type Tracker struct {
	Agent       func(handle string) string
	Interrupted func(agent string)
	// Lines is asked once as a turn starts what to tell each whole line its session appends to the transcript; nil tells nothing.
	Lines func(agent, session string) func(line []byte)
	// SubLines is Lines for a subagent's own transcript, parent naming the tool call that started it; nil watches none.
	SubLines func(agent, session, parent string) func(line []byte)

	subMu   sync.Mutex
	subRead map[string]int64 // how far each subagent transcript has been told, by path
	Log     func(format string, args ...any)

	mu       sync.Mutex
	agents   map[string]*turn
	changed  func(agent string)
	pid      func(agent string) int
	ended    func(agent string)
	reapWait time.Duration // reapWait when 0
	// retryWait is how often a transcript that is not there yet is looked for: transcriptRetry when 0.
	retryWait time.Duration
	// now and after are the clock doing's hold reads and the timer it releases with: time.Now and time.AfterFunc when nil.
	now   func() time.Time
	after func(d time.Duration, f func()) (stop func() bool)
}

// OnChange sets what is told, after the fact, each time an agent's turn opens or closes or a session starts: the agent's view is
// written then, not at the next tick.
func (t *Tracker) OnChange(f func(agent string)) {
	t.mu.Lock()
	t.changed = f
	t.mu.Unlock()
}

// Launched is told when a launch has begun at the agent's terminal: a session ended before it no longer says none runs there, and the
// old process's exit no longer ends it. Its view is told, as Refresh tells it.
func (t *Tracker) Launched(agent string) {
	t.mu.Lock()
	if tr := t.agents[agent]; tr != nil {
		tr.ended = false
		tr.stopPid()
	}
	t.mu.Unlock()
	t.Refresh(agent)
}

// Refresh tells OnChange's func of a change to the agent's view that is not its turn's.
func (t *Tracker) Refresh(agent string) {
	t.mu.Lock()
	changed := t.changed
	t.mu.Unlock()
	if changed != nil {
		changed(agent)
	}
}

// OnEnd sets how an agent's session process is found (0 when it is not) and what is told once that process has exited.
func (t *Tracker) OnEnd(pid func(agent string) int, ended func(agent string)) {
	t.mu.Lock()
	t.pid, t.ended = pid, ended
	t.mu.Unlock()
}

type turn struct {
	state      State
	at         int64 // when the hook that set state ran
	background []Job
	bgKnown    bool          // background is what the last Stop said; an interrupt, or a StopFailure (no list), leaves it unknown
	settled    bool          // a Stop closed the turn and no prompt has been raised since
	ended      bool          // SessionEnd or the process's exit ended the session, and no launch or SessionStart came since
	changed    chan struct{} // closed on every change
	unwatch    func()
	pid        int  // the session process watched for its exit
	live       bool // the tracker of the machine it runs on watches its process (SetView)
	unwatchPid func()
	// doing is the running turn's newest tool call shown, nextDoing one seen and not shown yet (release shows it); gen counts the turns
	// whose calls were forgotten, so a release of an earlier turn shows nothing.
	doing, nextDoing *Doing
	call             *Doing // the newest call, whole and at once (Call)
	shownAt          time.Time
	release          func() bool // stops the pending release
	gen              int
	prompts          int // UserPromptSubmits seen, so InterruptTurn knows whether its turn is still the one running
}

func (t *Tracker) get(agent string) *turn {
	if t.agents == nil {
		t.agents = map[string]*turn{}
	}
	tr := t.agents[agent]
	if tr == nil {
		tr = &turn{changed: make(chan struct{})}
		t.agents[agent] = tr
	}
	return tr
}

func (tr *turn) set(s State) {
	tr.state, tr.settled = s, false
	tr.clearDoing()
	close(tr.changed)
	tr.changed = make(chan struct{})
}

func (tr *turn) stopWatch() {
	if tr.unwatch != nil {
		tr.unwatch()
		tr.unwatch = nil
	}
}

// Hook takes one recorded hook event. One older than the event the turn was last set by moves nothing.
func (t *Tracker) Hook(agent, event string, raw map[string]any, at int64) {
	t.mu.Lock()
	tr := t.get(agent)
	was, jobs, changed := tr.state, len(tr.background), t.changed
	t.hook(tr, agent, event, raw, at)
	now, ended := tr.state, event == "SubagentStop" && len(tr.background) != jobs // told, so a runner's master hears it too
	if event == "SessionStart" {
		tr.stopPid()
	}
	lookup := t.pid != nil && tr.pid == 0
	t.mu.Unlock()
	if (now != was || ended || event == "SessionStart") && changed != nil { // a session's first hook also ends its launch's starting
		changed(agent)
	}
	if lookup {
		t.watchPid(agent)
	}
}

func (tr *turn) stopPid() {
	if tr.unwatchPid != nil {
		tr.unwatchPid()
		tr.unwatchPid = nil
	}
	tr.pid = 0
}

// watchPid starts watching the agent's session process, found outside the lock: finding it reads files.
func (t *Tracker) watchPid(agent string) {
	t.mu.Lock()
	find := t.pid
	t.mu.Unlock()
	pid := find(agent)
	if pid <= 0 || zombie(pid) { // the CLI a new session replaced, not yet reaped: a later hook finds the new one
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.get(agent)
	if tr.pid != 0 {
		return
	}
	stop, err := watchExit(pid, func() { t.exited(agent, pid) })
	if err != nil {
		if t.Log != nil {
			t.Log("  turns: %s: cannot watch session pid %d, a hard kill is seen at the next tick: %v", agent, pid, err)
		}
		return
	}
	tr.pid, tr.unwatchPid = pid, stop
}

// reapWait bounds how long an exited session may stay a zombie before its end is told: the process table lists it until its shell reaps it.
const reapWait = 2 * time.Second

// exited ends the turn of a session whose process has gone, unless a newer session took the agent over meanwhile.
func (t *Tracker) exited(agent string, pid int) {
	wait := reapWait
	if t.reapWait != 0 {
		wait = t.reapWait
	}
	for deadline := time.Now().Add(wait); time.Now().Before(deadline) && !reaped(pid); {
		time.Sleep(20 * time.Millisecond)
	}
	t.mu.Lock()
	tr := t.get(agent)
	if tr.pid != pid {
		t.mu.Unlock()
		return
	}
	tr.unwatchPid, tr.pid = nil, 0
	tr.stopWatch()
	tr.ended = true
	was := tr.state
	tr.background, tr.bgKnown = nil, false
	tr.set(Unknown)
	changed, ended := t.changed, t.ended
	t.mu.Unlock()
	if was != Unknown && changed != nil {
		changed(agent)
	}
	if ended != nil {
		ended(agent)
	}
}

// open begins or takes up agent's turn, and watches its transcript for an Esc.
func (t *Tracker) open(tr *turn, agent string, raw map[string]any, at int64) {
	tr.at = at
	tr.set(Working)
	if path, _ := raw["transcript_path"].(string); path != "" && tr.unwatch == nil {
		session, _ := raw["session_id"].(string)
		tr.unwatch = t.watchTranscript(agent, session, path)
	}
}

func (t *Tracker) hook(tr *turn, agent, event string, raw map[string]any, at int64) {
	if at < tr.at {
		return
	}
	tr.ended = event == "SessionEnd" // any other hook is a session speaking
	tr.live = false                  // its hooks reach this tracker: the session is watched here
	if event == "SessionStart" && raw["source"] == "compact" && tr.state == Working {
		return // the turn goes on after the compaction, in the same session and transcript
	}
	switch event {
	case "SessionStart", "SessionEnd":
		tr.stopWatch()
		tr.at, tr.background, tr.bgKnown = at, nil, false
		tr.set(Unknown)
	case "UserPromptSubmit":
		tr.prompts++
		t.open(tr, agent, raw, at)
	case "PostToolUse":
		// The agent's own call after its Stop: the Stop was answered with more to do, and the turn goes on with no new prompt. One after an
		// interrupt (bgKnown false) is the cut turn's last.
		if id, _ := raw["agent_id"].(string); id == "" && tr.state == Idle && tr.bgKnown && at > tr.at {
			t.open(tr, agent, raw, at)
		}
	case "Stop", "StopFailure":
		tr.stopWatch()
		// a StopFailure carries no background_tasks: then the footer says what runs
		tasks, listed := raw["background_tasks"]
		tr.at, tr.background, tr.bgKnown = at, runningTasks(tasks), listed
		tr.set(Idle)
		tr.settled = event == "Stop" || raw["error"] != "rate_limit" // a usage limit may leave its dialog up
	case "SubagentStop":
		// A subagent that ends after its agent's turn is no longer what that turn's Stop listed as running.
		if id, _ := raw["agent_id"].(string); id != "" {
			tr.background = slices.DeleteFunc(tr.background, func(j Job) bool { return j.ID == id })
		}
	case "PermissionRequest":
		tr.settled = false
	case "Notification":
		if raw["notification_type"] == "permission_prompt" {
			tr.settled = false
		}
	}
}

// Job is one entry of Stop's background_tasks: its id, its name, "<type>: <description>" (a shell's command when it has none), its
// type, and Command: the shell line it ran when it has no description, else "".
type Job struct{ ID, Name, Type, Command string }

// runningTasks are the entries of Stop's background_tasks still running.
func runningTasks(v any) []Job {
	list, _ := v.([]any)
	var out []Job
	for _, e := range list {
		m, _ := e.(map[string]any)
		if m == nil || m["status"] != "running" {
			continue
		}
		d, _ := m["description"].(string)
		cmd := ""
		if d == "" {
			d, _ = m["command"].(string)
			cmd = d
		}
		typ, _ := m["type"].(string)
		if typ != "" {
			d = typ + ": " + d
		}
		id, _ := m["id"].(string)
		out = append(out, Job{ID: id, Name: d, Type: typ, Command: cmd})
	}
	return out
}

// transcriptRetry and transcriptGiveUp are how often, and for how long, a transcript that does not exist yet is looked for: the hook can
// name the file a moment before the session creates it.
const transcriptRetry, transcriptGiveUp = 500 * time.Millisecond, time.Minute

// watchTranscript watches the session's transcript and, when SubLines is set, its subagents' own; the stop ends both.
func (t *Tracker) watchTranscript(agent, session, path string) func() {
	main := t.watchMain(agent, session, path)
	if t.SubLines == nil {
		return main
	}
	subs := t.watchSubagents(agent, session, path)
	return func() {
		if main != nil {
			main()
		}
		subs()
	}
}

func (t *Tracker) watchMain(agent, session, path string) func() {
	var told func([]byte)
	if t.Lines != nil {
		told = t.Lines(agent, session)
	}
	watch := func() (func(), error) {
		return watchLines(path, func(line []byte) {
			if told != nil {
				told(line)
			}
			if interruptEntry(line) {
				t.interrupt(agent)
			} else if d, call := toolCall(line); d != nil {
				t.called(agent, d, call)
			}
		})
	}
	stop, err := watch()
	if err == nil {
		return stop
	}
	if !errors.Is(err, fs.ErrNotExist) {
		if t.Log != nil {
			t.Log("  turns: %s: cannot watch the transcript, an Esc will not be seen: %v", agent, err)
		}
		return nil
	}
	every := t.retryWait
	if every == 0 {
		every = transcriptRetry
	}
	quit := make(chan struct{})
	var once sync.Once
	var mu sync.Mutex
	var inner func()
	go func() {
		tick := time.NewTicker(every)
		defer tick.Stop()
		give := time.After(transcriptGiveUp)
		for {
			select {
			case <-quit:
				return
			case <-give:
				if t.Log != nil {
					t.Log("  turns: %s: the transcript did not appear, an Esc will not be seen: %v", agent, err)
				}
				return
			case <-tick.C:
				mu.Lock()
				select {
				case <-quit: // stopped while this attempt waited for the lock
					mu.Unlock()
					return
				default:
				}
				s, e := watch()
				if e == nil {
					inner = s
				}
				mu.Unlock()
				if e == nil || !errors.Is(e, fs.ErrNotExist) {
					return
				}
			}
		}
	}()
	return func() {
		once.Do(func() { close(quit) })
		mu.Lock()
		defer mu.Unlock()
		if inner != nil {
			inner()
			inner = nil
		}
	}
}

// TurnMark is a mark of the agent's turn now, for InterruptTurn.
func (t *Tracker) TurnMark(agent string) int {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.get(agent).prompts
}

// InterruptTurn ends the running turn as an interrupt does, unless a prompt has come since mark: for an interrupt the transcript does
// not record (an Esc before the first reply takes the prompt back and writes no interrupt entry).
func (t *Tracker) InterruptTurn(agent string, mark int) { t.end(agent, &mark) }

func (t *Tracker) interrupt(agent string) { t.end(agent, nil) }

func (t *Tracker) end(agent string, mark *int) {
	t.mu.Lock()
	tr := t.get(agent)
	if tr.state != Working || (mark != nil && tr.prompts != *mark) {
		t.mu.Unlock()
		return
	}
	tr.stopWatch()
	tr.background, tr.bgKnown = nil, false
	tr.set(Idle)
	changed := t.changed
	t.mu.Unlock()
	if t.Interrupted != nil {
		t.Interrupted(agent)
	}
	if changed != nil {
		changed(agent)
	}
}

// State is the agent's turn as its hooks last said.
func (t *Tracker) State(agent string) State {
	t.mu.Lock()
	defer t.mu.Unlock()
	if tr := t.agents[agent]; tr != nil {
		return tr.state
	}
	return Unknown
}

// WaitIdle waits up to timeout for the turn at handle to close. known is false when the hooks have not said, or stopped saying.
func (t *Tracker) WaitIdle(handle string, timeout time.Duration) (idle, known bool) {
	agent := t.Agent(handle)
	if agent == "" {
		return false, false
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	for {
		t.mu.Lock()
		tr := t.get(agent)
		state, changed := tr.state, tr.changed
		t.mu.Unlock()
		switch state {
		case Unknown:
			return false, false
		case Idle:
			return true, true
		}
		select {
		case <-changed:
		case <-deadline.C:
			return false, true
		}
	}
}

// Settled is whether a Stop closed the turn at handle and no prompt has been raised since: no dialog of the session's waits on anyone.
func (t *Tracker) Settled(handle string) bool {
	agent := t.Agent(handle)
	if agent == "" {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.agents[agent]
	return tr != nil && tr.settled
}

// Session is whether a session runs at handle: known while its process is watched (whose exit is told at once), or once SessionEnd or
// that exit said it ended; a process that lives on after SessionEnd (/clear) still runs. Otherwise known is false and the caller reads
// the screen.
func (t *Tracker) Session(handle string) (running, known bool) {
	agent := t.Agent(handle)
	if agent == "" {
		return false, false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	switch tr := t.agents[agent]; {
	case tr == nil:
		return false, false
	case tr.pid != 0 || tr.live:
		return true, true
	case tr.ended:
		return false, true
	}
	return false, false
}

// Running is the work the last Stop said agent still runs (runningTasks); nil when no Stop says, or there is none.
func (t *Tracker) Running(agent string) []Job {
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.get(agent)
	if tr.state != Idle || !tr.bgKnown {
		return nil
	}
	return append([]Job(nil), tr.background...)
}

// Subagents is how many of agent's own subagents the last Stop said still run past its turn, and when that Stop was; 0 when none do or
// a turn runs.
func (t *Tracker) Subagents(agent string) (n int, since int64) {
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.get(agent)
	if tr.state != Idle || !tr.bgKnown {
		return 0, 0
	}
	for _, j := range tr.background {
		if j.Type == "subagent" {
			n++
		}
	}
	return n, tr.at
}

// Background is the work the last Stop said still runs, as the footer would count it ("" is none).
func (t *Tracker) Background(handle string) (running string, known bool) {
	agent := t.Agent(handle)
	if agent == "" {
		return "", false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.get(agent)
	if tr.state != Idle || !tr.bgKnown {
		return "", false
	}
	switch n := len(tr.background); n {
	case 0:
		return "", true
	case 1:
		return "1 background task", true
	default:
		return fmt.Sprintf("%d background tasks", n), true
	}
}
