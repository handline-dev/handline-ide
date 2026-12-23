package screenpipe

import (
	"encoding/json"
	"net/url"
	"slices"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

var timeAfter = time.After

// num is a JSON number as it comes off a connection (json.Number) or as Go wrote it.
func num(v any) (float64, bool) {
	switch n := v.(type) {
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	}
	return 0, false
}

const maxText = 16384

// DeviceButtons are a device's buttons a person presses (a button event); a platform may lack one. Turns are where a rotate event turns
// it.
var (
	DeviceButtons = []string{"home", "back", "appswitch"}
	Turns         = []string{"portrait", "left", "right", "upsidedown"}
	Moves         = []string{"back", "forward", "reload", "stop", "open"}
)

// OnDevice is whether ev is a device's button or turn, which only a device takes.
func (ev Input) OnDevice() bool { return ev.Kind == "button" || ev.Kind == "rotate" }

// ParseInput is a ScreenInput from the wire.
func ParseInput(v any) (Input, error) {
	m, ok := v.(map[string]any)
	if !ok {
		return Input{}, rpc.BadParam("event is a ScreenInput", "event")
	}
	str := func(k string) string { s, _ := m[k].(string); return s }
	ev := Input{Kind: str("kind"), Action: str("action"), Button: str("button"), Key: str("key"), Code: str("code"), Text: str("text"),
		Name: str("name"), To: str("to"), Go: str("go"), URL: str("url")}
	ev.X, _ = num(m["x"])
	ev.Y, _ = num(m["y"])
	ev.DX, _ = num(m["dx"])
	ev.DY, _ = num(m["dy"])
	if n, ok := num(m["clicks"]); ok {
		ev.Clicks = int(n)
	}
	if n, ok := num(m["modifiers"]); ok {
		ev.Modifiers = int(n)
	}
	switch ev.Kind {
	case "mouse":
		if !slices.Contains([]string{"move", "down", "up"}, ev.Action) {
			return Input{}, rpc.BadParam("a mouse event's action is move, down or up", "event")
		}
		if ev.Action != "move" && !slices.Contains([]string{"left", "middle", "right"}, ev.Button) {
			return Input{}, rpc.BadParam("a mouse down or up names its button: left, middle or right", "event")
		}
	case "wheel":
	case "key":
		if ev.Action != "down" && ev.Action != "up" || ev.Key == "" {
			return Input{}, rpc.BadParam("a key event has action down or up and its key", "event")
		}
	case "text":
		if ev.Text == "" || len(ev.Text) > maxText {
			return Input{}, rpc.BadParam("a text event has 1 to 16384 bytes of text", "event")
		}
	case "button":
		if !slices.Contains(DeviceButtons, ev.Name) {
			return Input{}, rpc.BadParam("a button event names home, back or appswitch", "event")
		}
	case "rotate":
		if !slices.Contains(Turns, ev.To) {
			return Input{}, rpc.BadParam("a rotate event turns to portrait, left, right or upsidedown", "event")
		}
	case "nav":
		if !slices.Contains(Moves, ev.Go) {
			return Input{}, rpc.BadParam("a nav event goes back, forward, reload, stop or open", "event")
		}
		if u, err := url.Parse(ev.URL); ev.Go == "open" && (err != nil || u.Scheme == "") {
			return Input{}, rpc.BadParam("a nav open names a whole address with its scheme, as https://example.com", "event")
		}
	default:
		return Input{}, rpc.BadParam("event kind is mouse, wheel, key, text, button, rotate or nav", "event")
	}
	return ev, nil
}

// Wire is ev as ParseInput reads it.
func (ev Input) Wire() map[string]any {
	return map[string]any{"kind": ev.Kind, "action": ev.Action, "x": ev.X, "y": ev.Y, "dx": ev.DX, "dy": ev.DY, "button": ev.Button,
		"clicks": ev.Clicks, "key": ev.Key, "code": ev.Code, "text": ev.Text, "modifiers": ev.Modifiers, "name": ev.Name, "to": ev.To,
		"go": ev.Go, "url": ev.URL}
}
