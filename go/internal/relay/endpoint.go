package relay

import (
	"context"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"slices"
	"sync"
	"time"

	"github.com/flynn/noise"
)

// ErrNoMaster is a dial that found no device on the relay holding a key it trusts.
var ErrNoMaster = errors.New("relay: no main computer answered on the relay (one running an older Handline does not answer: update Handline there)")

// ErrOutdated is a dial a device answered that its Handline is too old, or too new, for this one's sessions: they are hybrid, and there
// is no session without it.
var ErrOutdated = fmt.Errorf("%w: a device on the relay answered that its Handline is too old: update Handline on it", ErrNoMaster)

// Endpoint is this device on one link: the sessions it holds with other devices, and the hellos of dials in flight.
type Endpoint struct {
	key    Keypair
	listen func(net.Conn) bool // takes a stream another device opened; nil answers no hello (a device that only dials)

	mu       sync.Mutex
	link     *Link
	peers    map[string]string   // the devices present that this one may reach, and their roles
	sessions map[string]*Session // by the other device
	dials    map[uint32]*attempt // hellos sent, by session id
	changed  chan struct{}       // closed and made again when a peer comes up or the link ends
	kems     map[string][]byte   // the ML-KEM keys devices gave, by their X25519 key
	outdated bool                // a device answered that its Handline is too old
	replies  replyBudget         // the answers to other devices' asks, held to a share each
	down     bool
}

type attempt struct {
	peer string
	key  []byte                // the X25519 key of the device dialed
	fp   []byte                // the SHA-256 of its ML-KEM key when the pairing named it, else nil
	ek   []byte                // its ML-KEM key, once it gave it
	hs   *noise.HandshakeState // nil until its ML-KEM key is known
	done chan *Session         // gets the session once the welcome is read
}

// NewEndpoint is this device with static key. listen, when set, takes each stream another device opens; it must not block, and false
// refuses the stream.
func NewEndpoint(key Keypair, listen func(net.Conn) bool) *Endpoint {
	return &Endpoint{key: key, listen: listen, peers: map[string]string{}, sessions: map[string]*Session{}, dials: map[uint32]*attempt{},
		kems: map[string][]byte{}, changed: make(chan struct{})}
}

// Serve puts the endpoint on l, which it reads from here on. Call it once.
func (e *Endpoint) Serve(l *Link) {
	e.mu.Lock()
	e.link = l
	for _, p := range l.Peers {
		e.peers[p.Device] = p.Role
	}
	e.mu.Unlock()
	l.Start(e)
	go func() {
		<-l.Done()
		e.mu.Lock()
		e.down = true
		ss := e.sessions
		e.sessions = map[string]*Session{}
		e.wakeLocked()
		e.mu.Unlock()
		for _, s := range ss {
			s.end(ErrSessionEnded)
		}
	}()
}

// Owners is the owner machines on the relay now, by their id there.
func (e *Endpoint) Owners() map[string]bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	out := map[string]bool{}
	for dev, role := range e.peers {
		if role == RoleOwner {
			out[dev] = true
		}
	}
	return out
}

// Down is whether the endpoint's link has ended.
func (e *Endpoint) Down() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.down
}

func (e *Endpoint) linkError() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.link.Err()
}

func (e *Endpoint) self() string { return "" }

func (e *Endpoint) accepts() bool { return e.listen != nil }

func (e *Endpoint) accept(c net.Conn) bool { return e.listen(c) }

func (e *Endpoint) write(peer string, msg []byte) error {
	e.mu.Lock()
	l := e.link
	e.mu.Unlock()
	if l == nil {
		return ErrSessionEnded
	}
	return l.Send(peer, msg)
}

func (e *Endpoint) wakeLocked() {
	close(e.changed)
	e.changed = make(chan struct{})
}

// drop forgets s once it ended.
func (e *Endpoint) drop(s *Session) {
	e.mu.Lock()
	if e.sessions[s.peer] == s {
		delete(e.sessions, s.peer)
	}
	e.mu.Unlock()
}

// put keeps s as the session with its peer, ending the one it replaces.
func (e *Endpoint) put(s *Session) {
	e.mu.Lock()
	old := e.sessions[s.peer]
	e.sessions[s.peer] = s
	e.mu.Unlock()
	if old != nil {
		old.end(ErrSessionEnded)
	}
}

