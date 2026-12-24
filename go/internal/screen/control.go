package screen

import (
	"context"
	"slices"
	"strings"
	"sync"
	"unicode"

	"github.com/handline/handline/go/protocol/rpc"
)

// Kinds of grant: Capture lets an agent take pictures of an app's windows, Control lets it also click, type and press keys in them, so
// a control grant implies capture of that app. An always entry with no kind is a capture one.
const (
	KindCapture = "capture"
	KindControl = "control"
)

// covers is whether an always entry of kind have allows what kind want asks for.
func covers(have, want string) bool {
	return want != KindControl || have == KindControl
}

// grants are the one-off control grants, "Allow until Stop": an agent's app by bundle id and process, kept until the agent's Stop, a
// person's Take over or the end of its turn (EndControl).
type grants struct {
	mu   sync.Mutex
	held map[string][]grant
}

type grant struct {
	bundle string
	pid    int64
}

func (g *grants) add(agent string, w Window) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.held == nil {
		g.held = map[string][]grant{}
	}
	g.held[agent] = append(g.held[agent], grant{w.Bundle, w.PID})
}

func (g *grants) has(agent string, w Window) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return slices.Contains(g.held[agent], grant{w.Bundle, w.PID})
}

// EndControl ends agent's control of its window, as its turn ends: its one-off grants, and the watches of the window.
func (e *Env) EndControl(agent string) {
	e.Revoke(agent)
	e.endWatches(agent)
}

// AllowControl is nil when agent may click, type and press keys in w: refused for an app that is never driven, allowed by an always
// control entry or a grant that has not ended, else asked of a person, whose Allow lasts until Stop.
func (e *Env) AllowControl(ctx context.Context, agent, ask, why string, w Window) error {
	if reason := RefuseApp(w.Bundle); reason != "" {
		return rpc.Refused("control of "+w.App+" is refused: "+reason, "", "")
	}
	if e.grants.has(agent, w) {
		return nil
	}
	asked, err := e.allowed(ctx, agent, ask, why, KindControl, w)
	if err == nil && asked { // an always entry is read each time, so taking it off ends the control at once
		e.grants.add(agent, w)
	}
	return err
}

// neverDriven are the bundle ids (each a prefix) of apps an agent never drives: password managers and the system's own
// security apps.
var neverDriven = []string{
	"com.1password.", "com.agilebits.", "com.bitwarden.", "com.lastpass.", "com.dashlane.", "org.keepassxc.", "org.keepassx.",
	"com.keepersecurity.", "com.nordsec.nordpass", "com.sinew.enpass", "ch.protonmail.pass", "me.proton.pass", "com.apple.passwords",
	"com.apple.keychainaccess", "com.apple.securityagent", "com.apple.loginwindow", "com.apple.systempreferences",
	"com.apple.preferences.", "com.apple.coreservices.uiagent", "com.apple.systemuiserver",
}

// RefuseApp says why an app is never driven, "" for one that may be.
func RefuseApp(bundle string) string {
	b := strings.ToLower(bundle)
	for _, p := range neverDriven {
		if strings.HasPrefix(b, p) {
			return "it holds passwords or the system's security"
		}
	}
	return ""
}

var modifierAlias = map[string]string{
	"cmd": "cmd", "command": "cmd", "super": "cmd", "meta": "cmd", "win": "cmd", "windows": "cmd", "opt": "opt", "option": "opt", "alt": "opt",
	"ctrl": "ctrl", "control": "ctrl", "shift": "shift",
}

var keySymbols = strings.NewReplacer("⌘", " cmd ", "⌥", " opt ", "⌃", " ctrl ", "⇧", " shift ", "⎋", " escape ", "⏏", " eject ")

// RefuseKeys says why a key combination such as "cmd+shift+q" is never pressed, "" for one that may be: quit, log out, lock, force quit
// and put the Mac to sleep. Any key of the chord counts, however the modifiers are spelled.
func RefuseKeys(combo string) string {
	mods := map[string]bool{}
	var keys []string
	for _, part := range strings.FieldsFunc(keySymbols.Replace(strings.ToLower(combo)), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if m, ok := modifierAlias[part]; ok {
			mods[m] = true
		} else {
			keys = append(keys, part)
		}
	}
	for _, key := range keys {
		switch {
		case key == "q" && mods["cmd"]:
			return "it quits an app or logs out or locks the Mac"
		case (key == "escape" || key == "esc") && mods["cmd"] && mods["opt"]:
			return "it opens force quit"
		case (key == "power" || key == "eject") && (mods["ctrl"] || (mods["cmd"] && mods["opt"])):
			return "it shuts down, restarts or sleeps the Mac"
		}
	}
	return ""
}
