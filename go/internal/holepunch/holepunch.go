// Package holepunch finds a direct UDP path between two machines on different networks and carries streams over it (docs/relay.md, The
// direct path): ICE (pion/ice) finds the path from addresses public STUN servers show each side, traded as an Offer over a channel both
// already trust, and QUIC (quic-go) carries streams over it. Each side makes a certificate for that one path and puts its hash in its
// Offer, so the trust of the channel the offers crossed is the path's: each end accepts only the certificate the other's Offer named.
package holepunch

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"math/big"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/netgate"
	"github.com/pion/ice/v4"
	"github.com/pion/stun/v4"
	"github.com/quic-go/quic-go"
)

// STUN is the public STUN servers each side asks for its outside address. They see both sides' addresses, as each side sees the other's.
var STUN = []string{"stun.cloudflare.com:3478", "stun.l.google.com:19302"}

// ConnectWait bounds the search for a path once the offers are traded, and QUIC's handshake after it.
const ConnectWait = 15 * time.Second

// maxCands bounds the addresses taken from the other side's offer, each of which is sent checks.
const maxCands = 32

// checks is how many connectivity checks a pair of addresses gets before it is given up: the library's 7 missed a path a longer try found.
const checks = 100

// ErrNotOffered is a path whose other end showed a certificate other than the one its offer named.
var ErrNotOffered = errors.New("the other side's certificate is not the one its offer named")

// Settings are a side's, the zero value a real machine's.
type Settings struct {
	// Live, when set, supplies the settings for each Gather call.
	Live func() Settings
	// Loopback finds the path on loopback alone and asks no STUN server: two daemons of a test on one machine.
	Loopback bool
	// Wait bounds the search and the handshake; 0 is ConnectWait.
	Wait time.Duration
	// NoAddress offers no address, so no path is found: a test of what is done without one.
	NoAddress bool
	// OnlyIPs, when set, offers only addresses in this list (a bench names the one address a machine may be reached on).
	OnlyIPs []net.IP
}

func (s Settings) wait() time.Duration {
	if s.Wait > 0 {
		return s.Wait
	}
	return ConnectWait
}

// Offer is what one side tells the other: its ICE credentials and addresses, and the hash of its certificate for this path.
type Offer struct {
	Ufrag string   `json:"ufrag"`
	Pwd   string   `json:"pwd"`
	Cands []string `json:"cands"`
	Cert  []byte   `json:"cert"`
}

// Side is one end before the path: its addresses gathered and its certificate made.
type Side struct {
	set   Settings
	agent *ice.Agent
	cert  tls.Certificate
	offer Offer
}