// handshake is a Noise IKpsk2 handshake: the dialer's, sealed to peerStatic and with psk, the ML-KEM secret, or the listener's with
// peerStatic nil, whose psk comes once it has read the hello (SetPresharedKey).
func (e *Endpoint) handshake(peerStatic, psk []byte) (*noise.HandshakeState, error) {
	return noise.NewHandshakeState(noise.Config{CipherSuite: suite, Pattern: noise.HandshakeIK, Initiator: peerStatic != nil,
		Prologue: []byte(prologue), StaticKeypair: e.key.dh(), PeerStatic: peerStatic, PresharedKey: psk, PresharedKeyPlacement: 2})
}

func header(typ byte, id uint32) []byte {
	h := make([]byte, 5, 128)
	h[0] = typ
	binary.BigEndian.PutUint32(h[1:], id)
	return h
}

// Frame takes a frame from the link's read loop.
func (e *Endpoint) Frame(from string, payload []byte) {
	if len(payload) < 5 {
		return
	}
	typ, id, msg := payload[0], binary.BigEndian.Uint32(payload[1:5]), payload[5:]
	switch typ {
	case msgHelloHybrid:
		e.hello(from, id, msg)
	case msgHello:
		if e.listen != nil { // a device from before the hybrid: it gets no session, and is told why
			e.answer(from, func() []byte { return header(msgOutdated, id) })
		}
	case msgKeyAsk:
		if e.listen != nil && e.key.Kem != nil {
			e.answer(from, func() []byte { return append(header(msgKey, id), e.key.Kem.EncapsulationKey().Bytes()...) })
		}
	case msgKey:
		e.kemKey(from, id, msg)
	case msgOutdated:
		e.mu.Lock()
		if a := e.dials[id]; a != nil && a.peer == from {
			e.outdated = true
		}
		e.mu.Unlock()
	case msgWelcome:
		e.welcome(from, id, msg)
	case msgData:
		e.mu.Lock()
		s := e.sessions[from]
		e.mu.Unlock()
		if s != nil && s.id == id && !s.data(msg) {
			s.end(ErrSessionEnded)
		}
	}
}

// hello answers a dial: any device may open a session, since what it may do is the device token's to say inside it.
func (e *Endpoint) hello(from string, id uint32, msg []byte) {
	if e.listen == nil {
		return
	}
	if e.key.Kem == nil {
		return
	}
	hs, err := e.handshake(nil, nil)
	if err != nil {
		return
	}
	ct, _, _, err := hs.ReadMessage(nil, msg)
	if err != nil {
		return // sealed to another key: a dial meant for another master
	}
	psk, err := e.key.Kem.Decapsulate(ct)
	if err != nil || hs.SetPresharedKey(psk) != nil {
		return
	}
	out, cs1, cs2, err := hs.WriteMessage(header(msgWelcome, id), nil)
	if err != nil || cs1 == nil {
		return
	}
	s := newSession(e, from, id, cs2, cs1, hs.PeerStatic())
	s.next = 2 // the listener opens none, but its ids would be even
	e.put(s)
	go func() { // off the read loop, which must not wait on a write; the dialer opens no stream before the welcome reaches it
		if e.write(from, out) != nil {
			s.end(ErrSessionEnded)
		}
	}()
}

func (e *Endpoint) welcome(from string, id uint32, msg []byte) {
	e.mu.Lock()
	a := e.dials[id]
	if a == nil || a.peer != from || a.hs == nil {
		e.mu.Unlock()
		return
	}
	delete(e.dials, id)
	hs := a.hs
	e.mu.Unlock()
	_, cs1, cs2, err := hs.ReadMessage(nil, msg)
	if err != nil {
		e.mu.Lock()
		delete(e.kems, string(a.key)) // the key it gave is not the one it has now: the next dial asks again
		e.mu.Unlock()
		return
	}
	if cs1 != nil {
		e.mu.Lock()
		e.kems[string(a.key)] = a.ek // the device that holds the key answered: this ML-KEM key is its own
		e.mu.Unlock()
		s := newSession(e, from, id, cs1, cs2, a.key)
		e.put(s)
		select {
		case a.done <- s:
		default: // another master answered first
			s.end(ErrSessionEnded)
		}
	}
}

func (e *Endpoint) PeerUp(p Peer) {
	e.mu.Lock()
	e.peers[p.Device] = p.Role
	e.wakeLocked()
	e.mu.Unlock()
}

func (e *Endpoint) PeerDown(device string) {
	e.mu.Lock()
	delete(e.peers, device)
	e.mu.Unlock()
	e.Lost(device, 0)
}

