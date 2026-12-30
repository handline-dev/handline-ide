package term

import (
	"strings"
	"time"
)

const PromptPermission = "permission"

// Term reads and presses one host's terminals. Driver says which vendor's wording a handle's screen is read by: the agent the
// daemon recorded there, else the default vendor's.
type Term struct {
	Backend Backend
	Driver  func(handle string) Driver
	// Sleep and Now are the clock the waits on a screen run on; nil is the time package's. A test gives them a fake one.
	Sleep func(time.Duration)
	Now   func() time.Time
	// Turns, when set, is asked first whether a session is mid-turn or has background work; where it does not know, the screen is read.
	Turns Turns
	// Chat, when set, names the terminals whose session runs headless: no screen of theirs is read and no key reaches them.
	Chat Chat
	// HeadlessEndWait is how long a headless session is given to end on its stream before its terminal is closed under it.
	HeadlessEndWait time.Duration
}

// New is a Term on b with the driver lookup drv: the agent CLI's wording of the screen of a handle. A handle it gives none for is read blind.
func New(b Backend, drv func(handle string) Driver) *Term {
	return &Term{Backend: b, Driver: drv, HeadlessEndWait: 10 * time.Second}
}

func (t *Term) driver(handle string) Driver {
	if t.Driver != nil {
		if d := t.Driver(handle); d != nil {
			return d
		}
	}
	return Blind{}
}

// DriverName is the vendor whose terminal controls apply to this handle.
func (t *Term) DriverName(handle string) string { return t.driver(handle).Name() }

// screen is the rendered screen of handle, or nil when it cannot be read: a source other than the screen is the accumulated
// stream, whose history is the conversation and not what is drawn now.
func (t *Term) screen(handle string, limit int) *Screen {
	if t.headless(handle) {
		return nil
	}
	s := t.Backend.ReadScreen(handle, limit)
	if s == nil || s.Source != "screen" || s.Tail == nil {
		return nil
	}
	return s
}

// ScreenText is what this terminal is rendering right now; ok is false when it could not be read, never mistaken for "nothing".
func (t *Term) ScreenText(handle string) (string, bool) {
	s := t.screen(handle, 40)
	if s == nil {
		return "", false
	}
	return strings.Join(s.Tail, "\n"), true
}

// Send types text at handle.
func (t *Term) Send(handle, text string, enter bool) (bool, string) {
	if t.headless(handle) {
		return t.sendHeadless(handle, text, enter)
	}
	return t.Backend.Send(handle, text, enter)
}

func (t *Term) Paste(handle, text string) (bool, string) {
	if t.headless(handle) {
		return false, ErrHeadless.Error()
	}
	return Paste(t.Backend, handle, text)
}

// ---- trust screens

func (t *Term) trustFolder(handle string) (string, bool) {
	text, ok := t.ScreenText(handle)
	if !ok {
		return "", false
	}
	return t.driver(handle).TrustScreen(strings.Split(text, "\n"))
}

// TrustPromptShowing is whether this session sits at its vendor's folder-trust screen; an unreadable screen answers false.
func (t *Term) TrustPromptShowing(handle string) bool {
	_, shown := t.trustFolder(handle)
	return shown
}

// TrustPromptFolder is the folder the trust dialog on this terminal's screen names, or "" when it shows none or the folder could
// not be read: never the path a caller has on record for the session, since accepting it accepts whatever is on screen.
func (t *Term) TrustPromptFolder(handle string) string { f, _ := t.trustFolder(handle); return f }

// TrustPromptGone is true only when the screen was read and it is not a folder-trust screen: the answer for something that lets
// go of a stall, which an unreadable screen must not.
func (t *Term) TrustPromptGone(handle string) bool {
	if t.headless(handle) {
		return true
	}
	text, ok := t.ScreenText(handle)
	if !ok {
		return false
	}
	_, shown := t.driver(handle).TrustScreen(strings.Split(text, "\n"))
	return !shown
}

// ---- reading a screen the other ways

// SessionOnScreen is whether an agent's session is at this terminal: as its hooks and process say when they know (SessionByHooks), else
// as the screen shows it: the vendor's composer box, a dialog's footer, or a turn the vendor's screen says is running. A shell prompt
// is none of those. known is false when the screen cannot be read.
func (t *Term) SessionOnScreen(handle string) (session, known bool) {
	if running, known := t.SessionByHooks(handle); known {
		return running, true
	}
	if t.headless(handle) {
		return true, true // its holder is up
	}
	scr := t.screen(handle, 40)
	if scr == nil {
		return false, false
	}
	tail := scr.Tail
	if ShellPromptIn(tail) {
		return false, true
	}
	if ComposerShape(tail) {
		return true, true
	}
	rows := tail
	if n := modalRows + 3; len(rows) > n {
		rows = rows[len(rows)-n:]
	}
	for _, r := range rows {
		for _, m := range modalMarkers {
			if strings.Contains(r, m) {
				return true, true
			}
		}
	}
	_, known = t.driver(handle).WorkingOnScreen(tail)
	return known, true
}