// vpn says whether an interface is a VPN's or a container's: a path through one is not a direct one, and a tailnet is the direct door's.
func vpn(name string) bool {
	for _, p := range []string{"utun", "ipsec", "ppp", "tun", "tap", "wg", "tailscale", "zt", "docker", "veth", "br-"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// Gather makes this side's certificate and finds its addresses.
func Gather(set Settings) (*Side, error) {
	if set.Live != nil {
		set = set.Live()
	}
	cert, fp, err := newCert()
	if err != nil {
		return nil, err
	}
	nets := []ice.NetworkType{ice.NetworkTypeUDP4, ice.NetworkTypeUDP6}
	if set.Loopback {
		nets = nets[:1]
	}
	opts := []ice.AgentOption{
		ice.WithNetworkTypes(nets),
		ice.WithCandidateTypes([]ice.CandidateType{ice.CandidateTypeHost, ice.CandidateTypeServerReflexive}),
		ice.WithMulticastDNSMode(ice.MulticastDNSModeDisabled), ice.WithMaxBindingRequests(checks),
		ice.WithSTUNGatherTimeout(3 * time.Second),
	}
	switch {
	case set.NoAddress:
		opts = append(opts, ice.WithInterfaceFilter(func(string) bool { return false }))
	case set.Loopback:
		opts = append(opts, ice.WithIncludeLoopback(), ice.WithInterfaceFilter(func(n string) bool { return strings.HasPrefix(n, "lo") }))
	default:
		var urls []*stun.URI
		for _, s := range STUN {
			u, err := stun.ParseURI("stun:" + s)
			if err != nil {
				return nil, err
			}
			urls = append(urls, u)
		}
		opts = append(opts, ice.WithUrls(urls), ice.WithInterfaceFilter(func(n string) bool { return !vpn(n) }))
	}
	if len(set.OnlyIPs) > 0 {
		opts = append(opts, ice.WithIPFilter(func(ip net.IP) bool { return slices.ContainsFunc(set.OnlyIPs, ip.Equal) }))
	}
	a, err := ice.NewAgentWithOptions(opts...)
	if err != nil {
		return nil, err
	}
	var mu sync.Mutex
	var cands []string
	done := make(chan struct{})
	if err := a.OnCandidate(func(c ice.Candidate) {
		mu.Lock()
		defer mu.Unlock()
		if c == nil {
			close(done)
			return
		}
		cands = append(cands, c.Marshal())
	}); err != nil {
		_ = a.Close()
		return nil, err
	}
	if err := a.GatherCandidates(); err != nil {
		_ = a.Close()
		return nil, err
	}
	<-done
	u, p, err := a.GetLocalUserCredentials()
	if err != nil {
		_ = a.Close()
		return nil, err
	}
	mu.Lock()
	defer mu.Unlock()
	if len(cands) == 0 {
		_ = a.Close()
		return nil, errors.New("no network address to offer")
	}
	return &Side{set: set, agent: a, cert: cert, offer: Offer{Ufrag: u, Pwd: p, Cands: cands, Cert: fp}}, nil
}

// Offer is what this side tells the other.
func (s *Side) Offer() Offer { return s.offer }

// Close lets the side go; once a path is made, the path holds it.
func (s *Side) Close() { _ = s.agent.Close() }

// Dial finds the path to the side that made theirs as the dialing end (ICE's controlling one, QUIC's client); the side is closed when it
// fails.
func (s *Side) Dial(ctx context.Context, theirs Offer) (*Path, error) {
	return s.connect(ctx, theirs, asDialer)
}

// Accept is Dial's other end.
func (s *Side) Accept(ctx context.Context, theirs Offer) (*Path, error) {
	return s.connect(ctx, theirs, asAcceptor)
}

// asDialer and asAcceptor are connect's ends.
const asDialer, asAcceptor = true, false

func (s *Side) connect(ctx context.Context, theirs Offer, dialer bool) (_ *Path, err error) {
	defer func() {
		if err != nil {
			s.Close()
		}
	}()
	if len(theirs.Cands) > maxCands {
		return nil, fmt.Errorf("the other side offered %d addresses, more than %d", len(theirs.Cands), maxCands)
	}
	for _, raw := range theirs.Cands {
		c, err := ice.UnmarshalCandidate(raw)
		if err != nil {
			return nil, fmt.Errorf("the other side's address: %w", err)
		}
		if err := s.agent.AddRemoteCandidate(c); err != nil {
			return nil, fmt.Errorf("the other side's address: %w", err)
		}
	}
	ctx, cancel := context.WithTimeout(ctx, s.set.wait())
	defer cancel()
	var ic *ice.Conn
	if dialer {
		ic, err = s.agent.Dial(ctx, theirs.Ufrag, theirs.Pwd)
	} else {
		ic, err = s.agent.Accept(ctx, theirs.Ufrag, theirs.Pwd)
	}
	if err != nil {
		return nil, fmt.Errorf("no direct path: %w", err)
	}
	tr := &quic.Transport{Conn: netgate.Packets(packets{ic})}
	conf := tlsConf(s.cert, theirs.Cert)
	qc := &quic.Config{KeepAlivePeriod: 5 * time.Second, MaxIdleTimeout: 20 * time.Second, InitialPacketSize: 1200,
		MaxIncomingStreams: 1 << 12, MaxStreamReceiveWindow: 16 << 20, MaxConnectionReceiveWindow: 24 << 20}
	var c *quic.Conn
	if dialer {
		c, err = tr.Dial(ctx, peer{}, conf, qc)
	} else {
		var ln *quic.Listener
		if ln, err = tr.Listen(conf, qc); err == nil {
			c, err = ln.Accept(ctx)
			_ = ln.Close()
		}
	}
	if err != nil {
		_ = tr.Close()
		return nil, fmt.Errorf("the direct path's handshake: %w", err)
	}
	p := &Path{c: c, tr: tr, agent: s.agent, Kind: "direct"}
	if pair, err := s.agent.GetSelectedCandidatePair(); err == nil && pair != nil {
		p.Kind = fmt.Sprintf("%s %s - %s", pair.Local.NetworkType(), pair.Local.Type(), pair.Remote.Type())
	}
	return p, nil
}

// Path is a direct path: streams over QUIC over the UDP path ICE found.
type Path struct {
	c     *quic.Conn
	tr    *quic.Transport
	agent *ice.Agent
	once  sync.Once
	// Kind is the kind of path, as "udp4 host - srflx", its addresses left out.
	Kind string
}

// Open opens a stream to the other end, as a connection.
func (p *Path) Open(ctx context.Context) (net.Conn, error) {
	s, err := p.c.OpenStreamSync(ctx)
	if err != nil {
		return nil, err
	}
	return stream{s}, nil
}

// Accept is the next stream the other end opened.
func (p *Path) Accept(ctx context.Context) (net.Conn, error) {
	s, err := p.c.AcceptStream(ctx)
	if err != nil {
		return nil, err
	}
	return stream{s}, nil
}

// Done is closed once the path is gone: closed at either end, or silent for QUIC's idle timeout.
func (p *Path) Done() <-chan struct{} { return p.c.Context().Done() }

// Close ends the path and its streams.
func (p *Path) Close() error {
	p.once.Do(func() {
		_ = p.c.CloseWithError(0, "closed")
		_ = p.tr.Close()
		_ = p.agent.Close()
	})
	return nil
}

// Addr is the address of either end of a stream: ICE keeps the real one, which is not told.
type Addr struct{}

func (Addr) Network() string { return "direct" }
func (Addr) String() string  { return "direct:0" }

// peer is the one address the QUIC transport sends to.
type peer struct{}

func (peer) Network() string { return "ice" }
func (peer) String() string  { return "peer" }

// packets is an ICE path as the packet connection QUIC runs on.
type packets struct{ *ice.Conn }

func (p packets) ReadFrom(b []byte) (int, net.Addr, error) {
	n, err := p.Read(b)
	return n, peer{}, err
}

func (p packets) WriteTo(b []byte, _ net.Addr) (int, error) { return p.Write(b) }
func (p packets) LocalAddr() net.Addr                       { return peer{} }

// SetReadBuffer and SetWriteBuffer leave the sizes to ICE's own sockets, which it shares with its checks.
func (packets) SetReadBuffer(int) error  { return nil }
func (packets) SetWriteBuffer(int) error { return nil }

// stream is a QUIC stream as a connection: closing it ends both ways.
type stream struct{ *quic.Stream }

func (s stream) Close() error {
	s.CancelRead(0)
	return s.Stream.Close()
}

func (stream) LocalAddr() net.Addr  { return Addr{} }
func (stream) RemoteAddr() net.Addr { return Addr{} }

func newCert() (tls.Certificate, []byte, error) {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	t := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(10 * 365 * 24 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &k.PublicKey, k)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	fp := sha256.Sum256(der)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: k}, fp[:], nil
}

// tlsConf takes only the certificate whose hash theirs is, at both ends.
func tlsConf(cert tls.Certificate, theirs []byte) *tls.Config {
	return &tls.Config{Certificates: []tls.Certificate{cert}, NextProtos: []string{"handline-direct"}, MinVersion: tls.VersionTLS13,
		InsecureSkipVerify: true, // the certificate is this path's own: the hash its offer named is what is trusted
		ClientAuth:         tls.RequireAnyClientCert, SessionTicketsDisabled: true,
		VerifyConnection: func(s tls.ConnectionState) error {
			if len(s.PeerCertificates) == 1 {
				if h := sha256.Sum256(s.PeerCertificates[0].Raw); len(theirs) == sha256.Size && bytes.Equal(h[:], theirs) {
					return nil
				}
			}
			return ErrNotOffered
		}}
}
