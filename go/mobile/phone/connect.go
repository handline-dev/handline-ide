package phone

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
)

const (
	// pingEvery is how often a connection pings the master; one that hears nothing for deadAfter is taken as gone.
	pingEvery = 5 * time.Second
	deadAfter = 12 * time.Second
	// changeWait is how long the master has to answer after the network changed.
	changeWait = 2 * time.Second
	// askDirectEvery is how often a connection over the relay asks whether the direct door answers again, beside at each network change.
	askDirectEvery = 15 * time.Second
	writeWait      = 10 * time.Second
	// leaveWait bounds telling a master that this phone left.
	leaveWait = 8 * time.Second
)

// link is one connection to the master of cluster.
type link struct {
	cluster, way, token string
	ws                  *websocket.Conn
	wmu                 sync.Mutex
	heard               atomic.Int64  // counts what came from the master, pongs too
	ask                 chan struct{} // the network changed: a relayed link asks the direct door now
	over                chan struct{} // closed once the connection ended
	hello               atomic.Pointer[string]
	ready               atomic.Bool // the master answered its hello
}

// Connect opens a connection to the master of the cluster id and answers its id and way; what the master says goes to the Receiver. It is
// refused when id is not the picked cluster, so one no longer shown reaches no other's master. A Connect still dialling ends: the app
// gave up on it.
func (c *Client) Connect(id string) (*Connection, error) {
	now, err := c.picked()
	if err != nil {
		return nil, errors.New("the Keychain cannot be read")
	}
	if now != id {
		return nil, errors.New("another cluster is shown")
	}
	m, ok := joined.Of(id)
	if !ok {
		return nil, errors.New("the cluster's entries cannot be read")
	}
	stop := make(chan struct{})
	c.mu.Lock()
	if c.dialing != nil {
		close(c.dialing)
	}
	c.dialing = stop
	head := directHead
	if c.back == id {
		head = directWait
	}
	c.back = ""
	c.mu.Unlock()
	t0 := time.Now()
	ws, way, err := dial(id, m, head, c.change, stop)
	c.mu.Lock()
	if c.dialing == stop {
		c.dialing = nil
	}
	c.mu.Unlock()
	if err != nil { // its text names the master's address
		log.Printf("phone: no way to the main computer after %v", time.Since(t0).Round(time.Millisecond))
		return nil, errors.New("the computer does not answer")
	}
	log.Printf("phone: to the main computer by %s in %v", way, time.Since(t0).Round(time.Millisecond))
	l := &link{cluster: id, way: way, token: m.Token, ws: ws, ask: make(chan struct{}, 1), over: make(chan struct{})}
	c.mu.Lock()
	c.next++
	conn := c.next
	c.links[conn] = l
	c.mu.Unlock()
	go c.read(conn, l)
	go l.ping()
	if way == relayed {
		go c.askDirect(l, m)
	}
	if now, err := c.picked(); err != nil || now != id { // another was picked during the dial
		l.end()
	}
	return &Connection{Number: conn, Way: way}, nil
}

// Send writes one message on conn; a hello gets the device token here.
func (c *Client) Send(conn int64, data string) error {
	c.mu.Lock()
	l := c.links[conn]
	c.mu.Unlock()
	if l == nil {
		return errors.New("closed")
	}
	if l.send(l.withToken([]byte(data))) != nil {
		return errors.New("the connection ended")
	}
	return nil
}

// Close ends conn.
func (c *Client) Close(conn int64) {
	c.mu.Lock()
	l := c.links[conn]
	c.mu.Unlock()
	if l != nil {
		l.end()
	}
}

// end closes l without waiting: over the relay the close is a message, which a dead network can hold up for long.
func (l *link) end() {
	if l.way == relayed {
		go l.ws.Close()
		return
	}
	l.ws.Close()
}

// closeLinks ends the links which says, and their clusters' links to the relay.
func (c *Client) closeLinks(which func(*link) bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, l := range c.links {
		if which(l) {
			l.end()
			hlclient.LetRelayGo(l.cluster)
		}
	}
}

func (c *Client) change() <-chan struct{} {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.changed
}

// NetworkChanged is called when the phone's way to the network changed, or the app came back: a dial under way starts over, each
// connection has changeWait to show it still carries, and one over the relay asks for the direct door.
func (c *Client) NetworkChanged() {
	c.mu.Lock()
	defer c.mu.Unlock()
	close(c.changed)
	c.changed = make(chan struct{})
	for _, l := range c.links {
		go l.check()
		select {
		case l.ask <- struct{}{}:
		default:
		}
	}
}

