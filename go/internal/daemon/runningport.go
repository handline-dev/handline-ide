package daemon

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/internal/portpipe"
	"github.com/handline/handline/go/internal/traffic"
	"github.com/handline/handline/go/protocol/rpc"
)

// serveRunning opens the exact recorded tree and listener, only for an owner.
func (n *netDoors) serveRunning(listener *networkListener, upgrader *websocket.Upgrader, writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		http.Error(writer, "GET required", http.StatusMethodNotAllowed)
		return
	}
	token, ok := n.deviceToken(writer, request)
	if !ok {
		return
	}
	viewer, ok := n.d.portViewer(token)
	if !ok {
		http.Error(writer, "device is no longer paired", http.StatusUnauthorized)
		return
	}
	if viewer != "" {
		http.Error(writer, "only an owner can open a running server", http.StatusForbidden)
		return
	}
	query := request.URL.Query()
	node, thing, found := strings.Cut(query.Get("id"), "/")
	pidText, startText, validThing := strings.Cut(thing, ".")
	pid, pidErr := strconv.Atoi(pidText)
	start, startErr := strconv.ParseInt(startText, 10, 64)
	port, portErr := strconv.Atoi(query.Get("port"))
	address := query.Get("address")
	ip := net.ParseIP(address)
	if !found || !validThing || node == "" || pidErr != nil || pid <= 0 || startErr != nil || start <= 0 ||
		portErr != nil || port < 1 || port > 65535 || ip == nil || ip.IsLinkLocalUnicast() {
		http.Error(writer, "invalid running server", http.StatusBadRequest)
		return
	}
	if node != n.d.nodes.Self {
		n.relayRunning(listener, upgrader, writer, request, token, node, thing, address, port)
		return
	}
	if n.d.cleaner == nil {
		http.Error(writer, "running servers are unavailable", http.StatusServiceUnavailable)
		return
	}
	conn, err := n.d.cleaner.OpenServer(request.Context(), thing, address, port)
	if err != nil {
		runningError(writer, err)
		return
	}
	ws, err := upgrader.Upgrade(writer, request, nil)
	if err != nil {
		conn.Close()
		return
	}
	closeBoth := portpipe.Closer(ws, conn)
	defer closeBoth()
	leave, ok := n.holdPort(listener, request.Context(), ws, token, closeBoth)
	if !ok {
		return
	}
	defer func() { closeBoth(); leave() }()
	if person, valid := n.d.portViewer(token); !valid || person != "" {
		return
	}
	portpipe.Splice(ws, conn, closeBoth, n.d.traffic.Pipe(n.d.portDevice(token)))
}

func runningError(writer http.ResponseWriter, err error) {
	var refusal *housekeeping.OpenError
	if errors.As(err, &refusal) {
		http.Error(writer, refusal.Text, refusal.Status)
		return
	}
	http.Error(writer, "running server could not be opened", http.StatusBadGateway)
}

func (n *netDoors) relayRunning(listener *networkListener, upgrader *websocket.Upgrader, writer http.ResponseWriter, request *http.Request, token, node, thing, address string, port int) {
	deadline := time.Now().Add(9 * time.Second)
	name, ok := n.d.machineName(node)
	if !ok {
		http.Error(writer, "machine is gone", http.StatusGone)
		return
	}
	if !n.d.nodes.IsLinked(node) {
		http.Error(writer, name+" is offline", http.StatusServiceUnavailable)
		return
	}
	if !n.d.nodes.Direct(node) && !n.d.relayPagesAvailable() {
		http.Error(writer, rpc.SameNetworkOnly, http.StatusForbidden)
		return
	}
	backs := &n.d.backs
	id, wait := backs.add(node)
	_, err := n.d.nodes.CallWithin(node, "runner.running.open", map[string]any{"id": id, "thing": thing, "address": address, "port": port, "machine": name}, 6*time.Second)
	if err != nil {
		backs.giveUp(id, wait)
		status, message := runningRunnerError(err)
		http.Error(writer, message, status)
		return
	}
	waitTime := time.Until(deadline)
	if waitTime <= 0 {
		backs.giveUp(id, wait)
		http.Error(writer, "runner did not connect back", http.StatusGatewayTimeout)
		return
	}
	timer := time.NewTimer(waitTime)
	defer timer.Stop()
	var back *websocket.Conn
	select {
	case back = <-wait.got:
	case <-request.Context().Done():
		backs.giveUp(id, wait)
		return
	case <-timer.C:
		if backs.giveUp(id, wait) {
			http.Error(writer, "runner did not connect back", http.StatusGatewayTimeout)
		}
		return
	}
	defer close(wait.done)
	if back == nil {
		http.Error(writer, "runner could not connect back", http.StatusBadGateway)
		return
	}
	ws, err := upgrader.Upgrade(writer, request, nil)
	if err != nil {
		back.Close()
		return
	}
	closeBoth := portpipe.Closer(ws, back)
	defer closeBoth()
	leave, ok := n.holdPort(listener, request.Context(), ws, token, closeBoth)
	if !ok {
		return
	}
	defer func() { closeBoth(); leave() }()
	if person, valid := n.d.portViewer(token); !valid || person != "" {
		return
	}
	portpipe.Join(ws, back, closeBoth, n.d.traffic.Pipe(n.d.portDevice(token)), n.d.traffic.Pipe(traffic.Computer))
}

func runningRunnerError(err error) (int, string) {
	var refusal *rpc.Error
	if errors.As(err, &refusal) {
		if refusal.RPCCode == rpc.NoSuchMethod {
			return http.StatusNotImplemented, "runner needs an update"
		}
		if gate, ok := refusal.Data["gate"].(string); ok && strings.HasPrefix(gate, "running_") {
			status, err := strconv.Atoi(strings.TrimPrefix(gate, "running_"))
			if err == nil && (status == 400 || status == 409 || status == 410 || status == 502 || status == 503) {
				return status, refusal.Message
			}
		}
		return http.StatusBadGateway, refusal.Message
	}
	if strings.Contains(err.Error(), "no answer in") {
		return http.StatusGatewayTimeout, "runner did not answer"
	}
	return http.StatusBadGateway, fmt.Sprint(err)
}
