package phone

import (
	"errors"
	"fmt"
	"log"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// The ways to a master.
const direct, relayed = "direct", "relay"

const (
	// directWait bounds a dial of the direct door.
	directWait = 3 * time.Second
	// directHead is how long the direct door is tried alone; past it the relay is tried beside it, and the first to open is used.
	directHead = 300 * time.Millisecond
)

// errChanged ends a dial the network changed under: what it waits on may have gone with the old network. errStopped ends one nobody
// waits for any more.
var errChanged, errStopped = errors.New("the network changed"), errors.New("another dial took its place")

// errNoWay is a Connect that no address answered, on a phone with no place on the relay: the app tells this one apart from every other
// failed connect by its text (apps/phone/src/transport.ts).
var errNoWay = errors.New("not reachable on this network")

// noWay is whether a dial failed for that: a door that refused the phone did answer.
func noWay(err error) bool {
	var refused *hlclient.DoorRefused
	return errors.Is(err, hlclient.ErrNoRelay) && !errors.As(err, &refused)
}

type opened struct {
	ws  *websocket.Conn
	way string
	err error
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
	current := c.dialing == stop
	if current {
		c.dialing = nil
	}
	c.mu.Unlock()
	if err != nil { // its text names the master's address
		if current && rpc.IsUnpaired(err) {
			if kept, ok := joined.Of(id); ok && kept.Token == m.Token {
				c.removed(id)
			}
		}
		log.Printf("phone: no way to the main computer after %v", time.Since(t0).Round(time.Millisecond))
		if noWay(err) {
			return nil, errNoWay
		}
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

// dial opens the way to m, the master of the cluster id, until stop closes, starting over when changed, asked anew for each start, does.
// head is the direct door's start before the relay.
func dial(id string, m joined.Master, head time.Duration, changed func() <-chan struct{}, stop <-chan struct{}) (*websocket.Conn, string, error) {
	for {
		o := dialOnce(id, m, head, changed(), stop)
		if errors.Is(o.err, errChanged) {
			head = directHead
			continue
		}
		return o.ws, o.way, o.err
	}
}

// dialOnce is the direct door first, and the relay beside it once the door failed or head passed.
func dialOnce(id string, m joined.Master, head time.Duration, changed, stop <-chan struct{}) opened {
	ch := make(chan opened, 2)
	try := func(way string, open func() (*websocket.Conn, error)) {
		go func() {
			ws, err := open()
			ch <- opened{ws, way, err}
		}()
	}
	// The way not used is closed when it opens after all.
	left := 1
	letGo := func() {
		hlclient.LetRelayGo(id)
		for range left {
			go func() {
				if o := <-ch; o.err == nil {
					o.ws.Close()
				}
			}()
		}
	}
	try(direct, func() (*websocket.Conn, error) { return dialDirect(m) })
	askedRelay := false
	relayToo := func() {
		if !askedRelay {
			askedRelay = true
			left++
			try(relayed, func() (*websocket.Conn, error) { return hlclient.DialRelayDoor(id, "/rpc", nil) })
		}
	}
	alone := time.NewTimer(head)
	defer alone.Stop()
	var errs []error
	for left > 0 {
		select {
		case <-changed:
			letGo()
			return opened{err: errChanged}
		case <-stop:
			letGo()
			return opened{err: errStopped}
		case <-alone.C:
			relayToo()
		case o := <-ch:
			left--
			if o.err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", o.way, o.err))
				relayToo()
				continue
			}
			if o.way == direct {
				letGo()
			} else if left > 0 { // the direct door still being tried: askDirect finds it when it answers
				go func() {
					if late := <-ch; late.err == nil {
						late.ws.Close()
					}
				}()
			}
			return o
		}
	}
	hlclient.LetRelayGo(id) // its session may be one the master no longer holds
	return opened{err: errors.Join(errs...)}
}

func dialDirect(m joined.Master) (*websocket.Conn, error) {
	if len(m.Addrs) == 0 {
		return nil, errors.New("the cluster was joined over the relay alone")
	}
	return hlclient.DialAnyWithin(directWait, m.Addrs, m.Fingerprint, m.Signer, "/rpc", nil)
}
