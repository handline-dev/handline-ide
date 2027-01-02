package runner

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/portpipe"
	"github.com/handline/handline/go/protocol/rpc"
)

// portOpen is runner.port.open {id, port, machine}: the master's /port asks for port on this machine, by the name it knows it by. Only a server one of this home's agents
// listens on opens; it is dialled before the answer, and then the master's door is dialled back at /port?back=<id> with this machine's
// device token, which carries the connection until either end closes or the runner stops.
func (r *Runner) portOpen(p map[string]any, dial func(string, http.Header) (*websocket.Conn, error)) (any, error) {
	id, _ := p["id"].(string)
	port, ok := rpc.AsInt(p["port"])
	if id == "" || !ok || port < 1 || port > 65535 {
		return nil, rpc.BadRequestError("id is a string and port a number from 1 to 65535", "port", rpc.InvalidParams)
	}
	machine, _ := p["machine"].(string)
	if machine == "" {
		return nil, rpc.BadRequestError("machine is the runner's own name as the main computer knows it", "machine", rpc.InvalidParams)
	}
	_, target, shadowed, ok := portpipe.Find(r.procs, int(port))
	if !ok {
		return nil, rpc.NotFoundError(fmt.Sprintf("no agent's server listens on port %d on %s", port, machine))
	}
	if shadowed {
		return nil, rpc.Refused(fmt.Sprintf("another program also listens on port %d there and would answer instead", port), "shadowed", "")
	}
	tcp, err := (&net.Dialer{Timeout: portpipe.DialWait}).DialContext(context.Background(), "tcp", target)
	if err != nil {
		return nil, fmt.Errorf("nothing answers at port %d: %w", port, err)
	}
	r.returnPort(id, int(port), tcp, dial)
	return map[string]any{"accepted": true}, nil
}

func (r *Runner) returnPort(id string, port int, tcp net.Conn, dial func(string, http.Header) (*websocket.Conn, error)) {
	m := r.master()
	go func() {
		ws, err := dial("/port?back="+url.QueryEscape(id), http.Header{"Authorization": {"Bearer " + m.Token}})
		if err != nil {
			tcp.Close()
			r.cfg.Log("runner: port %d: the back-dial failed: %v", port, err)
			return
		}
		closeBoth := portpipe.Closer(ws, tcp)
		done := make(chan struct{})
		defer close(done)
		go func() {
			select {
			case <-r.stop:
				closeBoth()
			case <-done:
			}
		}()
		portpipe.Splice(ws, tcp, closeBoth, portpipe.Meter{})
	}()
}
