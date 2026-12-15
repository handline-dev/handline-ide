// Package phone is the iPhone app's Go part (a trial): it joins the phone to a cluster as an ios device and carries the app's
// JSON-RPC messages to the master, at its direct door (pinned to the certificate the pairing link named) and, when that does not
// answer, over the relay. JavaScript never holds the device token: the native side keeps it in the Keychain and passes it to Connect,
// which writes it into the app's hello.
package phone

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
)

// directWait bounds a dial of the direct door.
const directWait = 1500 * time.Millisecond

// askDirectEvery is how often a connection over the relay asks whether the direct door answers again.
const askDirectEvery = 5 * time.Second

// pingEvery is how often a connection pings the master; one that hears nothing for deadAfter is taken as gone (the network went
// away under it without a close) and ended, so the app connects again.
const (
	pingEvery = 5 * time.Second
	deadAfter = 12 * time.Second
)

// directDown is the trial's stand-in for Wi-Fi going off, which a simulator cannot do: the direct door neither dials nor carries
// anything, and nothing is closed, as when the network goes away.
var directDown atomic.Bool

// SetDirectDown turns that stand-in on or off.
func SetDirectDown(down bool) { directDown.Store(down) }

// A start with DIRECT_DOWN=1 begins with the door down, to measure a cold start over the relay.
func init() { directDown.Store(os.Getenv("DIRECT_DOWN") == "1") }

// inKeychain is what the protected store keeps in place of the token, which the native side keeps.
const inKeychain = "keychain"

// Receiver is the native side, told each message and the end of each connection.
type Receiver interface {
	Message(conn int64, data string)
	Closed(conn int64, why string)
}

type link struct {
	ws    *websocket.Conn
	way   string
	token string
	wmu   sync.Mutex
}

var (
	mu    sync.Mutex
	next  int64
	links = map[int64]*link{}
	logf  = func(format string, a ...any) { fmt.Fprintf(os.Stderr, "phone: "+format+"\n", a...) }
)

// Join pairs this phone with the master a pairing link names, keeping under h all but the device token, which it answers.
func Join(h, link, name string) (string, error) {
	if err := os.MkdirAll(h, 0o700); err != nil {
		return "", err
	}
	m, err := hlclient.Join(h, link, name, "ios", "", "")
	if err != nil {
		return "", err
	}
	token := m.Token
	m.Token = inKeychain
	if err := joined.Keep(h, m); err != nil {
		return "", err
	}
	return token, nil
}

// Joined is whether h holds a join.
func Joined(h string) bool {
	_, ok := joined.Of(h)
	return ok
}

// Connect opens a connection to the master, direct first and the relay last, and answers its id and the way it went
// ("3 direct"); every message from the master goes to r.
func Connect(h, token string, r Receiver) (string, error) {
	m, ok := joined.Of(h)
	if !ok {
		return "", errors.New("not joined")
	}
	t0 := time.Now()
	ws, way, err := dial(h, m)
	if err != nil {
		logf("no way to the master: %v", err)
		return "", err
	}
	logf("to the master %s in %v", way, time.Since(t0).Round(time.Millisecond))
	l := &link{ws: ws, way: way, token: token}
	mu.Lock()
	next++
	id := next
	links[id] = l
	mu.Unlock()
	go read(id, l, r)
	go ping(l)
	if way == "relay" {
		go askDirect(id, l, m)
	}
	return fmt.Sprintf("%d %s", id, way), nil
}

// Send writes one message on conn; a hello gets the device token.
func Send(conn int64, data string) error {
	mu.Lock()
	l := links[conn]
	mu.Unlock()
	if l == nil {
		return errors.New("closed")
	}
	if l.way == "direct" && directDown.Load() {
		return nil // lost on the way, as on a network that went away
	}
	l.wmu.Lock()
	defer l.wmu.Unlock()
	_ = l.ws.SetWriteDeadline(time.Now().Add(10 * time.Second))
	return l.ws.WriteMessage(websocket.TextMessage, withToken([]byte(data), l.token))
}

// Close ends conn.
func Close(conn int64) {
	mu.Lock()
	l := links[conn]
	mu.Unlock()
	if l != nil {
		l.ws.Close()
	}
}

// Ways is how the open connections go now: "direct:1 relay:0".
func Ways() string {
	mu.Lock()
	defer mu.Unlock()
	n := map[string]int{}
	for _, l := range links {
		n[l.way]++
	}
	return fmt.Sprintf("direct:%d relay:%d", n["direct"], n["relay"])
}

