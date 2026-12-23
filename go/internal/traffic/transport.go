package traffic

import (
	"bytes"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// envelope is a JSON-RPC message's method and id, read from its keys up to the first of params or result, so what the message carries
// is never read; an error, which carries no work, is passed over (the daemon's answers put it before the id). A sender that puts params
// or result first gives neither: every client of the daemon and the daemon itself name them first.
func envelope(raw []byte) (method, id string) {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return "", ""
	}
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return method, id
		}
		switch t {
		case "params", "result":
			return method, id
		case "method":
			v, _ := d.Token()
			method, _ = v.(string)
		case "id":
			switch v, _ := d.Token(); v := v.(type) {
			case json.Number:
				id = "n" + v.String()
			case string:
				id = "s" + v
			}
		default:
			var skip json.RawMessage
			if d.Decode(&skip) != nil {
				return method, id
			}
		}
	}
	return method, id
}

// liveScreen is the screen methods of a live screen: its frames, input and hold. The others (a shot, a picture, the list) cross the relay.
var liveScreen = map[string]bool{"screen.attach": true, "screen.detach": true, "screen.input": true, "screen.take": true,
	"screen.release": true, "screen.close": true, "screen.act": true, "screen.status": true, "screen_frame": true,
	"webtab.frame": true, "webtab.passkey": true}

// LiveScreenMethod reports whether a method carries a live screen or controls it.
func LiveScreenMethod(method string) bool { return liveScreen[method] }

// ScreenMethod reports whether a method belongs to live screens or web tabs.
func ScreenMethod(m string) bool {
	return liveScreen[m] || strings.HasPrefix(m, "webtab.")
}

// maxPending bounds the screen calls a connection waits to see answered: a call never answered is let go once it is that far behind.
const maxPending = 256

// Transport counts each message of an rpc transport into the meter: its kind of traffic from its method, or for an answer the method of
// the call it answers; its kind of device once the connection's hello names its device (BindDevice).
type Transport struct {
	rpc.Transport
	m      *Meter
	kindOf func(device string) string

	mu     sync.Mutex
	device string
	// asked holds the ids of screen calls each way not answered yet: from the device (answered out) and to it (answered in).
	askedIn, askedOut map[string]struct{}
}

// Wrap is tr counted into m; kindOf is the devices.kind of a device id.
func Wrap(tr rpc.Transport, m *Meter, kindOf func(device string) string) *Transport {
	return &Transport{Transport: tr, m: m, kindOf: kindOf, device: Other, askedIn: map[string]struct{}{}, askedOut: map[string]struct{}{}}
}

// BindDevice is the connection's hello naming its device (rpc.DeviceBound).
func (t *Transport) BindDevice(id string) {
	k := DeviceKind(t.kindOf(id))
	t.mu.Lock()
	t.device = k
	t.mu.Unlock()
}

func (t *Transport) ReadMessage(timeout time.Duration) ([]byte, error) {
	b, err := t.Transport.ReadMessage(timeout)
	if err == nil {
		t.count(b, In)
	}
	return b, err
}

// WriteMessage counts b before it is written, so an answer read back at once finds the call it answers.
func (t *Transport) WriteMessage(b []byte) error {
	t.count(b, Out)
	return t.Transport.WriteMessage(b)
}

// KeepAlive pings through the transport under it, when it can (rpc.Conn.KeepAlive).
func (t *Transport) KeepAlive(dead time.Duration, done <-chan struct{}) {
	if k, ok := t.Transport.(interface {
		KeepAlive(time.Duration, <-chan struct{})
	}); ok {
		k.KeepAlive(dead, done)
	}
}

// Close closes the transport under it, when it can be closed (rpc.Conn.HangUp).
func (t *Transport) Close() error {
	if c, ok := t.Transport.(interface{ Close() error }); ok {
		return c.Close()
	}
	return nil
}

func (t *Transport) count(b []byte, way Way) {
	method, id := envelope(b)
	t.mu.Lock()
	asked, answered := t.askedIn, t.askedOut // a call one way is answered the other way
	if way == Out {
		asked, answered = t.askedOut, t.askedIn
	}
	traffic := Rest
	switch {
	case method != "" && ScreenMethod(method):
		traffic = Screen
		if id != "" {
			if len(asked) >= maxPending {
				clear(asked)
			}
			asked[id] = struct{}{}
		}
	case method == "" && id != "":
		if _, ok := answered[id]; ok {
			traffic = Screen
			delete(answered, id)
		}
	}
	device := t.device
	t.mu.Unlock()
	t.m.Add(device, traffic, way, len(b))
}
