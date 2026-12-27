//go:build bench

package benchnet

import (
	"context"
	"net"
	"net/http"
	"syscall"

	"github.com/handline/handline/go/internal/netgate"
)

func init() {
	netgate.Test = &netgate.Hooks{Dial: Dial, Transport: Transport, Listen: Listen, Packets: Packets}
}

func Transport() http.RoundTripper {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.DialContext = Dial(true)
	return transport
}

func Dial(relay bool) func(context.Context, string, string) (net.Conn, error) {
	return func(ctx context.Context, network, address string) (net.Conn, error) {
		if Current().Blocked(relay) {
			return nil, syscall.ENETUNREACH
		}
		conn, err := (&net.Dialer{}).DialContext(ctx, network, address)
		if err != nil {
			return nil, err
		}
		return Wrap(conn, relay), nil
	}
}

func Listen(listener net.Listener) net.Listener { return &gatedListener{Listener: listener} }

type gatedListener struct{ net.Listener }

func (listener *gatedListener) Accept() (net.Conn, error) {
	for {
		conn, err := listener.Listener.Accept()
		if err != nil {
			return nil, err
		}
		if Current().Blocked(false) {
			_ = conn.Close()
			continue
		}
		return Wrap(conn, false), nil
	}
}
