package hlclient

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
	"github.com/libp2p/zeroconf/v2"
)

// LANService is the DNS-SD service a master advertises on every LAN interface: its direct door as the port, and the fingerprint of the
// certificate that door presents as the TXT record fp=<hex>.
const LANService = "_handline._tcp"

// BrowseWait is how long a browse for a master on the LAN listens.
const BrowseWait = 2 * time.Second

// Found is a door heard on the LAN: where it listens and the fingerprint it says it presents. The fingerprint is a hint for choosing whom
// to dial; the handshake still decides who answered.
type Found struct{ Addr, FP string }

// maxHeard bounds how many doors heard on the LAN are dialled: the fingerprint is public, so any host there can name it.
const maxHeard = 8

// Browser lists the doors heard on the LAN until ctx ends.
type Browser func(ctx context.Context) []Found

// LANBrowser browses DNS-SD for LANService.
func LANBrowser(ctx context.Context) []Found {
	entries := make(chan *zeroconf.ServiceEntry)
	var out []Found
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case e, ok := <-entries:
				if !ok {
					return
				}
				out = append(out, lanDoors(e)...)
			case <-stop: // a Browse that could not start returns with entries still open
				return
			}
		}
	}()
	_ = zeroconf.Browse(ctx, LANService, "local.", entries) // sends nothing after it returns
	close(stop)
	<-done
	return out
}

// lanDoors is the doors e announces, at its addresses of a private or link-local IPv4 network only: an announcement names no host
// elsewhere, and a link-local IPv6 address needs a zone.
func lanDoors(e *zeroconf.ServiceEntry) []Found {
	fp := ""
	for _, t := range e.Text {
		if v, ok := strings.CutPrefix(t, "fp="); ok {
			fp = v
		}
	}
	var out []Found
	for _, ip := range append(slices.Clone(e.AddrIPv4), e.AddrIPv6...) {
		if LANIP(ip) {
			out = append(out, Found{net.JoinHostPort(ip.String(), strconv.Itoa(e.Port)), fp})
		}
	}
	return out
}

// LANIP is whether ip is one an announcement may name: of a private network, or link-local IPv4.
func LANIP(ip net.IP) bool { return ip.IsPrivate() || ip.To4() != nil && ip.IsLinkLocalUnicast() }

// DialMasterFound is DialMasterAny that, when none of addrs answers and the master is pinned by fp, browses the LAN for BrowseWait and
// dials each door whose advertised fingerprint is fp. found is the address that answered when it came from the browse, so the caller keeps
// it with the others.
func DialMasterFound(addrs []string, fp, signer string) (ws *websocket.Conn, found string, err error) {
	return DialMasterBrowsing(DoorWait, addrs, fp, signer, LANBrowser, BrowseWait)
}

// DialMasterBrowsing is DialMasterFound with the browse given: an iOS app may not send multicast itself, so it hands in what the system's
// own browser heard. door bounds each dial, wait the browse.
func DialMasterBrowsing(door time.Duration, addrs []string, fp, signer string, browse Browser, wait time.Duration) (*websocket.Conn, string, error) {
	ws, err := DialAnyWithin(door, addrs, fp, signer, "/rpc", nil)
	if err == nil || fp == "" || browse == nil {
		return ws, "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	heard := browse(ctx)
	cancel()
	var near []string
	for _, f := range heard {
		if len(near) < maxHeard && strings.EqualFold(f.FP, fp) && !slices.Contains(addrs, f.Addr) && !slices.Contains(near, f.Addr) && TrustedAddr(f.Addr, fp) {
			near = append(near, f.Addr)
		}
	}
	if len(near) == 0 {
		return nil, "", err
	}
	got, nerr := DialAnyWithin(door, near, fp, signer, "/rpc", nil)
	if nerr != nil {
		if !unanswered(nerr) { // a heard door that refused is why, not the network
			err = errors.Join(err, nerr)
		}
		return nil, "", err
	}
	return got, got.RemoteAddr().String(), nil
}
