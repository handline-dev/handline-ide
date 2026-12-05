package term

import (
	"strings"
	"time"
)

// Host is what a backend adds to start and end the terminals the daemon runs agents in.
type Host interface {
	// CreateTerminal opens a window in cwd for agent, stamps its pane with the agent, types command at its shell and answers the new
	// pane's handle. A handle "" with why "" is a window that started whose handle could not be read.
	CreateTerminal(command, cwd, title, agent string) (handle, why string)
	// CloseTerminal closes the pane's window (its pane alone when tab is false).
	CloseTerminal(handle string, tab bool) (bool, string)
	// RespawnTerminal ends everything running in the pane and leaves a fresh shell there, in the pane's directory.
	RespawnTerminal(handle string) (bool, string)
}

// PaneRun is what tmux says of a window CreateRun opened.
type PaneRun struct {
	Tag      string
	Dead     bool
	Status   int
	DeadTime int64 // unix seconds; 0 when tmux did not say
}

// Shells is what a host adds to open plain shells beside an agent.
type Shells interface {
	CreateShell(cwd, title, agent string) (handle, why string)
	PaneShell(handle string) (agent string, known bool)
}

func (d dynamic) CreateShell(cwd, title, agent string) (string, string) {
	if h, ok := d.cur().(Shells); ok {
		return h.CreateShell(cwd, title, agent)
	}
	return "", "the terminal host (" + d.Name() + ") cannot open a shell"
}

func (d dynamic) PaneShell(handle string) (string, bool) {
	if h, ok := d.cur().(Shells); ok {
		return h.PaneShell(handle)
	}
	return "", false
}

// Runs is what a host adds to run a command in a window of its own and read how it ended.
type Runs interface {
	// CreateRun's window stays once its command ends; with keepDone false it closes when the command ends 0.
	CreateRun(cwd, title, agent, tag, command string, keepDone bool) (handle, why string)
	PaneRuns() map[string]PaneRun
	// RunOutput is the last rows a run's window shows of what its command printed; nil when the host cannot say.
	RunOutput(handle string, rows int) []string
}

func (d dynamic) CreateRun(cwd, title, agent, tag, command string, keepDone bool) (string, string) {
	if h, ok := d.cur().(Runs); ok {
		return h.CreateRun(cwd, title, agent, tag, command, keepDone)
	}
	return "", "the terminal host (" + d.Name() + ") cannot run a command"
}

func (d dynamic) PaneRuns() map[string]PaneRun {
	if h, ok := d.cur().(Runs); ok {
		return h.PaneRuns()
	}
	return nil
}

func (d dynamic) RunOutput(handle string, rows int) []string {
	if h, ok := d.cur().(Runs); ok {
		return h.RunOutput(handle, rows)
	}
	return nil
}

func (d dynamic) RunNow(handle string, rows int) (RunNow, bool) {
	if h, ok := d.cur().(RunWatcher); ok {
		return h.RunNow(handle, rows)
	}
	return RunNow{}, false
}

// PaneAgenter is a host that stamps a pane with the agent it was opened for.
type PaneAgenter interface {
	PaneAgent(handle string) (string, bool)
}

func (d dynamic) PaneAgent(handle string) (string, bool) {
	if h, ok := d.cur().(PaneAgenter); ok {
		return h.PaneAgent(handle)
	}
	return "", false
}

// PaneAgent is the agent the terminal was stamped for; known is false when the host cannot say.
func (t *Term) PaneAgent(handle string) (string, bool) {
	if h, ok := t.Backend.(PaneAgenter); ok {
		return h.PaneAgent(handle)
	}
	return "", false
}

type panePidder interface{ PanePid(handle string) int }

func (d dynamic) PanePid(handle string) int {
	if h, ok := d.cur().(panePidder); ok {
		return h.PanePid(handle)
	}
	return 0
}

// PanePid is the pid of the process the terminal runs; 0 when the host cannot say.
func (t *Term) PanePid(handle string) int {
	if h, ok := t.Backend.(panePidder); ok {
		return h.PanePid(handle)
	}
	return 0
}

func (d dynamic) host() Host {
	h, _ := d.cur().(Host)
	return h
}

func (d dynamic) CreateTerminal(command, cwd, title, agent string) (string, string) {
	if h := d.host(); h != nil {
		return h.CreateTerminal(command, cwd, title, agent)
	}
	return "", "the " + d.Name() + " terminal host cannot start terminals"
}

func (d dynamic) CloseTerminal(handle string, tab bool) (bool, string) {
	if h := d.host(); h != nil {
		return h.CloseTerminal(handle, tab)
	}
	return false, "the " + d.Name() + " terminal host cannot close terminals"
}