// Lost is a frame to device the relay dropped. Held by the account's rate (retry > 0), the session goes on and only the streams that
// missed a frame end (Session.lost); with device gone or out of reach, the session ends and its owners dial again.
func (e *Endpoint) Lost(device string, retry time.Duration) {
	e.mu.Lock()
	s := e.sessions[device]
	e.mu.Unlock()
	switch {
	case s == nil:
	case retry > 0:
		s.lost(retry)
	default:
		s.end(ErrSessionEnded)
	}
}

// Connect is a session with the master: an open one with a device holding one of keys, else a hello sealed to each of keys sent to every
// owner machine on the relay, as owner machines come, until one answers or ctx ends. Only the device holding the key can answer.
func (e *Endpoint) Connect(ctx context.Context, keys [][]byte) (*Session, error) {
	e.mu.Lock()
	e.outdated = false // what a device answered before says nothing of this dial
	e.mu.Unlock()
	tried := map[string]bool{}
	done := make(chan *Session, 1)
	var mine []uint32
	defer func() {
		e.mu.Lock()
		for _, id := range mine {
			delete(e.dials, id)
		}
		e.mu.Unlock()
	}()
	for {
		e.mu.Lock()
		for _, s := range e.sessions {
			for _, k := range keys {
				if len(k) >= 32 && string(s.Static) == string(k[:32]) && !s.isEnded() {
					e.mu.Unlock()
					return s, nil
				}
			}
		}
		if e.down {
			e.mu.Unlock()
			return nil, ErrSessionEnded
		}
		for dev := range tried {
			if _, up := e.peers[dev]; !up {
				delete(tried, dev) // it left: a hello when it is back
			}
		}
		var send []func() error
		for dev, role := range e.peers {
			if role != RoleOwner || tried[dev] {
				continue
			}
			tried[dev] = true
			for _, k := range keys {
				if len(k) != 32 && len(k) != 64 {
					continue
				}
				x, fp := k[:32], []byte(nil)
				if len(k) == 64 {
					fp = k[32:]
				}
				var b [4]byte
				rand.Read(b[:])
				id := binary.BigEndian.Uint32(b[:])
				a := &attempt{peer: dev, key: x, fp: fp, done: done}
				e.dials[id] = a
				mine = append(mine, id)
				if ek := e.kems[string(x)]; ek != nil && (fp == nil || sha256.Sum256(ek) == [32]byte(fp)) {
					if msg, err := a.hello(e, id, ek); err == nil {
						send = append(send, func() error { return e.link.Send(dev, msg) })
					}
					continue
				}
				send = append(send, func() error { return e.link.Send(dev, header(msgKeyAsk, id)) })
			}
		}
		changed := e.changed
		e.mu.Unlock()
		for _, f := range send {
			_ = f() // a hello the relay drops is sent again when the peer comes back
		}
		select {
		case s := <-done:
			return s, nil
		case <-changed:
		case <-ctx.Done():
			e.mu.Lock()
			outdated := e.outdated
			e.mu.Unlock()
			if outdated {
				return nil, ErrOutdated
			}
			return nil, ErrNoMaster
		}
	}
}

// hello is the dialer's handshake message to the device that gave ek, its ML-KEM key, which carries the ciphertext only it can open.
// Under e.mu.
func (a *attempt) hello(e *Endpoint, id uint32, ek []byte) ([]byte, error) {
	key, err := mlkem.NewEncapsulationKey768(ek)
	if err != nil {
		return nil, err
	}
	psk, ct := key.Encapsulate()
	hs, err := e.handshake(a.key, psk)
	if err != nil {
		return nil, err
	}
	msg, _, _, err := hs.WriteMessage(header(msgHelloHybrid, id), ct)
	if err != nil {
		return nil, err
	}
	a.hs, a.ek = hs, slices.Clone(ek)
	return msg, nil
}

// kemKey takes the ML-KEM key a device answered an ask with, which must be the one its pairing named when it named one, and sends the
// hello sealed to it.
func (e *Endpoint) kemKey(from string, id uint32, ek []byte) {
	e.mu.Lock()
	a := e.dials[id]
	if a == nil || a.peer != from || a.hs != nil || a.fp != nil && sha256.Sum256(ek) != [32]byte(a.fp) {
		e.mu.Unlock()
		return
	}
	msg, err := a.hello(e, id, ek)
	link := e.link
	e.mu.Unlock()
	if err == nil {
		go func() { _ = link.Send(from, msg) }() // off the read loop, which must not wait on a write
	}
}
