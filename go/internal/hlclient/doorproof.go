package hlclient

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/handline/handline/go/internal/doorsig"
)

// dialProven is a TLS connection to a door that has shown, on that connection, that it holds the identity key whose fingerprint is
// signer: an empty request for /identity goes first, and nothing else is sent before its answer is checked.
func dialProven(ctx context.Context, dial func(context.Context, string, string) (net.Conn, error), conf *tls.Config, network, addr, signer string) (net.Conn, error) {
	if dial == nil {
		dial = (&net.Dialer{}).DialContext
	}
	raw, err := dial(ctx, network, addr)
	if err != nil {
		return nil, err
	}
	host, _, _ := net.SplitHostPort(addr)
	c := conf.Clone()
	c.ServerName = host
	conn := tls.Client(raw, c)
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
		defer func() { _ = conn.SetDeadline(time.Time{}) }()
	}
	if err := conn.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, err
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+addr+"/identity", nil)
	if err := req.Write(conn); err != nil {
		conn.Close()
		return nil, err
	}
	resp, err := http.ReadResponse(bufio.NewReader(conn), req)
	if err != nil {
		conn.Close()
		return nil, err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		conn.Close()
		return nil, errors.New("the main computer gave no identity key: its Handline is older than the pairing link")
	}
	if err := doorsig.Verify(conn.ConnectionState(), resp.Header, signer); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}
