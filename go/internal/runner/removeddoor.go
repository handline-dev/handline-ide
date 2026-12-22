package runner

import (
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/protocol/rpc"
)

const removedHelloWait = 5 * time.Second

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
	// Every origin receives the same refusal, with no access to the cluster.
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	mux := http.NewServeMux()
	mux.HandleFunc("/rpc", func(w http.ResponseWriter, req *http.Request) {
		ws, err := upgrader.Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		rpc.RefuseUnpaired(rpc.NewWSTransport(ws), removedHelloWait)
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
