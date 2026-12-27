// Package netgate supplies optional network hooks for isolated test builds.
package netgate

import (
	"context"
	"net"
	"net/http"
)

type Hooks struct {
	Dial      func(bool) func(context.Context, string, string) (net.Conn, error)
	Transport func() http.RoundTripper
	Listen    func(net.Listener) net.Listener
	Packets   func(net.PacketConn) net.PacketConn
}

var Test *Hooks

func Dial(relay bool) func(context.Context, string, string) (net.Conn, error) {
	if Test == nil {
		return nil
	}
	return Test.Dial(relay)
}
func Transport() http.RoundTripper {
	if Test == nil {
		return nil
	}
	return Test.Transport()
}
func Listen(listener net.Listener) net.Listener {
	if Test == nil {
		return listener
	}
	return Test.Listen(listener)
}
func Packets(conn net.PacketConn) net.PacketConn {
	if Test == nil {
		return conn
	}
	return Test.Packets(conn)
}