func (d dynamic) RespawnTerminal(handle string) (bool, string) {
	if h := d.host(); h != nil {
		return h.RespawnTerminal(handle)
	}
	return false, "the " + d.Name() + " terminal host cannot restart a terminal's shell"
}

func (t *Term) host() Host { h, _ := t.Backend.(Host); return h }

// CreateTerminal starts a terminal running command, with the reason it could not.
func (t *Term) CreateTerminal(command, cwd, title, agent string) (string, string) {
	if h := t.host(); h != nil {
		return h.CreateTerminal(command, cwd, title, agent)
	}
	return "", "the " + t.Backend.Name() + " terminal host cannot start terminals"
}

// CloseTerminal closes the terminal and its tab.
func (t *Term) CloseTerminal(handle string) (bool, string) {
	if t.headless(handle) {
		t.endHeadless(handle)
	}
	if h := t.host(); h != nil {
		return h.CloseTerminal(handle, true)
	}
	return false, "the " + t.Backend.Name() + " terminal host cannot close terminals"
}

// endHeadless ends a headless session on its stream before its terminal goes: a running turn is interrupted, its input ended, and its
// holder given HeadlessEndWait to finish writing and exit, so the conversation is whole for the session that resumes it.
func (t *Term) endHeadless(handle string) {
	if idle, known := t.Chat.Idle(handle); known && !idle {
		_ = t.Chat.Interrupt(handle)
	}
	if t.Chat.EndInput(handle) != nil {
		return
	}
	for end := t.now().Add(t.HeadlessEndWait); t.headless(handle) && t.now().Before(end); {
		t.sleep(200 * time.Millisecond)
	}
}

// CloseSession ends the agent's session and leaves its terminal standing, with a shell at the prompt in the same directory. The program
// is ended through the host, not by typing an exit command at it: no key reaches a session after its launch. The same guards as before
// apply, since ending a session mid-turn throws away work nothing has recorded: it waits for the turn to end and does nothing at a modal.
// "Ok" means the shell was restarted; whether the session's process ended is the caller's to confirm.
func (t *Term) CloseSession(handle string) (bool, string) {
	if !t.Alive(handle) {
		return false, "terminal " + handle + " is not alive"
	}
	if !t.WaitIdle(handle, IdleTimeoutMs) {
		return false, "agent is mid-turn; not closing"
	}
	if t.headless(handle) {
		if err := t.Chat.EndInput(handle); err != nil {
			return false, "could not end the session: " + Cut(err.Error(), 200)
		}
		return true, "session ended"
	}
	if blocked := t.DialogUp(handle); blocked != nil {
		return false, blocked.Reason() + "; not ending the session under it"
	}
	h := t.host()
	if h == nil {
		return false, "the " + t.Backend.Name() + " terminal host cannot restart a terminal's shell"
	}
	if ok, why := h.RespawnTerminal(handle); !ok {
		return false, "could not end the session: " + Cut(why, 200)
	}
	return true, "session ended"
}

// LaunchEnterDelay is between a launch line and the Enter that runs it.
const LaunchEnterDelay = 500 * time.Millisecond

func (t *Term) sleep(d time.Duration) {
	if t.Sleep != nil {
		t.Sleep(d)
		return
	}
	time.Sleep(d)
}

func (t *Term) now() time.Time {
	if t.Now != nil {
		return t.Now()
	}
	return time.Now()
}

// Relaunch starts an agent again in the shell its session left behind: the launch line is the one keystroke the daemon sends, because
// the command is ours and the account comes back with it. started is asked, before the wait, whether the command started something:
// sending only says it was typed, and the launch refuses over the 5h limit and exits when the account is not logged in.
func (t *Term) Relaunch(handle, command string, started func() bool) (bool, string) {
	if !t.Alive(handle) {
		return false, "terminal " + handle + " is not alive"
	}
	if session, _ := t.SessionOnScreen(handle); session {
		// Whatever the process table says, a session is drawn there: the line would reach it as a prompt.
		return false, "a session is on the terminal's screen; not typing a launch line at it"
	}
	if scr := t.screen(handle, 40); scr != nil && !ShellPromptIn(scr.Tail) && t.driver(handle).FirstRunScreen(scr.Tail) {
		// A program that started before its config said setup was done sits on its first-run screens with no session under it: the
		// line would only step it through them. A fresh shell drops it, and the launch starts past them.
		h := t.host()
		if h == nil {
			return false, "the terminal shows a first-run screen and the " + t.Backend.Name() + " terminal host cannot restart its shell"
		}
		if ok, why := h.RespawnTerminal(handle); !ok {
			return false, "could not clear the first-run screen: " + Cut(why, 200)
		}
	}
	// The line and its Enter go as two sends, in case an Enter that arrives with the line is swallowed by a shell taking it as a paste.
	ok, out := t.Send(handle, command, false)
	if ok {
		t.sleep(LaunchEnterDelay)
		ok, out = t.Send(handle, "", true)
	}
	if !ok {
		return false, "could not send the launch command: " + Cut(out, 200)
	}
	if started != nil && !started() {
		return false, "the launch command was typed but no session started" + t.terminalNote(handle)
	}
	// What reads the screen next (a startup dialog, the trust screen) must see the session drawn, not the shell it replaced.
	t.WaitDrawn(handle, DrawnTimeoutMs)
	return true, "relaunched"
}

