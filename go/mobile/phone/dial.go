package phone

import (
	"errors"
	"fmt"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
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

type opened struct {
	ws  *websocket.Conn
	way string
	err error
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
	if m.Addr == "" {
		return nil, errors.New("the cluster was joined over the relay alone")
	}
	return hlclient.DialDoorWithin(directWait, m.Addr, m.Fingerprint, "/rpc", nil)
}