func read(id int64, l *link, r Receiver) {
	var why string
	heard := func() { _ = l.ws.SetReadDeadline(time.Now().Add(deadAfter)) }
	heard()
	l.ws.SetPongHandler(func(string) error {
		if l.way != "direct" || !directDown.Load() {
			heard()
		}
		return nil
	})
	for {
		_, b, err := l.ws.ReadMessage()
		if err != nil {
			why = err.Error()
			break
		}
		if l.way == "direct" && directDown.Load() {
			continue
		}
		heard()
		r.Message(id, string(b))
	}
	logf("connection %d (%s) ended: %s", id, l.way, why)
	mu.Lock()
	delete(links, id)
	mu.Unlock()
	l.ws.Close()
	r.Closed(id, why)
}

func ping(l *link) {
	t := time.NewTicker(pingEvery)
	defer t.Stop()
	for range t.C {
		l.wmu.Lock()
		err := l.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(pingEvery))
		l.wmu.Unlock()
		if err != nil {
			return
		}
	}
}

// directHead is how long the direct door is tried alone; past it the relay is tried beside it, and the first to open is used.
const directHead = 300 * time.Millisecond

// dial is the direct door first, the relay once the direct door has not opened within directHead.
func dial(h string, m joined.Master) (*websocket.Conn, string, error) {
	type got struct {
		ws  *websocket.Conn
		way string
		err error
	}
	ch := make(chan got, 2)
	go func() {
		ws, err := dialDirect(m.Addr, m.Fingerprint)
		ch <- got{ws, "direct", err}
	}()
	relay := func() {
		ws, err := hlclient.DialRelayDoor(h, "/rpc", nil)
		ch <- got{ws, "relay", err}
	}
	head := time.NewTimer(directHead)
	defer head.Stop()
	asked, left := false, 1
	var errs []error
	for left > 0 {
		select {
		case <-head.C:
			if !asked {
				asked = true
				left++
				go relay()
			}
		case g := <-ch:
			left--
			if g.err == nil {
				if left > 0 { // the slower one is closed when it opens
					go func() {
						if o := <-ch; o.err == nil {
							o.ws.Close()
						}
					}()
				}
				return g.ws, g.way, nil
			}
			errs = append(errs, fmt.Errorf("%s: %w", g.way, g.err))
			if !asked {
				asked = true
				left++
				go relay()
			}
		}
	}
	return nil, "", errors.Join(errs...)
}

// dialDirect is hlclient.DialDoor with a bound on the TCP connect, so a door gone off the network costs directWait, not minutes.
func dialDirect(addr, fp string) (*websocket.Conn, error) {
	if directDown.Load() {
		time.Sleep(directWait)
		return nil, errors.New("the direct door does not answer (trial: down)")
	}
	d := websocket.Dialer{HandshakeTimeout: 5 * time.Second, NetDialContext: (&net.Dialer{Timeout: directWait}).DialContext}
	scheme := "ws"
	if fp != "" {
		scheme = "wss"
		d.TLSClientConfig = &tls.Config{InsecureSkipVerify: true, VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("no certificate")
			}
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			if hex.EncodeToString(sum[:]) != fp {
				return errors.New("not the pinned certificate")
			}
			return nil
		}}
	}
	ws, resp, err := d.Dial(scheme+"://"+addr+"/rpc", nil)
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	return ws, err
}

// askDirect ends a connection over the relay once the direct door answers, so the app connects again, directly.
func askDirect(id int64, l *link, m joined.Master) {
	for {
		time.Sleep(askDirectEvery)
		mu.Lock()
		open := links[id] == l
		mu.Unlock()
		if !open {
			return
		}
		ws, err := dialDirect(m.Addr, m.Fingerprint)
		if err != nil {
			continue
		}
		ws.Close()
		logf("the direct door answers again: connection %d leaves the relay", id)
		l.ws.Close()
		return
	}
}

func withToken(b []byte, token string) []byte {
	var msg map[string]any
	if json.Unmarshal(b, &msg) != nil || msg["method"] != "hello" {
		return b
	}
	p, _ := msg["params"].(map[string]any)
	if p == nil {
		p = map[string]any{}
	}
	p["token"] = token
	msg["params"] = p
	out, err := json.Marshal(msg)
	if err != nil {
		return b
	}
	return out
}
