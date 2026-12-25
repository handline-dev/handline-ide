package daemon

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/portpipe"
	"github.com/handline/handline/go/internal/traffic"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/taskboard/requestref"
)

// servePort is the door's /port?node=<id>&port=<n>: one WebSocket of binary frames carrying one TCP connection to a server an agent
// listens on, for a live paired device: one of this home's on the master's own machine, else through that runner (relayPort). An
// owner's device opens any agent's; another person's only a server of an agent whose session is theirs (seesServer). A runner dials
// /port?back=<id> to carry its end. Every refusal is an HTTP status and a one-line reason before the upgrade.
func (n *netDoors) servePort(l *networkListener, up *websocket.Upgrader, w http.ResponseWriter, r *http.Request) {
	token, ok := n.deviceToken(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	if q.Has("back") {
		n.backPort(l, up, w, r, token, q.Get("back"))
		return
	}
	port, err := strconv.Atoi(q.Get("port"))
	if err != nil || port < 1 || port > 65535 {
		http.Error(w, "refused: port must be a number from 1 to 65535", http.StatusBadRequest)
		return
	}
	viewer, ok := n.d.portViewer(token)
	if !ok {
		http.Error(w, "refused: no live paired device's token in Authorization: Bearer", http.StatusUnauthorized)
		return
	}
	if node := q.Get("node"); node != n.d.nodes.Self {
		n.relayPort(l, up, w, r, token, viewer, node, port)
		return
	}
	agent, target, shadowed, ok := portpipe.Find(n.d.load, port)
	if !ok {
		http.Error(w, fmt.Sprintf("refused: no agent's server listens on port %d", port), http.StatusNotFound)
		return
	}
	if viewer != "" && !n.d.seesServer(viewer, agent) {
		http.Error(w, fmt.Sprintf(othersServer, port), http.StatusForbidden)
		return
	}
	if shadowed {
		http.Error(w, fmt.Sprintf("refused: another program also listens on port %d here and would answer instead", port), http.StatusConflict)
		return
	}
	tcp, err := (&net.Dialer{Timeout: portpipe.DialWait}).DialContext(r.Context(), "tcp", target)
	if err != nil {
		http.Error(w, fmt.Sprintf("nothing answers at port %d: %v", port, err), http.StatusBadGateway)
		return
	}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		tcp.Close()
		return
	}
	closeBoth := portpipe.Closer(ws, tcp)
	defer closeBoth()
	if leave, ok := n.holdPort(l, r.Context(), ws, token, closeBoth); ok {
		defer leave()
		portpipe.Splice(ws, tcp, closeBoth, n.d.traffic.Pipe(n.d.portDevice(token)))
	}
}

// othersServer refuses a person the server of an agent whose session is not theirs.
const othersServer = "refused: the server on port %d is an agent's whose session is another person's"

// portViewer is the person token's device is, "" for an owner, whom nothing here limits (a device with no person is the first
// owner's); false when the token is no device's.
func (d *Daemon) portViewer(token string) (person string, ok bool) {
	dev, ok := d.dev.ByToken(token)
	if !ok || dev.Person == "" || d.dev.Owner(dev.Person) {
		return "", ok
	}
	return dev.Person, true
}

// seesServer is whether person may open a server of agent: only of an agent whose session is theirs (requestref.SessionRefusal), as
// its terminal is. An agent the board does not have is nobody's.
func (d *Daemon) seesServer(person, agent string) bool {
	key, err := paths.AgentKeyIn(d.db, agent)
	return err == nil && key != "" && requestref.SessionRefusal(d.db, person, key) == nil
}

// deviceToken is the live paired device's token a door request carries in Authorization: Bearer; false once it is refused.
func (n *netDoors) deviceToken(w http.ResponseWriter, r *http.Request) (string, bool) {
	if !n.pageOrigin(r) {
		http.Error(w, "refused: a page of another origin", http.StatusForbidden)
		return "", false
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	known := false
	if ok && token != "" && n.d.dev != nil {
		var err error
		if known, err = n.d.dev.Know(token); err != nil {
			http.Error(w, "the daemon could not read its devices; try again", http.StatusServiceUnavailable)
			return "", false
		}
	}
	if !known {
		http.Error(w, "refused: no live paired device's token in Authorization: Bearer", http.StatusUnauthorized)
		return "", false
	}
	return token, true
}

// holdPort counts ws among the door's connections and binds it to token's device, whose revocation then calls closeBoth; leave undoes
// it. false when the daemon is closing or the device was revoked since the check, ws then closed with a normal close frame first:
// untrack closes the bare connection, which would cut that frame off.
func (n *netDoors) holdPort(l *networkListener, ctx context.Context, ws *websocket.Conn, token string, closeBoth func()) (leave func(), ok bool) {
	stop := func() bool { return false }
	if grant, ok := ctx.Value(relayPagesKey{}).(context.Context); ok {
		if grant.Err() != nil {
			closeBoth()
			return nil, false
		}
		stop = context.AfterFunc(grant, closeBoth)
	}
	release, ok := n.bindPort(l, ws, token, closeBoth)
	if !ok {
		stop()
		return nil, false
	}
	return func() {
		stop()
		release()
	}, true
}

func (n *netDoors) bindPort(l *networkListener, ws *websocket.Conn, token string, closeBoth func()) (func(), bool) {
	c := ws.UnderlyingConn()
	if !n.d.trackWS(c) {
		return nil, false
	}
	if !l.hold(c) {
		closeBoth()
		n.d.untrack(c)
		return nil, false
	}
	release, ok := n.d.dev.Port(token, closeBoth)
	if !ok {
		closeBoth()
		l.drop(c)
		n.d.untrack(c)
		return nil, false
	}
	return func() {
		release()
		l.drop(c)
		n.d.untrack(c)
	}, true
}

// deviceKind is the devices.kind of a paired device, "" when it is not one or cannot be read.
func (d *Daemon) deviceKind(id string) string {
	devs, _ := d.dev.Devices()
	for _, dev := range devs {
		if dev.ID == id {
			return dev.Kind
		}
	}
	return ""
}

// portDevice is the kind of device token's /port connection counts as.
func (d *Daemon) portDevice(token string) string {
	dev, _ := d.dev.ByToken(token)
	return traffic.DeviceKind(dev.Kind)
}
