package procload

import (
	"context"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"
)

var pageClient = &http.Client{
	Transport: &http.Transport{
		DisableKeepAlives:      true,
		MaxResponseHeaderBytes: 16 << 10,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func pageAddress(address string) netip.Addr {
	addr, err := netip.ParseAddr(address)
	if err != nil || addr.Zone() != "" {
		return netip.Addr{}
	}
	addr = addr.Unmap()
	switch addr.String() {
	case "0.0.0.0":
		addr = netip.AddrFrom4([4]byte{127, 0, 0, 1})
	case "::":
		addr = netip.IPv6Loopback()
	}
	if !addr.IsLoopback() {
		return netip.Addr{}
	}
	return addr
}

// servesPage checks the original response over loopback, without following redirects or reading the body.
func servesPage(server Server) bool {
	addr := pageAddress(server.Addr)
	if !addr.IsValid() {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancel()
	url := "http://" + net.JoinHostPort(addr.String(), strconv.Itoa(server.Port)) + "/"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return false
	}
	response, err := pageClient.Do(request)
	if err != nil {
		return false
	}
	defer response.Body.Close()
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	return err == nil && mediaType == "text/html" && response.StatusCode >= 200 && response.StatusCode < 400
}

type pageKey struct {
	Listener
	since int64
}

func pageKeyOf(server Server) pageKey {
	return pageKey{Listener{PID: server.PID, Addr: server.Addr, Port: server.Port}, server.Since}
}

// markPages keeps both positive and negative results until the listener disappears.
func (t *Tracker) markPages(current, previous map[string][]Server, sockets []Listener) {
	if len(current) == 0 {
		return
	}
	cached := map[pageKey]bool{}
	for _, servers := range previous {
		for _, server := range servers {
			cached[pageKeyOf(server)] = server.Page
		}
	}
	probe := t.PageProbe
	if probe == nil {
		probe = servesPage
	}
	var pending sync.WaitGroup
	for _, servers := range current {
		for index := range servers {
			server := &servers[index]
			if page, found := cached[pageKeyOf(*server)]; found {
				server.Page = page
				continue
			}
			if canProbe(*server, sockets) {
				pending.Go(func() { server.Page = probe(*server) })
			}
		}
	}
	pending.Wait()
}

// canProbe checks that a different process isn't listening on the exact loopback endpoint the probe uses.
func canProbe(server Server, sockets []Listener) bool {
	addr := pageAddress(server.Addr)
	if !addr.IsValid() {
		return false
	}
	for _, socket := range sockets {
		if socket.Port != server.Port || socket.PID == server.PID {
			continue
		}
		if other, err := netip.ParseAddr(socket.Addr); err == nil && other.Unmap() == addr {
			return false
		}
	}
	return true
}
