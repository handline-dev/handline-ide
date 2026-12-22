// Package relaytest is docs/relay.md's relay on loopback for tests: a token is "<device>:<role>", and frames pass to the device they name
// as the roles allow. It keeps every payload it passed, to show it saw no plaintext.
package relaytest

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// Relay is the relay's state; serve it at /v1/relay with ServeHTTP.
type Relay struct {
	mu      sync.Mutex
	conns   map[string]*conn
	revoked map[string]bool
	seen    [][]byte
	slow    bool
}

type conn struct {
	ws   *websocket.Conn
	role string
	wmu  sync.Mutex
}

func (c *conn) send(typ int, b []byte) {
	c.wmu.Lock()
	defer c.wmu.Unlock()
	_ = c.ws.WriteMessage(typ, b) // a gone peer is dropped by its own read loop
}

// up and down are a peer coming and leaving, as announce says it.
const up, down = true, false

func mayReach(from, to string) bool { return from == "owner" || to == "owner" }

// New is a relay with no one on it.
func New() *Relay { return &Relay{conns: map[string]*conn{}, revoked: map[string]bool{}} }

// Seen is every payload the relay passed.
func (r *Relay) Seen() [][]byte {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([][]byte(nil), r.seen...)
}

// SlowNext has the relay drop the next frame and answer slow, as the account's rate would.
func (r *Relay) SlowNext() {
	r.mu.Lock()
	r.slow = true
	r.mu.Unlock()
}

// Has says whether device is connected.
func (r *Relay) Has(device string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.conns[device] != nil
}

// Kick closes device's connection, as a relay that restarts does.
func (r *Relay) Kick(device string) {
	r.mu.Lock()
	c := r.conns[device]
	r.mu.Unlock()
	if c != nil {
		c.ws.Close()
	}
}

// Revoke closes the device's link and refuses tokens already issued for it.
func (r *Relay) Revoke(device string) {
	r.mu.Lock()
	r.revoked[device] = true
	c := r.conns[device]
	r.mu.Unlock()
	if c != nil {
		_ = c.ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4003, "removed"), time.Now().Add(time.Second))
		_ = c.ws.Close()
	}
}

// testPeer also accepts the account server fixture's v1-shaped page token.
func testPeer(token string) (string, string) {
	version, body, _ := strings.Cut(token, ".")
	if version == "v1" {
		payload, _, _ := strings.Cut(body, ".")
		raw, err := base64.RawURLEncoding.DecodeString(payload)
		var peer struct {
			Device string `json:"device"`
			Role   string `json:"role"`
		}
		if err == nil && json.Unmarshal(raw, &peer) == nil {
			return peer.Device, peer.Role
		}
	}
	device, role, _ := strings.Cut(token, ":")
	return device, role
}

func (r *Relay) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	device, role := testPeer(req.URL.Query().Get("token"))
	if device == "" || role == "" {
		http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
		return
	}
	r.mu.Lock()
	if r.revoked[device] {
		r.mu.Unlock()
		http.Error(w, `{"error":"removed"}`, http.StatusForbidden)
		return
	}
	upgrader := websocket.Upgrader{}
	ws, err := upgrader.Upgrade(w, req, nil)
	if err != nil {
		r.mu.Unlock()
		return
	}
	c := &conn{ws: ws, role: role}
	if old := r.conns[device]; old != nil {
		old.ws.Close()
	}
	peers := []map[string]string{}
	for d, o := range r.conns {
		if d != device && mayReach(role, o.role) {
			peers = append(peers, map[string]string{"device": d, "role": o.role})
		}
	}
	b, _ := json.Marshal(map[string]any{"type": "peers", "peers": peers})
	c.send(websocket.TextMessage, b)
	r.conns[device] = c
	r.mu.Unlock()
	r.announce(device, role, up)
	defer func() {
		r.mu.Lock()
		gone := r.conns[device] == c
		if gone {
			delete(r.conns, device)
		}
		r.mu.Unlock()
		if gone {
			r.announce(device, role, down)
		}
	}()
	for {
		_, msg, err := ws.ReadMessage()
		if err != nil {
			return
		}
		if len(msg) < 1 || len(msg) < 1+int(msg[0]) {
			continue
		}
		n := int(msg[0])
		to, payload := string(msg[1:1+n]), msg[1+n:]
		r.mu.Lock()
		dst := r.conns[to]
		slow := r.slow
		r.slow = false
		if dst != nil && mayReach(role, dst.role) && !slow {
			r.seen = append(r.seen, append([]byte(nil), payload...))
		}
		r.mu.Unlock()
		switch {
		case slow:
			b, _ := json.Marshal(map[string]any{"type": "slow", "device": to, "retry_ms": 10})
			c.send(websocket.TextMessage, b)
		case dst == nil || !mayReach(role, dst.role):
			b, _ := json.Marshal(map[string]any{"type": "gone", "device": to})
			c.send(websocket.TextMessage, b)
		default:
			out := append([]byte{byte(len(device))}, device...)
			dst.send(websocket.BinaryMessage, append(out, payload...))
		}
	}
}

func (r *Relay) announce(device, role string, isUp bool) {
	b, _ := json.Marshal(map[string]any{"type": "peer", "device": device, "role": role, "up": isUp})
	r.mu.Lock()
	var to []*conn
	for d, c := range r.conns {
		if d != device && mayReach(c.role, role) {
			to = append(to, c)
		}
	}
	r.mu.Unlock()
	for _, c := range to {
		c.send(websocket.TextMessage, b)
	}
}
