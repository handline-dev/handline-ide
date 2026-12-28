package relay

import (
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/flynn/noise"
)

// The end to end layer, inside a relay frame's payload (docs/relay.md, Between devices): one byte of type, the session id (4 bytes, big
// endian, the dialer's pick), then a Noise message. A session is Noise IK over X25519, ChaCha20-Poly1305 and SHA-256: the dialer knows
// the listener's static key from the pairing and refuses any other.
const (
	msgHello   = 1 // the dialer's handshake message
	msgWelcome = 2 // the listener's answer, which ends the handshake
	msgData    = 3 // a transport message of an open session
	// A session is hybrid: the dialer encapsulates to the listener's ML-KEM-768 key and the shared secret is the Noise PSK, so what
	// a recording holds stays closed if X25519 is broken later. The listener's key is asked for the first time (msgKeyAsk, answered
	// by msgKey) and, when the dialer's pairing named its SHA-256 fingerprint, checked against it. msgHello, the hello of a device
	// before the hybrid, is answered by msgOutdated: there is no session without the hybrid.
	msgHelloHybrid = 4 // the dialer's handshake message, carrying the ML-KEM ciphertext
	msgKeyAsk      = 5
	msgKey         = 6 // the listener's ML-KEM-768 encapsulation key
	msgOutdated    = 7 // a hello of a device that is too old
)

// A transport message carries its Noise nonce in the clear (8 bytes, big endian), so a frame the relay dropped costs only the streams
// it was for. Inside it: the stream id (4 bytes, big endian), one byte of op, the stream's frame number from this side (4 bytes, big
// endian, the open's 0), then the stream's bytes for opData, or for opSync on stream 0 what this side sent on each stream it holds.
const (
	opOpen  = 1
	opData  = 2
	opClose = 3
	opSync  = 4
)

const nonceLen, opHead = 8, 9

const prologue = "handline relay v2"

// maxStreams is the most streams a session holds open at once; an open past it is refused.
const maxStreams = 256

// maxChunk is the most stream bytes one transport message carries: a Noise message is at most 65535 bytes, 16 of them its tag.
const maxChunk = 65535 - 16 - opHead

var suite = noise.NewCipherSuite(noise.DH25519, noise.CipherChaChaPoly, noise.HashSHA256)

// ErrSessionEnded is what a stream of a session that ended says.
var ErrSessionEnded = errors.New("relay: the session with the other device ended")

// errFrameLost is what a stream says that missed a frame the relay dropped; the session and its other streams go on.
var errFrameLost = errors.New("relay stream: a frame of it was dropped on the way")

// Keypair is a device's static X25519 key, with the ML-KEM-768 key a dialer encapsulates to when the device listens.
type Keypair struct {
	Private, Public []byte
	Kem             *mlkem.DecapsulationKey768
}

// NewKeypair makes a static key.
func NewKeypair() (Keypair, error) {
	k, err := noise.DH25519.GenerateKeypair(rand.Reader)
	if err != nil {
		return Keypair{}, err
	}
	kem, err := mlkem.GenerateKey768()
	return Keypair{Private: k.Private, Public: k.Public, Kem: kem}, err
}

// MasterKey is the key a dialer pins for this device as its master: the X25519 public key, then the SHA-256 fingerprint of the ML-KEM
// public key, which keeps the pairing link short; the key itself comes from the device on first contact and is checked against it.
func (k Keypair) MasterKey() []byte {
	fp := sha256.Sum256(k.Kem.EncapsulationKey().Bytes())
	return append(slices.Clone(k.Public), fp[:]...)
}

// EncodeKey is a public key as the pairing link and the account server carry it: base64url without padding.
func EncodeKey(pub []byte) string { return base64.RawURLEncoding.EncodeToString(pub) }

// DecodePeerKey reads a key a dialer holds for the device it dials: an X25519 public key (32 bytes), which takes the device's ML-KEM key
// as it gives it, or a MasterKey (64 bytes), which pins it.
func DecodePeerKey(s string) ([]byte, error) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || len(b) != 32 && len(b) != 64 {
		return nil, fmt.Errorf("not a device's public key: %q", s)
	}
	return b, nil
}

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

	smu    sync.Mutex // one transport message is encrypted and sent at a time, so nonces leave in order
	out    *noise.CipherState
	in     *noise.CipherState // used only on the link's read loop, as is nextIn
	nextIn uint64             // the lowest nonce taken next: an older one is a replay

	mu      sync.Mutex
	streams map[uint32]*stream
	next    uint32
	seen    uint32 // the highest stream the other device opened here
	syncing bool   // a sync waits to be sent
	ended   bool
	done    chan struct{}
}

func newSession(ep *Endpoint, peer string, id uint32, out, in *noise.CipherState, static []byte) *Session {
	return &Session{ep: ep, peer: peer, id: id, out: out, in: in, Static: static, streams: map[uint32]*stream{}, next: 1,
		done: make(chan struct{})}
}

// Done is closed once the session has ended.
func (s *Session) Done() <-chan struct{} { return s.done }

// Open opens a stream to the other device, which its listener accepts. Its id is taken and its open sent under smu, so opens leave in
// the order of their ids and a sync lists no stream whose open has not left.
func (s *Session) Open() (net.Conn, error) {
	s.smu.Lock()
	defer s.smu.Unlock()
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
	if err := s.sendOpLocked(c, opOpen, nil); err != nil {
		s.forget(id)
		return nil, err
	}
	return c, nil
}

// sendOp writes one op of stream c, numbered after what it sent before.
func (s *Session) sendOp(c *stream, op byte, data []byte) error {
	s.smu.Lock()
	defer s.smu.Unlock()
	return s.sendOpLocked(c, op, data)
}

