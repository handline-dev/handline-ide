package relay

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"

	"github.com/flynn/noise"
)

// The end to end layer, inside a relay frame's payload (docs/relay.md, Between devices): one byte of type, the session id (4 bytes, big
// endian, the dialer's pick), then a Noise message. A session is Noise IK over X25519, ChaCha20-Poly1305 and SHA-256: the dialer knows
// the listener's static key from the pairing and refuses any other.
const (
	msgHello   = 1 // the dialer's handshake message
	msgWelcome = 2 // the listener's answer, which ends the handshake
	msgData    = 3 // a transport message of an open session
)

// Inside a transport message: the stream id (4 bytes, big endian), one byte of op, then the stream's bytes for opData.
const (
	opOpen  = 1
	opData  = 2
	opClose = 3
)

const prologue = "handline relay v1"

// maxStreams is the most streams a session holds open at once; an open past it is refused.
const maxStreams = 256

// maxChunk is the most stream bytes one transport message carries: a Noise message is at most 65535 bytes, 16 of them its tag.
const maxChunk = 65535 - 16 - 5

var suite = noise.NewCipherSuite(noise.DH25519, noise.CipherChaChaPoly, noise.HashSHA256)

// ErrSessionEnded is what a stream of a session that ended says.
var ErrSessionEnded = errors.New("relay: the session with the other device ended")

// Keypair is a device's static X25519 key.
type Keypair struct{ Private, Public []byte }

// NewKeypair makes a static key.
func NewKeypair() (Keypair, error) {
	k, err := noise.DH25519.GenerateKeypair(rand.Reader)
	return Keypair{Private: k.Private, Public: k.Public}, err
}

// EncodeKey is a public key as the pairing link and the account server carry it: base64url without padding.
func EncodeKey(pub []byte) string { return base64.RawURLEncoding.EncodeToString(pub) }

// DecodeKey reads a public key EncodeKey wrote.
func DecodeKey(s string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(b) != 32 {
		return nil, fmt.Errorf("not a device's public key: %q", s)
	}
	return b, nil
}

func (k Keypair) dh() noise.DHKey { return noise.DHKey{Private: k.Private, Public: k.Public} }

// Session is an encrypted channel with one device over the relay, carrying streams.
type Session struct {
	ep     *Endpoint
	peer   string // the relay's id of the other device
	id     uint32
	Static []byte // the other device's static public key

	smu sync.Mutex // one transport message is encrypted and sent at a time, so nonces leave in order
	out *noise.CipherState
	in  *noise.CipherState // used only on the link's read loop

	mu      sync.Mutex
	streams map[uint32]*stream
	next    uint32
	ended   bool
	done    chan struct{}
}

func newSession(ep *Endpoint, peer string, id uint32, out, in *noise.CipherState, static []byte) *Session {
	return &Session{ep: ep, peer: peer, id: id, out: out, in: in, Static: static, streams: map[uint32]*stream{}, next: 1,
		done: make(chan struct{})}
}

// Peer is the relay's id of the other device.
func (s *Session) Peer() string { return s.peer }

// Done is closed once the session has ended.
func (s *Session) Done() <-chan struct{} { return s.done }

// Open opens a stream to the other device, which its listener accepts.
func (s *Session) Open() (net.Conn, error) {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return nil, ErrSessionEnded
	}
	id := s.next
	s.next += 2
	c := newStream(s, id)
	s.streams[id] = c
	s.mu.Unlock()
	if err := s.sendOp(id, opOpen, nil); err != nil {
		s.forget(id)
		return nil, err
	}
	return c, nil
}

// sendOp writes one stream op; an error ends the session.
func (s *Session) sendOp(id uint32, op byte, data []byte) error {
	plain := make([]byte, 5, 5+len(data))
	binary.BigEndian.PutUint32(plain, id)
	plain[4] = op
	plain = append(plain, data...)
	s.smu.Lock()
	defer s.smu.Unlock()
	if s.isEnded() {
		return ErrSessionEnded
	}
	head := make([]byte, 5, 5+len(plain)+16)
	head[0] = msgData
	binary.BigEndian.PutUint32(head[1:], s.id)
	msg, err := s.out.Encrypt(head, nil, plain)
	if err == nil {
		err = s.ep.write(s.peer, msg)
	}
	if err != nil {
		s.end(err)
	}
	return err
}

func (s *Session) isEnded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ended
}

func (s *Session) forget(id uint32) {
	s.mu.Lock()
	delete(s.streams, id)
	s.mu.Unlock()
}

// end closes every stream of the session; Read on each says ErrSessionEnded once its bytes are read.
func (s *Session) end(error) {
	s.mu.Lock()
	if s.ended {
		s.mu.Unlock()
		return
	}
	s.ended = true
	streams := s.streams
	s.streams = map[uint32]*stream{}
	s.mu.Unlock()
	close(s.done)
	for _, c := range streams {
		c.end(ErrSessionEnded)
	}
	s.ep.drop(s)
}

// Close ends the session.
func (s *Session) Close() error {
	s.end(nil)
	return nil
}

// data takes one transport message from the link's read loop; false ends the session (a message out of order or forged).
func (s *Session) data(msg []byte) bool {
	plain, err := s.in.Decrypt(nil, nil, msg)
	if err != nil || len(plain) < 5 {
		return false
	}
	id, op, body := binary.BigEndian.Uint32(plain), plain[4], plain[5:]
	s.mu.Lock()
	c := s.streams[id]
	if op == opOpen && c == nil && !s.ended && s.ep.accepts() && id%2 == 1 && len(s.streams) < maxStreams {
		c = newStream(s, id)
		s.streams[id] = c
		s.mu.Unlock()
		if !s.ep.accept(c) {
			s.forget(id)
			c.closed = true
			go func() { _ = s.sendOp(id, opClose, nil) }()
		}
		return true
	}
	s.mu.Unlock()
	if c == nil {
		return true // a stream closed here, whose last bytes were already in flight
	}
	switch op {
	case opData:
		if !c.put(body) {
			s.forget(id)
			go func() { _ = s.sendOp(id, opClose, nil) }()
		}
	case opClose:
		s.forget(id)
		c.end(io.EOF)
	}
	return true
}
