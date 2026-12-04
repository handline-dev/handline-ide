package term

import (
	"strings"
	"sync"
	"time"
)

// What a press did.
const (
	Cleared    = "cleared"
	StillOpen  = "still-open"
	NotPressed = "not-pressed"

	NoDialog     = "no dialog is open"
	ScreenUnread = "its screen could not be read"

	// A dialog's own read starts at the ordinary width and, once a footer is seen at all, doubles up to the max before falling
	// back to TruncatedTitle: a long enough command pushes the panel's top rule and title past a 40-line read.
	dialogReadStart = 40
	dialogReadMax   = 400

	PromptPermission = "permission"
)

// Term reads and presses one host's terminals. Driver says which vendor's wording a handle's screen is read by: the agent the
// daemon recorded there, else the default vendor's. Settle is how long a press is given between reads (PressSettle by default;
// a test sets it to nothing).
type Term struct {
	Backend Backend
	Driver  func(handle string) Driver
	Settle  time.Duration
	// Sleep and Now are the clock the waits on a screen run on; nil is the time package's. A test gives them a fake one.
	Sleep func(time.Duration)
	Now   func() time.Time
	// Turns, when set, is asked first whether a session is mid-turn or has background work; where it does not know, the screen is read.
	Turns Turns
	// Chat, when set, names the terminals whose session runs headless: no screen of theirs is read and no key reaches them.
	Chat Chat
	// HeadlessEndWait is how long a headless session is given to end on its stream before its terminal is closed under it.
	HeadlessEndWait time.Duration

	cacheMu sync.Mutex
	cache   map[string]cachedBlocker // ScreenBlockerCached's reads, by handle
}

const (
	// How long a dialog is given to go after Esc, read again each time.
	PressSettle      = 500 * time.Millisecond
	pressSettleReads = 4
)

// New is a Term on b with the driver lookup drv: the agent CLI's wording of the screen of a handle. A handle it gives none for is read blind.
func New(b Backend, drv func(handle string) Driver) *Term {
	return &Term{Backend: b, Driver: drv, Settle: PressSettle, HeadlessEndWait: 10 * time.Second}
}

func (t *Term) driver(handle string) Driver {
	if t.Driver != nil {
		if d := t.Driver(handle); d != nil {
			return d
		}
	}
	return Blind{}
}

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

// sendKey sends one named key: Enter is a bare Enter, anything else is typed with no Enter.
func (t *Term) sendKey(handle, key string) (bool, string) {
	if key == Enter {
		return t.Send(handle, "", true)
	}
	return t.Send(handle, key, false)
}

// readDialog is (tail, footer, dialog) for handle's screen now: the one read every caller that looks at or presses a dialog goes
// through, so a long command's dialog (found only by widening) is exactly as pressable as it is visible. tail is nil when the
// screen could not be read; footer is -1 when what was read has no dialog on it; dialog can still be nil with both set.
// allowTruncated false is for the daemon's own autonomous presses: pressing Esc on a dialog it could not read the whole of is a
// choice made on too little to make it safely. first is a read the caller already made at the default width.
func (t *Term) readDialog(handle string, allowTruncated bool, first *Screen) (tail []string, footer int, dialog *Dialog) {
	scr := first
	if scr == nil {
		scr = t.screen(handle, dialogReadStart)
	}
	limit := dialogReadStart
	for {
		if scr == nil {
			return nil, -1, nil
		}
		tail = scr.Tail
		footer = FooterRow(tail)
		if footer < 0 {
			return tail, -1, nil
		}
		maxed := limit >= dialogReadMax
		hasRule := false
		for _, x := range tail[:footer] {
			if ruleRE.MatchString(strings.TrimSpace(x)) {
				hasRule = true
				break
			}
		}
		if maxed || hasRule {
			return tail, footer, ParseDialog(tail, footer, maxed && allowTruncated)
		}
		limit = min(limit*2, dialogReadMax)
		scr = t.screen(handle, limit)
	}
}

// DialogOnScreen is the confirmation dialog this terminal shows now, parsed, or nil when there is none or it cannot be read.
func (t *Term) DialogOnScreen(handle string) *Dialog {
	_, _, d := t.readDialog(handle, true, nil)
	return d
}

// pressDialog presses the key pick(dialog) names on the dialog on this terminal's screen, if and only if the screen just read
// says it may be pressed. The screen is read here, immediately before the key, and read again after it: what is pressed is what
// is on screen now. Nothing is pressed on a screen that cannot be read, is not a dialog, or has a title or options that do not
// parse; a key that is sent and does not close the dialog is reported as still open, not repeated.
func (t *Term) pressDialog(handle string, pick func(*Dialog) (string, string), keyName string, allowTruncated bool) (outcome, title, why string) {
	tail, footer, dialog := t.readDialog(handle, allowTruncated, nil)
	if tail == nil {
		return NotPressed, "", ScreenUnread
	}
	if footer < 0 {
		return NotPressed, "", NoDialog
	}
	if dialog == nil {
		return NotPressed, "", "its title or options could not be parsed"
	}
	key, why := pick(dialog)
	if key == "" {
		return NotPressed, dialog.Title, why
	}
	if ok, out := t.sendKey(handle, key); !ok {
		return NotPressed, dialog.Title, "the key could not be sent: " + Cut(out, 120)
	}
	for i := 0; i < pressSettleReads; i++ {
		time.Sleep(t.Settle)
		afterTail, afterFooter, after := t.readDialog(handle, allowTruncated, nil)
		if afterTail == nil {
			continue // not evidence either way
		}
		if afterFooter < 0 {
			return Cleared, dialog.Title, ""
		}
		if after != nil && after.Title != dialog.Title {
			// Not the dialog the key was pressed on: that one is gone, whatever this new one is.
			return Cleared, dialog.Title, ""
		}
	}
	return StillOpen, dialog.Title, "the dialog is still on screen after " + keyName
}