// sendOpLocked is sendOp under smu.
func (s *Session) sendOpLocked(c *stream, op byte, data []byte) error {
	plain := make([]byte, opHead, opHead+len(data))
	binary.BigEndian.PutUint32(plain, c.id)
	plain[4] = op
	binary.BigEndian.PutUint32(plain[5:], c.sent)
	if err := s.seal(append(plain, data...)); err != nil {
		return err
	}
	c.sent++
	return nil
}

// closeOp closes stream id at the other end, which this side no longer holds; its frame number matches none, so the other end reads
// the stream as one that missed a frame.
func (s *Session) closeOp(id uint32) {
	_ = s.sendOp(&stream{id: id, sent: math.MaxUint32}, opClose, nil)
}

// seal sends plain as the next transport message, under smu; an error ends the session.
func (s *Session) seal(plain []byte) error {
	if s.isEnded() {
		return ErrSessionEnded
	}
	head := make([]byte, 5+nonceLen, 5+nonceLen+len(plain)+16)
	head[0] = msgData
	binary.BigEndian.PutUint32(head[1:], s.id)
	binary.BigEndian.PutUint64(head[5:], s.out.Nonce())
	msg, err := s.out.Encrypt(head, nil, plain)
	if err == nil {
		err = s.ep.write(s.peer, msg)
	}
	if err != nil {
		s.end(err)
	}
	return err
}

// lost is a frame to the other device that the relay dropped for the account's rate. After retry a sync says what this side sent on
// each stream, so the other device ends the ones that missed a frame, and the rest go on.
func (s *Session) lost(retry time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ended || s.syncing {
		return
	}
	s.syncing = true
	time.AfterFunc(retry, func() {
		s.mu.Lock()
		s.syncing = false
		s.mu.Unlock()
		_ = s.sendSync()
	})
}

// sendSync sends opSync: the highest stream the other device opened here, then each stream this side holds, with how many frames it
// sent on it.
func (s *Session) sendSync() error {
	s.smu.Lock()
	defer s.smu.Unlock()
	s.mu.Lock()
	plain := make([]byte, opHead+4, opHead+4+8*len(s.streams))
	plain[4] = opSync
	binary.BigEndian.PutUint32(plain[opHead:], s.seen)
	for id, c := range s.streams {
		plain = binary.BigEndian.AppendUint32(plain, id)
		plain = binary.BigEndian.AppendUint32(plain, c.sent)
	}
	s.mu.Unlock()
	return s.seal(plain)
}

func (s *Session) isEnded() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ended
}

// theirs is whether stream id is one the other device opens; under mu.
func (s *Session) theirs(id uint32) bool { return id%2 != s.next%2 }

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

// data takes one transport message from the link's read loop; false ends the session (a message forged). A replay is dropped, and a
// stream that missed a frame ends alone.
func (s *Session) data(msg []byte) bool {
	if len(msg) < nonceLen {
		return false
	}
	n := binary.BigEndian.Uint64(msg)
	if n < s.nextIn {
		return true
	}
	s.in.SetNonce(n)
	plain, err := s.in.Decrypt(nil, nil, msg[nonceLen:])
	if err != nil || len(plain) < opHead {
		return false
	}
	s.nextIn = n + 1
	id, op, seq, body := binary.BigEndian.Uint32(plain), plain[4], binary.BigEndian.Uint32(plain[5:]), plain[opHead:]
	if op == opSync {
		s.synced(body)
		return true
	}
	s.mu.Lock()
	c := s.streams[id]
	if op == opOpen && c == nil && s.theirs(id) {
		s.seen = max(s.seen, id)
	}
	if op == opOpen && c == nil && !s.ended && s.ep.accepts() && id%2 == 1 && len(s.streams) < maxStreams {
		c = newStream(s, id)
		c.recv = 1
		s.streams[id] = c
		s.mu.Unlock()
		if !s.ep.accept(c) {
			s.forget(id)
			c.closed = true
			go func() { _ = s.sendOp(c, opClose, nil) }()
		}
		return true
	}
	s.mu.Unlock()
	if c == nil {
		return true // a stream closed here, whose last bytes were already in flight
	}
	if seq != c.recv {
		s.drop(c)
		return true
	}
	c.recv++
	switch op {
	case opData:
		if !c.put(body) {
			s.forget(id)
			go func() { _ = s.sendOp(c, opClose, nil) }()
		}
	case opClose:
		s.forget(id)
		c.end(io.EOF)
	}
	return true
}

// drop ends stream c, which missed a frame, here and at the other end.
func (s *Session) drop(c *stream) {
	s.forget(c.id)
	c.end(errFrameLost)
	go func() { _ = s.sendOp(c, opClose, nil) }()
}

// synced takes the other device's sync. A stream ends here that missed a frame it sent, or that it no longer holds (its close was
// dropped); one it holds and this side does not is closed there.
func (s *Session) synced(b []byte) {
	if len(b) < 4 || (len(b)-4)%8 != 0 {
		return
	}
	top := binary.BigEndian.Uint32(b)
	held := map[uint32]uint32{}
	for b = b[4:]; len(b) > 0; b = b[8:] {
		held[binary.BigEndian.Uint32(b)] = binary.BigEndian.Uint32(b[4:])
	}
	var lost []*stream
	s.mu.Lock()
	for id, c := range s.streams {
		if sent, ok := held[id]; ok && sent != c.recv || !ok && (s.theirs(id) || id <= top) {
			lost = append(lost, c)
		}
	}
	var gone []uint32
	for id := range held {
		if s.streams[id] == nil {
			gone = append(gone, id)
		}
	}
	s.mu.Unlock()
	for _, c := range lost {
		s.drop(c)
	}
	for _, id := range gone {
		go s.closeOp(id)
	}
}
