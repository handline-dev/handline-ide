package daemon

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/scheduler/procload"
)

// portDial bounds the dial of an agent's server; portRelisten how long a miss waits for a fresh read of the sockets.
const (
	portDial     = 5 * time.Second
	portRelisten = 2 * procload.Every
)

// servePort is the door's /port?node=<id>&port=<n>: one WebSocket of binary frames carrying one TCP connection to a server an agent of
// this home listens on, for a live paired device. Every refusal is an HTTP status and a one-line reason before the upgrade.
func (n *netDoors) servePort(l *networkListener, up *websocket.Upgrader, w http.ResponseWriter, r *http.Request) {
	if !sameOrigin(r) {
		http.Error(w, "refused: a page of another origin", http.StatusForbidden)
		return
	}
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || token == "" || n.d.dev == nil || !n.d.dev.Know(token) {
		http.Error(w, "refused: no live paired device's token in Authorization: Bearer", http.StatusUnauthorized)
		return
	}
	q := r.URL.Query()
	port, err := strconv.Atoi(q.Get("port"))
	if err != nil || port < 1 || port > 65535 {
		http.Error(w, "refused: port must be a number from 1 to 65535", http.StatusBadRequest)
		return
	}
	if node := q.Get("node"); node == "" || node != n.d.nodes.Self {
		http.Error(w, fmt.Sprintf("refused: machine %q is not the master's; a server on another machine opens once the runner relay lands", node),
			http.StatusNotImplemented)
		return
	}
	target, shadowed, ok := n.d.agentServer(port)
	if !ok {
		http.Error(w, fmt.Sprintf("refused: no agent's server listens on port %d", port), http.StatusNotFound)
		return
	}
	if shadowed {
		http.Error(w, fmt.Sprintf("refused: another program also listens on port %d here and would answer instead", port), http.StatusConflict)
		return
	}
	tcp, err := (&net.Dialer{Timeout: portDial}).DialContext(r.Context(), "tcp", target)
	if err != nil {
		http.Error(w, fmt.Sprintf("nothing answers at port %d: %v", port, err), http.StatusBadGateway)
		return
	}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		tcp.Close()
		return
	}
	var once sync.Once
	closeBoth := func() {
		once.Do(func() {
			_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""), time.Now().Add(time.Second))
			ws.Close()
			tcp.Close()
		})
	}
	defer closeBoth()
	c := ws.UnderlyingConn()
	if !n.d.trackWS(c) {
		return
	}
	defer n.d.untrack(c)
	if !l.hold(c) {
		return
	}
	defer l.drop(c)
	release, ok := n.d.dev.Port(token, closeBoth) // revoked since the check: closed at once
	if !ok {
		return
	}
	defer release()
	splice(ws, tcp, closeBoth)
}

// agentServer is the address to dial for the server an agent of this home listens on at port; on a miss the sockets are read again,
// so a server started since the last read opens. shadowed is whether another process listens on port at that address or at the agent's
// own, so the dial could reach it; one listening more generally is not: the agent's more specific socket answers. A program that
// begins listening after the last read is not seen.
func (d *Daemon) agentServer(port int) (target string, shadowed, ok bool) {
	if d.load == nil {
		return "", false, false
	}
	agent, s, ok := d.load.ServerOn(port)
	if !ok && d.load.Relisten(portRelisten) {
		agent, s, ok = d.load.ServerOn(port)
	}
	if !ok {
		return "", false, false
	}
	host := s.Addr
	switch host {
	case "0.0.0.0":
		host = "127.0.0.1"
	case "::":
		host = "::1"
	}
	for _, l := range d.load.Others(agent, port) {
		if l.Addr == host || l.Addr == s.Addr {
			shadowed = true
			break
		}
	}
	return net.JoinHostPort(host, strconv.Itoa(port)), shadowed, true
}

// splice copies bytes both ways until either end closes, then closes both. Each copy waits for its write, so a slow viewer slows the
// server instead of filling memory.
func splice(ws *websocket.Conn, tcp net.Conn, closeBoth func()) {
	go func() {
		defer closeBoth()
		buf := make([]byte, 32<<10)
		for {
			k, err := tcp.Read(buf)
			if k > 0 && ws.WriteMessage(websocket.BinaryMessage, buf[:k]) != nil {
				return
			}
			if err != nil {
				return
			}
		}
	}()
	defer closeBoth()
	for {
		kind, rd, err := ws.NextReader()
		if err != nil || kind != websocket.BinaryMessage {
			return
		}
		if _, err := io.Copy(tcp, rd); err != nil {
			return
		}
	}
}
