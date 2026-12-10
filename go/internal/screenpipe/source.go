// Package screenpipe is the screen pipeline: a source an agent has open on its machine (its browser first) sends frames to every client
// that watches it and takes a person's input back, from the one who took it (screen.attach, input, take, give_back, detach). The
// agent's own use of the source (screen.act) is refused while a person holds it, and shown to watchers as it happens.
package screenpipe

import "errors"

// Frame is one picture of the source: a JPEG, and the size of what it shows in the units input is given in.
type Frame struct {
	JPEG          []byte
	Width, Height int
}

// Input is one thing a person does on the source. Kind mouse (Action move, down or up, at X, Y with Button and Clicks), wheel (DX, DY
// at X, Y), key (Action down or up; Text is what a down types), text (Text, as a paste), a device's button (Name) or its rotate (To), or
// nav, a browser bar's move (Go back, forward, reload, stop, or open URL).
type Input struct {
	Kind, Action string
	X, Y, DX, DY float64
	Button       string
	Clicks       int
	Key, Code    string
	Text         string
	Modifiers    int
	Name, To     string
	Go, URL      string
}

// Source is one screen of one agent on this machine.
type Source interface {
	// Start sends each frame to frame until Stop; ended is told once if the source goes away first.
	Start(frame func(Frame), ended func()) error
	Stop()
	Input(Input) error
	// Release clears what a person who held the source leaves behind that the agent must not read: each password field they typed
	// into and did not submit.
	Release() error
}

// Typer is a source that knows whether a password field a person typed into still holds what they typed, not submitted: a hold is not
// given back for being idle while one does.
type Typer interface {
	Typed() (bool, error)
}

// TabSource is a source that is the app's web tab the agent drives, not its own browser.
type TabSource interface {
	Source
	WebTab()
}

// PasskeySource is a source whose page can wait on a passkey or security key request (WebAuthn), which nobody can give it here: the app's
// web tab leaves one pending, and a watch carries no Touch ID or key.
type PasskeySource interface {
	Source
	// Passkeys is given before Start what is told whether the page waits on one: once at the start, then at each change, until Stop.
	Passkeys(pending func(bool))
}

// ErrNotOpen is an Opener's answer for an agent with no such source open.
var ErrNotOpen = errors.New("not open")

// Opener is the source an agent has open on this machine, ErrNotOpen when it has none.
type Opener func(agent, source string) (Source, error)

// Sources is every source kind there is: an agent's browser (hl browser) and its booted simulator (hl sim).
var Sources = []string{"browser", "sim"}

// Window is the native window an agent captured last (hl screen): it is named in its view, and has no pictures to watch.
const Window = "window"

// ByKind is one opener per source kind.
func ByKind(open map[string]Opener) Opener {
	return func(agent, source string) (Source, error) {
		if o := open[source]; o != nil {
			return o(agent, source)
		}
		return nil, ErrNotOpen
	}
}