// DrawnTimeoutMs is how long a launch waits for its session to be drawn.
const DrawnTimeoutMs = 30_000

// WaitDrawn is whether a session (its composer, a dialog, a running turn) or the trust screen is drawn at handle within timeoutMs. It
// does not wait for the session's first turn: a launch hands its prompt in a file, so nothing is typed behind it, and that turn can
// run for minutes.
func (t *Term) WaitDrawn(handle string, timeoutMs int) bool {
	deadline := t.now().Add(time.Duration(timeoutMs) * time.Millisecond)
	for {
		if session, _ := t.SessionOnScreen(handle); session || t.TrustPromptShowing(handle) {
			return true
		}
		if !t.now().Before(deadline) {
			return false
		}
		t.sleep(promptPoll)
	}
}

// terminalNote is what a launch that started nothing says about the terminal it was typed into: that it is gone, or alive and what its
// last rows show. One line, cut short: it is text an agent's shell drew.
func (t *Term) terminalNote(handle string) string {
	if !t.Alive(handle) {
		return "; the terminal is gone"
	}
	scr := t.screen(handle, 40)
	if scr == nil {
		return "; the terminal is alive but its screen could not be read"
	}
	var rows []string
	for _, r := range scr.Tail {
		if r = Oneline(r); r != "" {
			rows = append(rows, r)
		}
	}
	if len(rows) > 3 {
		rows = rows[len(rows)-3:]
	}
	if len(rows) == 0 {
		return "; the terminal is alive"
	}
	return "; the terminal is alive (screen: " + Cut(strings.Join(rows, " | "), 240) + ")"
}

const (
	promptWait = 5 * time.Second
	promptPoll = 500 * time.Millisecond
)

// WaitForTrustPrompt polls until the trust prompt shows (or, with showing false, is gone) or gives up: the vendor's redraw after
// the answer is not instant, and reading on the very next line risks the screen it was still drawing.
func (t *Term) WaitForTrustPrompt(handle string, showing bool) bool {
	deadline := t.now().Add(promptWait)
	for t.TrustPromptShowing(handle) != showing {
		if !t.now().Before(deadline) {
			return false
		}
		t.sleep(promptPoll)
	}
	return true
}

// DriverScope holds one driver lookup for the calls made inside it; the returned func ends it. The lookup here is a function of the
// handle with nothing to hold.
func (t *Term) DriverScope() func() { return func() {} }

// ComposerOnScreen is what the composer box on this terminal's screen holds; ok is false when the screen cannot be read or shows no box.
func (t *Term) ComposerOnScreen(handle string) (string, bool) {
	scr := t.screen(handle, 40)
	if scr == nil {
		return "", false
	}
	return ComposerText(scr.Tail)
}

// Missing is why the host cannot be used, for a refusal that names it.
func (t *Term) Missing() string {
	if t.Backend.Available() {
		return ""
	}
	return "the " + t.Backend.Name() + " terminal host is not available"
}

// Holder is a host that can keep its list of panes for a stretch of reads (one tick); see Term.Hold.
type Holder interface{ Hold() (release func()) }

func (d dynamic) Hold() func() {
	if h, ok := d.cur().(Holder); ok {
		return h.Hold()
	}
	return func() {}
}

func (m *Machines) Hold() func() {
	if h, ok := m.Local.(Holder); ok {
		return h.Hold()
	}
	return func() {}
}

// Hold has every read of this machine's panes share one listing until release, except across a pane opened, ended or changed here.
func (t *Term) Hold() (release func()) {
	if h, ok := t.Backend.(Holder); ok {
		return h.Hold()
	}
	return func() {}
}
