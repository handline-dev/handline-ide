package runner

import (
	"errors"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

const removedHelloWait = 5 * time.Second

type doorRemoval struct {
	token   string
	refusal *rpc.Error
	expires time.Time
}

func removalFacts(err error) (by string, at int64) {
	var refused *rpc.Error
	if errors.As(err, &refused) && refused.Data["removed"] == true {
		if at, ok := rpc.AsInt(refused.Data["at"]); ok && at > 0 {
			by, _ := refused.Data["by"].(string)
			return by, at
		}
	}
	return "", 0
}

func removalForDoor(token string, err error) *doorRemoval {
	by, at := removalFacts(err)
	if at == 0 || token == "" {
		return nil
	}
	refusal := rpc.UnpairedError()
	refusal.Data["removed"], refusal.Data["by"], refusal.Data["at"] = true, by, at
	return &doorRemoval{token: token, refusal: refusal, expires: time.Unix(at, 0).Add(devices.RemovalRetention)}
}

// refuseRemovedDoor serves the same hello refusal as the master once this
// runner has no link. The listener itself is still the app's loopback door.
func (r *Runner) refuseRemovedDoor(conn net.Conn) {
	door := &removedDoorConn{Conn: conn, done: make(chan struct{})}
	go func() {
		select {
		case <-door.done:
		case <-r.stop:
			_ = door.Close()
		}
	}()
	// Every origin is refused. Only the refused pairing token can read the removal facts.
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, req *http.Request) {
		ws, err := upgrader.Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		r.mu.Lock()
		removal := r.removal
		r.mu.Unlock()
		if removal == nil {
			rpc.RefuseUnpaired(rpc.NewWSTransport(ws), removedHelloWait, "", time.Time{}, nil)
			return
		}
		rpc.RefuseUnpaired(rpc.NewWSTransport(ws), removedHelloWait, removal.token, removal.expires, removal.refusal)
	})
	server := &http.Server{Handler: mux, ReadHeaderTimeout: removedHelloWait}
	server.SetKeepAlivesEnabled(false)
	_ = server.Serve(door)
}

// removedDoorConn lets the standard HTTP server handle the socket the relay
// door already accepted. The response or shutdown closes it.
type removedDoorConn struct {
	net.Conn
	accepted bool
	done     chan struct{}
	closed   sync.Once
}

func (c *removedDoorConn) Accept() (net.Conn, error) {
	if !c.accepted {
		c.accepted = true
		return c, nil
	}
	<-c.done
	return nil, net.ErrClosed
}

func (c *removedDoorConn) Close() error {
	c.closed.Do(func() { close(c.done) })
	return c.Conn.Close()
}

func (c *removedDoorConn) Addr() net.Addr { return c.LocalAddr() }
