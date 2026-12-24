package prompts

import (
	"cmp"
	"context"
	"time"

	"github.com/handline/handline/go/agentctl/term"
)

// CaptureSource marks a prompt row raised by hl screen: an agent asks to capture a window of an app that is not always allowed, and a
// person answers in the app, Allow once, Always allow the app for every agent, or Don't allow.
const CaptureSource = "capture"

// CaptureTool is the tool a capture ask names.
const CaptureTool = "Screen capture"

// answeredOnlyHere is raise's movedOn for a capture: the agent waits on hl screen, at no dialog of its own, so only a person's answer
// here ends the wait.
const answeredOnlyHere = false

// Capture is an agent's ask to capture a window of one app: the app by its bundle id and its name, and why. Keep, which an Always allow
// runs before the call is let go, keeps the app allowed for every agent; nil offers no Always allow (an app with no bundle id).
type Capture struct {
	// Kind is "control" for an ask to click and type in the app; "" asks to capture it.
	Kind              string
	Bundle, Name, Why string
	Keep              func() error
}

// AskCapture raises agent's ask to capture c's app as a prompt row and waits for a person's answer, as AskPermission does: answered
// false when ctx ends or HookWaitS passes first. ask is the key hl sends on each of its tries, so a try after a daemon restart takes back
// the row of the one before.
func (e *Env) AskCapture(ctx context.Context, agent, ask string, c Capture) (d Decision, answered bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, HookWaitS*time.Second)
	defer cancel()
	title, tool := "Capture "+c.Name, CaptureTool
	if c.Kind == "control" {
		title, tool = "Control "+c.Name, "Screen control"
	}
	panel := []string{title, c.Bundle, c.Why}
	q := question{agent: agent, kind: term.PromptPermission, title: title, panel: panel, keep: c.Keep, detail: map[string]any{
		"agent": agent, "vendor": e.vendorOf(agent), "source": CaptureSource, "tool": tool, "kind": cmp.Or(c.Kind, "capture"), "command": title, "reason": c.Why,
		"title": title, "lines": panel, "app": map[string]any{"bundle": c.Bundle, "name": c.Name}, "offer_always": c.Keep != nil}}
	q.setAsk(ask, -1)
	return e.raise(ctx, q, answeredOnlyHere)
}
