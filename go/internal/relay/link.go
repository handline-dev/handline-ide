// Package relay is a device's end of the relay (docs/relay.md): one WebSocket to the cluster's relay, Noise sessions over it with the
// devices it may reach, and streams inside each session that the daemon serves and dials as it does a TCP connection. The relay sees
// only who talks to whom; every byte between two devices is encrypted end to end with keys from the pairing.
package relay

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/internal/netgate"
)

// Roles a relay token gives a connection.
const (
	RoleOwner = "owner"
)

// Close codes the relay ends a connection with.
const (
	CodeExpired = 4001 // the token expired: connect again with a new one
	codeRemoved = 4003 // the relay stopped accepting this device
)

var errDeviceBlocked = errors.New("the relay no longer accepts this device")

// DeviceBlocked recognizes the relay's block notices, also used for a suspension.
func DeviceBlocked(err error) bool {
	var closeErr *websocket.CloseError
	return errors.Is(err, errDeviceBlocked) || errors.As(err, &closeErr) && closeErr.Code == codeRemoved
}

// pingEvery keeps the connection seen as alive by both ends; a link that hears nothing for pongWait is dead.
var (
	pingEvery = 30 * time.Second
	pongWait  = 90 * time.Second
)

// Peer is a device the relay says this connection may reach.
type Peer struct {
	Device string `json:"device"`
	Role   string `json:"role"`
}

// Handler is what a link tells its owner, one call at a time, in the order the relay sent them.
type Handler interface {
	Frame(from string, payload []byte)
	PeerUp(p Peer)
	PeerDown(device string)
	// Lost is a frame to device the relay dropped: it is not there, may not be reached, or the account's rate held it (retry > 0).
	Lost(device string, retry time.Duration)
}

// Link is one connection to the relay.
type Link struct {
	Peers []Peer // who was there when the link came up
	ws    *websocket.Conn
	wmu   sync.Mutex
	done  chan struct{}
	err   error // why the link ended, set before done closes
}

// RelayURL is the relay's address for the account server at base (https://host): wss://host/v1/relay.
func RelayURL(base string) (string, error) {
	u, err := url.Parse(strings.TrimRight(base, "/"))
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("not an account server address: %q", base)
	}
	switch u.Scheme {
	case "https":
		u.Scheme = "wss"
	case "http":
		u.Scheme = "ws"
	default:
		return "", fmt.Errorf("not an account server address: %q", base)
	}
	u.Path += "/v1/relay"
	return u.String(), nil
}

// Dial connects to the relay of the account server at base with token and reads the relay's first message, the peers present
// (Peers); Start then reads the rest.
func Dial(base, token string) (*Link, error) {
	addr, err := RelayURL(base)
	if err != nil {
		return nil, err
	}
	d := websocket.Dialer{HandshakeTimeout: 15 * time.Second, Proxy: http.ProxyFromEnvironment, NetDialContext: netgate.Dial(true)}
	ws, resp, err := d.Dial(addr+"?token="+url.QueryEscape(token), nil)
	if resp != nil && resp.Body != nil {
		defer resp.Body.Close()
	}
	if err != nil {
		if resp != nil {
			if resp.StatusCode == http.StatusForbidden && resp.Body != nil {
				var answer struct {
					Error string `json:"error"`
				}
				if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&answer) == nil && answer.Error == "removed" {
					return nil, errDeviceBlocked
				}
			}
			return nil, fmt.Errorf("the relay refused the connection: %s", resp.Status)
		}
		return nil, fmt.Errorf("cannot reach the relay: %w", err)
	}
	l := &Link{ws: ws, done: make(chan struct{})}
	if err := ws.SetReadDeadline(time.Now().Add(pongWait)); err != nil {
		ws.Close()
		return nil, err
	}
	ws.SetPongHandler(func(string) error { return ws.SetReadDeadline(time.Now().Add(pongWait)) })
	typ, first, err := ws.ReadMessage()
	if err != nil {
		ws.Close()
		return nil, fmt.Errorf("the relay said nothing: %w", err)
	}
	var hello struct {
		Type  string `json:"type"`
		Peers []Peer `json:"peers"`
	}
	if typ != websocket.TextMessage || json.Unmarshal(first, &hello) != nil || hello.Type != "peers" {
		ws.Close()
		return nil, fmt.Errorf("the relay's first message is not its list of peers: %d %q", typ, first)
	}
	l.Peers = hello.Peers
	return l, nil
}

// Start reads the link into h until it ends. Call it once.
func (l *Link) Start(h Handler) {
	go l.read(h)
	go l.ping()
}

// Send passes payload to device through the relay.
func (l *Link) Send(device string, payload []byte) error {
	if len(device) == 0 || len(device) > 255 {
		return fmt.Errorf("not a device id: %q", device)
	}
	frame := make([]byte, 0, 1+len(device)+len(payload))
	frame = append(frame, byte(len(device)))
	frame = append(frame, device...)
	frame = append(frame, payload...)
	l.wmu.Lock()
	defer l.wmu.Unlock()
	if err := l.ws.SetWriteDeadline(time.Now().Add(pongWait)); err != nil {
		return err
	}
	return l.ws.WriteMessage(websocket.BinaryMessage, frame)
}

// Close ends the link.
func (l *Link) Close() error { return l.ws.Close() }

// Done is closed once the link has ended; Err then says why.
func (l *Link) Done() <-chan struct{} { return l.done }

// Err is why the link ended: a *websocket.CloseError carries the relay's code (CodeExpired, CodeReplaced).
func (l *Link) Err() error {
	select {
	case <-l.done:
		return l.err
	default:
		return nil
	}
}

func (l *Link) read(h Handler) {
	defer close(l.done)
	defer l.ws.Close()
	for {
		typ, msg, err := l.ws.ReadMessage()
		if err != nil {
			l.err = err
			return
		}
		switch typ {
		case websocket.BinaryMessage:
			if len(msg) < 1 || int(msg[0]) == 0 || len(msg) < 1+int(msg[0]) {
				continue
			}
			n := int(msg[0])
			h.Frame(string(msg[1:1+n]), msg[1+n:])
		case websocket.TextMessage:
			l.notice(msg, h)
		}
	}
}

func (l *Link) ping() {
	t := time.NewTicker(pingEvery)
	defer t.Stop()
	for {
		select {
		case <-l.done:
			return
		case <-t.C:
			l.wmu.Lock()
			err := l.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(pongWait))
			l.wmu.Unlock()
			if err != nil {
				l.ws.Close()
				return
			}
		}
	}
}

// notice passes one of the relay's own messages to h.
func (l *Link) notice(raw []byte, h Handler) {
	var n struct {
		Type    string `json:"type"`
		Peers   []Peer `json:"peers"`
		Device  string `json:"device"`
		Role    string `json:"role"`
		Up      bool   `json:"up"`
		RetryMS int64  `json:"retry_ms"`
	}
	if json.Unmarshal(raw, &n) != nil {
		return
	}
	switch n.Type {
	case "peer":
		if n.Up {
			h.PeerUp(Peer{Device: n.Device, Role: n.Role})
		} else {
			h.PeerDown(n.Device)
		}
	case "gone":
		h.Lost(n.Device, 0)
	case "slow":
		h.Lost(n.Device, max(time.Duration(n.RetryMS)*time.Millisecond, time.Millisecond))
	}
}

// expired says whether err is the relay closing a link whose token expired.
func expired(err error) bool {
	var ce *websocket.CloseError
	return errors.As(err, &ce) && ce.Code == CodeExpired
}
