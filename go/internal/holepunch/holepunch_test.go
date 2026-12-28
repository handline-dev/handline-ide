package holepunch

import (
	"context"
	"errors"
	"io"
	"crypto/tls"
	"net"
	"testing"
	"time"
)

var local = Settings{Loopback: true, Wait: 10 * time.Second}

// pair gathers both sides and connects them, each side's offer as the other gets it made by mangle.
func pair(t *testing.T, mangle func(dialers bool, o Offer) Offer) (dialed, accepted *Path, dialErr, acceptErr error) {
	t.Helper()
	a, err := Gather(local)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Gather(local)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		accepted, acceptErr = b.Accept(ctx, mangle(asAcceptor, a.Offer()))
	}()
	dialed, dialErr = a.Dial(ctx, mangle(asDialer, b.Offer()))
	select { // a refused handshake is the dialer's to hear: the acceptor only never gets the path
	case <-done:
	case <-time.After(2 * time.Second):
		cancel()
		<-done
	}
	cancel()
	for _, p := range []*Path{dialed, accepted} {
		if p != nil {
			t.Cleanup(func() { p.Close() })
		}
	}
	return dialed, accepted, dialErr, acceptErr
}

func TestTwoSidesOnLoopbackCarryAStreamOverTheirPath(t *testing.T) {
	dialed, accepted, err1, err2 := pair(t, func(_ bool, o Offer) Offer { return o })
	if err1 != nil || err2 != nil {
		t.Fatalf("no path: %v / %v", err1, err2)
	}
	ln := NewListener()
	defer ln.Close()
	go ln.Serve(accepted)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = io.Copy(c, c)
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := dialed.Open(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 5)
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(c, b); err != nil || string(b) != "hello" {
		t.Fatalf("echo %q %v", b, err)
	}
	ln.Close()
	select {
	case <-dialed.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("closing the listener left the path up")
	}
}

// badCert is o with a hash of no certificate when it is the one side gets.
func badCert(side bool) func(bool, Offer) Offer {
	return func(dialers bool, o Offer) Offer {
		if dialers == side {
			o.Cert = append([]byte(nil), o.Cert...)
			o.Cert[0] ^= 1
		}
		return o
	}
}

func TestTheDialerRefusesACertificateOtherThanTheOfferedOne(t *testing.T) {
	if _, _, err, _ := pair(t, badCert(asDialer)); !errors.Is(err, ErrNotOffered) {
		t.Fatalf("a path whose certificate is not the offered one: %v", err)
	}
}

func TestTheAcceptingSideRefusesACertificateOtherThanTheOfferedOne(t *testing.T) {
	dialed, accepted, _, _ := pair(t, badCert(asAcceptor))
	if accepted != nil {
		t.Fatal("the accepting side took a path whose certificate is not the offered one")
	}
	if dialed != nil {
		select {
		case <-dialed.Done():
		case <-time.After(5 * time.Second):
			t.Fatal("the dialer kept a path the other side refused")
		}
	}
}

func TestOnlyIPsOffersNoAddressOutsideTheList(t *testing.T) {
	gather := func(only string) (*Side, error) {
		set := local
		set.OnlyIPs = []net.IP{net.ParseIP(only)}
		return Gather(set)
	}
	if side, err := gather("10.9.9.9"); err == nil {
		side.Close()
		t.Fatal("an address outside the list was offered")
	}
	side, err := gather("127.0.0.1")
	if err != nil {
		t.Fatalf("the listed address was not offered: %v", err)
	}
	side.Close()
}

// A path's TLS handshake negotiates the hybrid post-quantum key exchange, so what it carries stays safe if X25519 is broken later.
func TestAPathsTLSNegotiatesTheHybridKeyExchange(t *testing.T) {
	a, ah, err1 := newCert()
	b, bh, err2 := newCert()
	if err1 != nil || err2 != nil {
		t.Fatal(err1, err2)
	}
	c1, c2 := net.Pipe()
	defer c1.Close()
	defer c2.Close()
	server, client := tls.Server(c1, tlsConf(a, bh)), tls.Client(c2, tlsConf(b, ah))
	done := make(chan error, 1)
	go func() { done <- server.Handshake() }()
	if err := client.Handshake(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := client.ConnectionState().CurveID; got != tls.X25519MLKEM768 {
		t.Fatalf("key exchange %v, want X25519MLKEM768", got)
	}
}

// BenchmarkTLSHandshake is what one direct-path handshake costs with the hybrid key exchange (the default) and with X25519 alone.
func BenchmarkTLSHandshake(b *testing.B) {
	a, ah, _ := newCert()
	c, ch, _ := newCert()
	for name, curves := range map[string][]tls.CurveID{"x25519": {tls.X25519}, "hybrid": nil} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				c1, c2 := net.Pipe()
				sc, cc := tlsConf(a, ch), tlsConf(c, ah)
				sc.CurvePreferences, cc.CurvePreferences = curves, curves
				s, k := tls.Server(c1, sc), tls.Client(c2, cc)
				done := make(chan error, 1)
				go func() { done <- s.Handshake() }()
				if err := k.Handshake(); err != nil {
					b.Fatal(err)
				}
				<-done //nolint:errcheck // only the client side is timed
				c1.Close()
				c2.Close()
			}
		})
	}
}