// ScreenBlocker is what on the screen a typed line would answer or merge into, from one read. Fail-closed: a screen that cannot
// be read blocks, because the cost of a wrong no is an answer given to a question nobody asked. The composer's own content is never
// read.
func (t *Term) ScreenBlocker(handle string) *Blocker {
	if t.headless(handle) {
		return nil
	}
	scr := t.screen(handle, 40)
	if scr == nil {
		return &Blocker{Kind: Unreadable}
	}
	return t.driver(handle).ScreenBlocker(scr.Tail)
}

// UsageLimitOpen is whether the dialog on this terminal's screen is the usage-limit one, the only dialog that waiting does not
// clear and a person is not answering.
func (t *Term) UsageLimitOpen(handle string) bool {
	if t.headless(handle) {
		return t.Chat.AtLimit(handle)
	}
	scr := t.screen(handle, 40)
	if scr == nil {
		return false
	}
	footer := FooterRow(scr.Tail)
	if footer < 0 {
		return false
	}
	d := ParseDialog(scr.Tail, footer)
	return d != nil && usageLimitDialog(d)
}

// TurnShown is whether the screen at handle draws a running turn; ok is false when it could not be read or no driver reads it.
func (t *Term) TurnShown(handle string) (shown, ok bool) {
	if t.headless(handle) {
		idle, known := t.Chat.Idle(handle)
		return known && !idle, known
	}
	d := t.driver(handle)
	if _, blind := d.(Blind); blind {
		return false, false
	}
	scr := t.screen(handle, 40)
	if scr == nil {
		return false, false
	}
	return d.TurnOnScreen(scr.Tail), true
}

// DialogUp is the dialog at handle that waits on a person. On a settled turn only the session picker counts: no hook reports it.
func (t *Term) DialogUp(handle string) *Blocker {
	b := t.ScreenBlocker(handle)
	if b != nil && b.Kind != Backgrounded && t.Turns != nil && t.Turns.Settled(handle) {
		return nil
	}
	return b
}

// LiveTerminals is every handle the host currently has, or nil when it could not say. nil is not an empty set: reading "I could
// not ask" as "there are none" would tear down a healthy team the first time the host was slow to answer.
func (t *Term) LiveTerminals() map[string]bool { return t.Backend.ListTerminals() }

// TerminalsOf is the terminals of the machine handle is on, nil when it could not say: a host of one machine lists all it has.
func (t *Term) TerminalsOf(handle string) map[string]bool {
	if m, ok := t.Backend.(interface{ TerminalsOf(string) map[string]bool }); ok {
		return m.TerminalsOf(handle)
	}
	return t.Backend.ListTerminals()
}

// LocalTerminals is this machine's terminals, nil when it could not say. No runner is asked.
func (t *Term) LocalTerminals() map[string]bool { return t.TerminalsOf("") }

// Alive is whether the host of handle's machine lists it.
func (t *Term) Alive(handle string) bool { m := t.TerminalsOf(handle); return m != nil && m[handle] }

// Wait idle: IdleTimeoutMs and IdleProbeMs are how long the daemon waits on a busy agent.
const (
	IdleTimeoutMs = 120_000
)

// Turns is what a session's hooks say of its turn (package turns); known false leaves the question to the screen.
type Turns interface {
	WaitIdle(handle string, timeout time.Duration) (idle, known bool)
	Background(handle string) (running string, known bool)
	Settled(handle string) bool
	Session(handle string) (running, known bool)
}

// SessionByHooks is whether a session runs at handle as its hooks and process say; known false leaves it to the screen.
func (t *Term) SessionByHooks(handle string) (running, known bool) {
	if t.Turns == nil {
		return false, false
	}
	return t.Turns.Session(handle)
}

// ShellLeft is why a line typed at handle would reach a shell, not a session, "" when it would not: as the hooks and process say when they
// know, else a shell prompt on the screen.
func (t *Term) ShellLeft(handle string) string {
	if t.headless(handle) {
		return ""
	}
	if running, known := t.SessionByHooks(handle); known {
		if !running {
			return "the session has ended, a shell is left"
		}
		return ""
	}
	if s := t.Backend.ReadScreen(handle, 40); s != nil && s.Source == "screen" && ShellPromptIn(s.Tail) {
		return "a shell prompt is showing, not a session"
	}
	return ""
}

// WaitIdle is whether the agent at handle is idle within timeoutMs.
func (t *Term) WaitIdle(handle string, timeoutMs int) bool {
	if t.headless(handle) {
		if idle, known := t.streamIdle(handle, time.Duration(timeoutMs)*time.Millisecond); known {
			return idle
		}
	}
	if t.Turns != nil {
		if idle, known := t.Turns.WaitIdle(handle, time.Duration(timeoutMs)*time.Millisecond); known {
			return idle
		}
	}
	if t.headless(handle) {
		return false // its hooks have not said, and there is no screen to ask
	}
	return t.Backend.WaitIdle(handle, timeoutMs, t.driver(handle).TurnOnScreen)
}
