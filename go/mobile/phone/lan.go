package phone

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net"
	"slices"
	"syscall"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
)

// LAN is the native side's look on the network the phone is on: an iOS app may not send multicast itself, so the system browses for it.
type LAN interface {
	// Heard browses _handline._tcp for at most millis and answers the doors announced with the certificate fingerprint fp, as JSON:
	// [{"addr":"host:port","fp":"hex"}].
	Heard(fp string, millis int64) string
}

// SetLAN gives the client the look on the network; without it only the stored addresses are dialled.
func (c *Client) SetLAN(lan LAN) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.lan = lan
}

// dialNear is dialDirect that, when no stored address answers, looks for the master of the cluster id on the network. A door found
// there is kept with the stored ones, so what dials them finds it too.
func (c *Client) dialNear(id string, m joined.Master) (*websocket.Conn, error) {
	c.mu.Lock()
	lan := c.lan
	c.mu.Unlock()
	if lan == nil || len(m.Addrs) == 0 {
		return dialDirect(m)
	}
	ws, found, err := hlclient.DialMasterBrowsing(directWait, m.Addrs, m.Fingerprint, m.Signer, heardOn(lan, m.Fingerprint), hlclient.BrowseWait)
	if found != "" {
		c.keepFound(id, m.Token, found)
	}
	return ws, err
}

// Until the person answers iOS's Local Network question, which the first dial on the network raises, every such dial fails at once with
// "no route to host". A join waits this long for the answer, dialling again.
const (
	allowWait  = 30 * time.Second
	allowEvery = time.Second
)

// onceAllowed is join, run again while its dial fails with no route to host and wait has not passed. Only the dial: an error past it may
// come after the code was spent. A link with a relay ticket is run once: it has another way to the computer, and an attempt may spend
// the ticket.
func onceAllowed(pairing string, wait, every time.Duration, join func() (joined.Master, error)) (joined.Master, error) {
	end := time.Now().Add(wait)
	for {
		m, err := join()
		var op *net.OpError
		if !errors.As(err, &op) || op.Op != "dial" || !errors.Is(op, syscall.EHOSTUNREACH) || time.Now().After(end) {
			return m, err
		}
		if l, lerr := hlclient.ReadLink(pairing); lerr != nil || l.Ticket != "" {
			return m, err
		}
		time.Sleep(every)
	}
}

// heardOn is lan as a browser: what it heard at addresses an announcement may name.
func heardOn(lan LAN, fp string) hlclient.Browser {
	return func(ctx context.Context) []hlclient.Found {
		wait := hlclient.BrowseWait
		if end, ok := ctx.Deadline(); ok {
			wait = time.Until(end)
		}
		var said []struct{ Addr, FP string }
		if err := json.Unmarshal([]byte(lan.Heard(fp, wait.Milliseconds())), &said); err != nil {
			log.Print("phone: what the network answered cannot be read")
		}
		var out []hlclient.Found
		for _, d := range said {
			if host, _, err := net.SplitHostPort(d.Addr); err == nil && hlclient.LANIP(net.ParseIP(host)) {
				out = append(out, hlclient.Found{Addr: d.Addr, FP: d.FP})
			}
		}
		return out
	}
}

func (c *Client) keepFound(id, token, addr string) {
	c.entryMu.Lock()
	defer c.entryMu.Unlock()
	if _, err := joined.Update(id, token, func(m *joined.Master) {
		if !slices.Contains(m.Addrs, addr) {
			m.Addrs = append(m.Addrs, addr)
		}
	}); err != nil {
		log.Print("phone: the computer's address on this network was not kept")
	}
}