// DeclineDialog presses Esc on the dialog on this terminal's screen, if and only if the screen just read says that declines it.
// Never on a truncated read: this is the daemon choosing on its own.
func (t *Term) DeclineDialog(handle string) (string, string, string) {
	return t.pressDialog(handle, DecliningKey, "Esc", false)
}

// AnswerDialog presses the number of the option choose(vendor, dialog) names on the dialog on this terminal's screen. The number
// is read off the screen just read, never remembered. A vendor's folder-trust screen is never answered here: that stays with the
// trust roots. A number over 9 is not one key and is refused (choose returns 0 for no answer).
//
// Whether a digit alone selects is not measured. When the digit leaves the same dialog open with the chosen option now the
// highlighted one and the footer saying Enter confirms, Enter is pressed once, on a fresh read.
func (t *Term) AnswerDialog(handle string, choose func(vendor string, d *Dialog) int) (string, string, string) {
	drv := t.driver(handle)
	var pressed []int
	pick := func(d *Dialog) (string, string) {
		if _, shown := drv.TrustScreen(d.Body); shown {
			return "", "a folder-trust screen is answered by the trust roots only"
		}
		number := choose(drv.Name(), d)
		if number == 0 {
			return "", "no standing answer for this dialog"
		}
		key, why := digitKey(d, number)
		if key != "" {
			pressed = append(pressed, number)
		}
		return key, why
	}
	outcome, title, why := t.pressDialog(handle, pick, "the option's number", true)
	if outcome != StillOpen {
		return outcome, title, why
	}
	replaced := false
	confirm := func(d *Dialog) (string, string) {
		if d.Title != title {
			replaced = true // the ruled dialog is gone, another stands where it was
			return "", "another dialog is on screen now"
		}
		if highlightedNumber(d) != pressed[0] {
			return "", "the chosen option is not the highlighted one"
		}
		if !strings.Contains(d.Footer, "Enter to confirm") {
			return "", "its footer does not say Enter confirms"
		}
		return Enter, ""
	}
	o2, t2, w2 := t.pressDialog(handle, confirm, "Enter", true)
	if replaced {
		return Cleared, title, ""
	}
	if o2 != NotPressed {
		return o2, t2, w2
	}
	// It closed between the two reads, or the screen is not one to press on.
	if w2 == NoDialog {
		return Cleared, title, ""
	}
	return StillOpen, title, why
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

// BackgroundWork is what the session itself says is still running behind its prompt ("2 monitors"), "" when it says nothing; ok
// is false when its screen could not be read.
func (t *Term) BackgroundWork(handle string) (string, bool) {
	if t.headless(handle) {
		if running, known := t.Chat.Background(handle); known {
			return running, true
		}
	}
	if running, known := t.hookBackground(handle); known {
		return running, true
	}
	scr := t.screen(handle, 40)
	if scr == nil {
		return "", false
	}
	return FooterBackground(scr.Tail)
}

// IdleWithBackground is whether the screen shows a session idle at its prompt with work running behind it.
func (t *Term) IdleWithBackground(handle string) bool {
	if t.headless(handle) {
		idle, idleKnown := t.Chat.Idle(handle)
		running, known := t.Chat.Background(handle)
		if idleKnown && known {
			return idle && running != ""
		}
	}
	if running, known := t.hookBackground(handle); known {
		return running != ""
	}
	scr := t.screen(handle, 40)
	return scr != nil && t.driver(handle).IdleWithBackground(scr.Tail)
}

// hookBackground is what the last Stop said still runs, unless a readable footer shows nothing behind the prompt: the Stop's list can
// keep an entry the session no longer shows, and the footer is what the user sees.
func (t *Term) hookBackground(handle string) (string, bool) {
	if t.Turns == nil {
		return "", false
	}
	running, known := t.Turns.Background(handle)
	if !known || running == "" {
		return running, known
	}
	if scr := t.screen(handle, 40); scr != nil {
		if shown, ok := FooterBackground(scr.Tail); ok && shown == "" {
			return "", true
		}
	}
	return running, true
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
	d := ParseDialog(scr.Tail, footer, false)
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
	IdleProbeMs   = 3_000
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

// IdleNow is whether the agent is idle right now, without blocking the caller.
func (t *Term) IdleNow(handle string) bool {
	if t.headless(handle) {
		if idle, known := t.Chat.Idle(handle); known {
			return idle
		}
	}
	if t.Turns != nil {
		if idle, known := t.Turns.WaitIdle(handle, 0); known {
			return idle
		}
	}
	return t.WaitIdle(handle, IdleProbeMs)
}

// TypeableNow is idle and nothing on screen that a typed line would answer.
func (t *Term) TypeableNow(handle string) bool {
	return (t.IdleNow(handle) || t.IdleWithBackground(handle)) && t.ScreenBlocker(handle) == nil
}
