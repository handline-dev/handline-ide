package relay

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"
)

// Dialer opens streams to the master over the relay, as a net.Dialer opens TCP connections: one link and one session are kept and
// shared by every stream, and made again when they end.
type Dialer struct {
	Base  string                 // the account server, https://host
	Token func() (string, error) // a relay token for this device
	Key   Keypair                // this device's static key
	Keys  func() [][]byte        // the owner machines' public keys this device trusts as its master

	mu      sync.Mutex
	ep      *Endpoint
	closed  bool
	connect sync.Mutex // one handshake at a time: two at once would each replace the other's session at the master
}

// DialContext opens a stream to the master; network and address are ignored (the master is whichever owner machine answers).
func (d *Dialer) DialContext(ctx context.Context, _, _ string) (net.Conn, error) {
	keys := d.Keys()
	if len(keys) == 0 {
		return nil, errors.New("relay: the main computer's key is not known here")
	}
	ep, err := d.endpoint()
	if err != nil {
		return nil, err
	}
	d.connect.Lock()
	s, err := ep.Connect(ctx, keys)
	d.connect.Unlock()
	var stream net.Conn
	if err == nil {
		stream, err = s.Open()
	}
	if err != nil {
		if closeErr := ep.linkError(); DeviceBlocked(closeErr) {
			return nil, closeErr
		}
	}
	return stream, err
}

// Probe says what the relay shows now: the owner machines on it (by their id there) and whether one of them answers as the master, which
// only a machine serving the master's door does. wait bounds the wait for an answer. An error is a relay that could not be reached or
// a link that ended meanwhile: it says nothing of the master.
func (d *Dialer) Probe(ctx context.Context, wait time.Duration) (owners map[string]bool, answered bool, err error) {
	keys := d.Keys()
	if len(keys) == 0 {
		return nil, false, errors.New("relay: the main computer's key is not known here")
	}
	ep, err := d.endpoint()
	if err != nil {
		return nil, false, err
	}
	ctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	d.connect.Lock()
	_, err = ep.Connect(ctx, keys)
	d.connect.Unlock()
	if err != nil && !errors.Is(err, ErrNoMaster) {
		return nil, false, err
	}
	return ep.Owners(), err == nil, nil
}

func (d *Dialer) endpoint() (*Endpoint, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, net.ErrClosed
	}
	if d.ep != nil {
		if closeErr := d.ep.linkError(); DeviceBlocked(closeErr) {
			d.ep = nil
			return nil, closeErr
		}
		if !d.ep.Down() {
			return d.ep, nil
		}
	}
	tok, err := d.Token()
	if err != nil {
		return nil, err
	}
	l, err := Dial(d.Base, tok)
	if err != nil {
		return nil, err
	}
	d.ep = NewEndpoint(d.Key, nil)
	d.ep.Serve(l)
	return d.ep, nil
}

// Close ends the link and every stream on it; it dials no more.
func (d *Dialer) Close() {
	d.mu.Lock()
	ep := d.ep
	d.ep, d.closed = nil, true
	d.mu.Unlock()
	if ep != nil {
		ep.mu.Lock()
		l := ep.link
		ep.mu.Unlock()
		l.Close()
	}
}

// Listener is the streams other devices open to this one over the relay, as a net.Listener: an http.Server serves it as it serves a door.
type Listener struct {
	ch   chan net.Conn
	done chan struct{}
	once sync.Once
}

// NewListener is a listener with nothing on it yet.
func NewListener() *Listener {
	return &Listener{ch: make(chan net.Conn, 64), done: make(chan struct{})}
}

// take hands c to Accept; false when the listener is closed or its backlog full.
func (l *Listener) take(c net.Conn) bool {
	select {
	case <-l.done:
		return false
	default:
	}
	select {
	case l.ch <- c:
		return true
	default:
		return false
	}
}

func (l *Listener) Accept() (net.Conn, error) {
	select {
	case c := <-l.ch:
		return c, nil
	case <-l.done:
		return nil, net.ErrClosed
	}
}

func (l *Listener) Close() error {
	l.once.Do(func() { close(l.done) })
	return nil
}

func (l *Listener) Addr() net.Addr { return Addr{Device: "relay"} }

// Keep holds this owner machine on the relay for ln until stop closes: it connects with a token from token, answers the devices that
// dial it, and connects again when the link ends, after a wait that grows while it keeps failing. token(true) is asked once the relay
// said the last token expired or this device removed, so one kept by a skewed clock, or of a refused device, is not given again. connected, when set, sees the accepted token before
// serving and returns the cleanup for that link. log says why a link ended or could not be made.
func Keep(base string, token func(expired bool) (string, error), key Keypair, ln *Listener, stop <-chan struct{}, log func(string, ...any), connected func(string) func()) {
	var retry backoff
	renew := false
	for {
		tok, err := token(renew)
		var l *Link
		if err == nil {
			l, err = Dial(base, tok)
		}
		var lasted time.Duration
		ranOut := false
		if err == nil {
			disconnect := func() {}
			if connected != nil {
				disconnect = connected(tok)
			}
			ep := NewEndpoint(key, ln.take)
			ep.Serve(l)
			up := time.Now()
			select {
			case <-stop:
				disconnect()
				l.Close()
				return
			case <-l.Done():
			}
			disconnect()
			err = l.Err()
			lasted = time.Since(up)
			ranOut = expired(err)
		}
		// A relay that removed this device may say so while the token held is still good: asking for a new one tells the server's reason.
		renew = ranOut || DeviceBlocked(err)
		wait := retry.after(lasted, ranOut)
		log("relay: %v; connecting again in %s", err, wait)
		select {
		case <-stop:
			return
		case <-time.After(wait):
		}
	}
}

// backoff is how long Keep waits before it connects again: longer each time it fails, up to a minute, and from the start again after a
// link that was up for longer than that.
type backoff struct {
	next time.Duration
	// renewed is whether an expiry has already gone on at once: a relay that calls each new token expired is asked no faster for it.
	renewed bool
}

// after is the wait after a link that was up for lasted (0: none was made), expired when the relay ended it for its token.
func (b *backoff) after(lasted time.Duration, expired bool) time.Duration {
	if lasted > time.Minute {
		*b = backoff{}
	}
	if expired && !b.renewed {
		b.next, b.renewed = 0, true
	}
	wait := max(b.next, time.Second)
	b.next = min(wait*2, time.Minute)
	return wait
}