// check ends l when the master answers nothing within changeWait.
func (l *link) check() {
	before := l.heard.Load()
	_ = l.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(changeWait))
	select {
	case <-l.over:
	case <-time.After(changeWait):
		if l.heard.Load() == before {
			if l.way == relayed {
				hlclient.LetRelayGo(l.cluster)
			}
			l.end()
		}
	}
}

func (l *link) send(b []byte) error {
	l.wmu.Lock()
	defer l.wmu.Unlock()
	_ = l.ws.SetWriteDeadline(time.Now().Add(writeWait))
	return l.ws.WriteMessage(websocket.TextMessage, b)
}

func (l *link) ping() {
	t := time.NewTicker(pingEvery)
	defer t.Stop()
	for {
		select {
		case <-l.over:
			return
		case <-t.C:
			_ = l.ws.WriteControl(websocket.PingMessage, nil, time.Now().Add(pingEvery))
		}
	}
}

// askDirect ends a connection over the relay once the direct door answers, so the app connects again, directly.
func (c *Client) askDirect(l *link, m joined.Master) {
	if m.Addr == "" {
		return
	}
	for {
		select {
		case <-l.over:
			return
		case <-l.ask:
		case <-time.After(askDirectEvery):
		}
		if ws, err := dialDirect(m); err == nil {
			ws.Close()
			log.Print("phone: the direct door answers again, so the relay is left")
			c.mu.Lock()
			c.back = l.cluster
			c.mu.Unlock()
			l.end()
			return
		}
	}
}

func (c *Client) read(conn int64, l *link) {
	heard := func() {
		l.heard.Add(1)
		_ = l.ws.SetReadDeadline(time.Now().Add(deadAfter))
	}
	heard()
	l.ws.SetPongHandler(func(string) error { heard(); return nil })
	var err error
	for err == nil {
		var r io.Reader
		if _, r, err = l.ws.NextReader(); err != nil {
			break
		}
		var b []byte
		if b, err = io.ReadAll(hearing{r, heard}); err == nil && !c.own(l, b) {
			c.recv.Message(conn, string(b))
		}
		if err == nil && refused(b) {
			c.removed(l.cluster)
		}
	}
	why := "the connection ended"
	if ne := net.Error(nil); errors.As(err, &ne) && ne.Timeout() {
		why = "the computer stopped answering"
	}
	log.Printf("phone: the connection by %s: %s", l.way, why)
	c.mu.Lock()
	delete(c.links, conn)
	c.mu.Unlock()
	close(l.over)
	l.end()
	c.recv.Closed(conn, why)
}

// hearing is r, telling each part that came: a long message on a slow network is heard before it is whole.
type hearing struct {
	r     io.Reader
	heard func()
}

func (h hearing) Read(p []byte) (int, error) {
	n, err := h.r.Read(p)
	if n > 0 {
		h.heard()
	}
	return n, err
}

// withToken is b with the device token when it is a hello, whose id l keeps.
func (l *link) withToken(b []byte) []byte {
	if l.hello.Load() != nil {
		return b
	}
	var msg, params map[string]json.RawMessage
	if json.Unmarshal(b, &msg) != nil || string(msg["method"]) != `"hello"` {
		return b
	}
	if json.Unmarshal(msg["params"], &params) != nil || params == nil {
		params = map[string]json.RawMessage{}
	}
	params["token"], _ = json.Marshal(l.token)
	msg["params"], _ = json.Marshal(params)
	out, err := json.Marshal(msg)
	if err != nil {
		return b
	}
	id := string(msg["id"])
	l.hello.Store(&id)
	return out
}

// relayID is the id of Go's own device.relay call on a link, whose answer does not go to JavaScript.
const relayID = "phone:relay"

type reply struct {
	ID     json.RawMessage `json:"id"`
	Result struct {
		Capabilities struct {
			Cluster struct {
				Name string `json:"name"`
			} `json:"cluster"`
		} `json:"capabilities"`
		Relay map[string]any `json:"relay"`
	} `json:"result"`
	Error *struct {
		Data struct {
			Gate string `json:"gate"`
		} `json:"data"`
	} `json:"error"`
}

