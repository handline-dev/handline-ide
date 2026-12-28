package hlclient

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// DoorWait bounds a dial of a door, from the TCP connection to the websocket's answer.
const DoorWait = 10 * time.Second

// DialMasterAny opens the master's /rpc at the first of addrs that answers, as DialAnyWithin does.
func DialMasterAny(addrs []string, fp, signer string) (*websocket.Conn, error) {
	return DialAnyWithin(DoorWait, addrs, fp, signer, "/rpc", nil)
}

// DialAnyWithin opens path on the master's door at every one of addrs at once and keeps the first that completes its handshake, which
// with a fingerprint is the one whose certificate it names: a name or an IP is never trusted for who answered, the fingerprint is. Every
// door is one master's, so each is held to the same signer (see DialDoorSigned). The others are closed or cancelled. When none answers the error names each address and why it failed.
func DialAnyWithin(wait time.Duration, addrs []string, fp, signer, path string, header http.Header) (*websocket.Conn, error) {
	switch len(addrs) {
	case 0:
		return nil, errors.New("the main computer has no address to dial")
	case 1:
		return DialDoorSigned(wait, addrs[0], fp, signer, path, header)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type dialed struct {
		ws  *websocket.Conn
		err error
	}
	got := make(chan dialed, len(addrs))
	for _, addr := range addrs {
		go func() {
			ws, err := dialDoor(ctx, wait, addr, fp, signer, path, header.Clone())
			got <- dialed{ws, err}
		}()
	}
	var errs []error
	for i := range addrs {
		d := <-got
		if d.err != nil {
			errs = append(errs, d.err)
			continue
		}
		cancel()
		go func(late int) { // the others answer or give up in their own time: any that answered too is closed
			for range late {
				if o := <-got; o.ws != nil {
					o.ws.Close()
				}
			}
		}(len(addrs) - i - 1)
		return d.ws, nil
	}
	return nil, errors.Join(errs...)
}

// TrustedAddr is whether a door at addr may be dialled as the master with fingerprint fp: pinned by it, or with none a Tailscale name
// (*.ts.net, which resolves only on the tailnet) or loopback, as ParseLink trusts a link's.
func TrustedAddr(addr, fp string) bool {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host == "" || strings.ContainsAny(addr, "/?#@ ") {
		return false
	}
	if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
		return false
	}
	if fp != "" {
		return true
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	ip := net.ParseIP(host)
	return strings.HasSuffix(host, ".ts.net") || ip != nil && ip.IsLoopback() || host == "localhost"
}