// own reads what Go itself waits for in a message of the master, and is whether the message was for Go alone. After hello it keeps the
// cluster's name, asks for the phone's place on the relay and gives the push address.
func (c *Client) own(l *link, b []byte) bool {
	if bytes.Contains(b, []byte(relayID)) {
		var r reply
		if json.Unmarshal(b, &r) == nil && string(r.ID) == `"`+relayID+`"` {
			c.keepPlace(l, r.Result.Relay)
			return true
		}
	}
	if bytes.Contains(b, []byte(pushID)) {
		var r reply
		if json.Unmarshal(b, &r) == nil && string(r.ID) == `"`+pushID+`"` {
			return true
		}
	}
	if id := l.hello.Load(); id != nil && *id != "" {
		var r reply
		if json.Unmarshal(b, &r) == nil && string(r.ID) == *id {
			none := ""
			l.hello.Store(&none)
			if r.Error == nil {
				c.named(l.cluster, r.Result.Capabilities.Cluster.Name)
				_, has := accountsrv.Load(l.cluster)
				l.askPlace(!has)
				l.ready.Store(true)
				l.givePush(c.pushParams())
			}
		}
	}
	return false
}

// refused is whether b is the master's refusal of a device it does not know.
func refused(b []byte) bool {
	var r reply
	return bytes.Contains(b, []byte(`"unpaired"`)) && json.Unmarshal(b, &r) == nil && r.Error != nil && r.Error.Data.Gate == "unpaired"
}

// askPlace asks the master for this phone's place on the relay, with a new key there when renew.
func (l *link) askPlace(renew bool) {
	pub, err := hlclient.EncPub(l.cluster)
	if err != nil {
		log.Print("phone: the phone's own key cannot be read")
		return
	}
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": relayID, "method": "device.relay", "params": map[string]any{
		"enc_pub": pub, "renew": renew, "request_id": fmt.Sprintf("relay-%d", time.Now().UnixNano())}})
	if err == nil {
		_ = l.send(b) // an ended connection asks again on the next
	}
}

// keepPlace keeps the place on the relay the master answered; nil while the master is not signed in.
func (c *Client) keepPlace(l *link, place map[string]any) {
	if place == nil {
		return
	}
	c.entryMu.Lock()
	defer c.entryMu.Unlock()
	device, _ := place["device"].(string)
	key, _ := place["key"].(string)
	if kept, has := accountsrv.Load(l.cluster); has && key == "" && device != "" && device != kept.Device {
		l.askPlace(true) // the key this phone keeps is not this device's
		return
	}
	if _, ok := joined.Of(l.cluster); !ok { // left meanwhile
		return
	}
	if hlclient.KeepRelay(l.cluster, place) != nil {
		log.Print("phone: the place on the relay was not kept")
	}
}

// tellLeft has m, the master of the cluster id, drop this phone's device, or the phone's person when invited, within leaveWait; false
// when it was not reached.
func (c *Client) tellLeft(id string, m joined.Master, invited bool) bool {
	told, stop := make(chan bool, 1), make(chan struct{})
	defer close(stop)
	go func() {
		for range 2 {
			ws, _, err := dial(id, m, directHead, c.change, stop)
			if err != nil {
				told <- false
				return
			}
			ok, ended := revokeSelf(ws, id, m, invited)
			ws.Close()
			if !ended {
				told <- ok
				return
			}
		}
		told <- false
	}()
	select {
	case ok := <-told:
		return ok
	case <-time.After(leaveWait):
		return false
	}
}

// revokeSelf asks over ws that this phone's device be dropped, with its person when invited, and is whether it is. ended says the
// connection ended with no answer, as it does when the master drops the device first and when the network goes: the next hello tells
// the two apart.
func revokeSelf(ws *websocket.Conn, id string, m joined.Master, invited bool) (ok, ended bool) {
	_ = ws.SetWriteDeadline(time.Now().Add(leaveWait))
	_ = ws.SetReadDeadline(time.Now().Add(leaveWait))
	leave := map[string]any{"method": "device.revoke", "params": map[string]any{"device": m.Device, "request_id": "leave-" + id}}
	if invited {
		leave = map[string]any{"method": "person.leave", "params": map[string]any{"request_id": "leave-person-" + id}}
	}
	for i, call := range []map[string]any{
		{"method": "hello", "params": map[string]any{"client": "phone", "protocol": 1, "token": m.Token}},
		leave,
	} {
		call["jsonrpc"], call["id"] = "2.0", i+1
		if ws.WriteJSON(call) != nil {
			return false, true
		}
		var r reply
		for string(r.ID) != strconv.Itoa(i+1) {
			r = reply{}
			if ws.ReadJSON(&r) != nil {
				return false, true
			}
		}
		if r.Error != nil {
			return r.Error.Data.Gate == "unpaired", false
		}
	}
	return true, false
}
