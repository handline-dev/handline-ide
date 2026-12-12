package relay

import (
	"errors"
	"io"
	"net"
	"os"
	"sync"
	"time"
)

// maxBuffered is how much a stream holds that its reader has not taken; past it the stream ends, since the relay has no flow control.
var maxBuffered = 16 << 20

// errTooMuch ends a stream whose reader fell maxBuffered behind.
var errTooMuch = errors.New("relay stream: the reader fell too far behind")

// Addr is a device at the other end of the relay.
type Addr struct{ Device string }

func (Addr) Network() string  { return "relay" }
func (a Addr) String() string { return "relay:" + a.Device }

// stream is one connection inside a session, as a net.Conn: bytes in order, both ends closing it whole.
type stream struct {
	s    *Session
	id   uint32
	sent uint32 // frames sent on it, under s.smu
	recv uint32 // frames taken from the other end, on the link's read loop only

	mu     sync.Mutex
	buf    []byte
	rerr   error // what Read says once buf is empty: io.EOF when the other end closed, else why the stream ended
	closed bool  // closed here or ended: nothing more is written
	rdl    time.Time
	wake   chan struct{} // a nudge to a waiting Read
}

func newStream(s *Session, id uint32) *stream {
	return &stream{s: s, id: id, wake: make(chan struct{}, 1)}
}

func (c *stream) nudge() {
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// put adds what the other end sent; false when it overflowed and the stream ended.
func (c *stream) put(b []byte) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rerr != nil {
		return true
	}
	if len(c.buf)+len(b) > maxBuffered {
		c.rerr, c.closed = errTooMuch, true
		c.nudge()
		return false
	}
	c.buf = append(c.buf, b...)
	c.nudge()
	return true
}

// end stops the stream with err as what Read says after the bytes it holds.
func (c *stream) end(err error) {
	c.mu.Lock()
	if c.rerr == nil {
		c.rerr = err
	}
	c.closed = true
	c.mu.Unlock()
	c.nudge()
}

func (c *stream) Read(p []byte) (int, error) {
	for {
		c.mu.Lock()
		if len(c.buf) > 0 {
			n := copy(p, c.buf)
			c.buf = c.buf[n:]
			if len(c.buf) == 0 {
				c.buf = nil
			}
			c.mu.Unlock()
			return n, nil
		}
		if c.rerr != nil {
			err := c.rerr
			c.mu.Unlock()
			return 0, err
		}
		dl := c.rdl
		c.mu.Unlock()
		if dl.IsZero() {
			<-c.wake
			continue
		}
		d := time.Until(dl)
		if d <= 0 {
			return 0, os.ErrDeadlineExceeded
		}
		t := time.NewTimer(d)
		select {
		case <-c.wake:
		case <-t.C:
		}
		t.Stop()
	}
}

func (c *stream) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		c.mu.Lock()
		closed := c.closed
		c.mu.Unlock()
		if closed {
			return n, io.ErrClosedPipe
		}
		k := min(len(p), maxChunk)
		if err := c.s.sendOp(c, opData, p[:k]); err != nil {
			return n, err
		}
		n += k
		p = p[k:]
	}
	return n, nil
}

func (c *stream) Close() error {
	c.mu.Lock()
	was := c.closed
	c.closed = true
	if c.rerr == nil || errors.Is(c.rerr, io.EOF) {
		c.rerr = net.ErrClosed
	}
	c.mu.Unlock()
	c.nudge()
	if !was {
		_ = c.s.sendOp(c, opClose, nil) // a session that ended closed it already; sent while held, so a sync between lists it
	}
	c.s.forget(c.id)
	return nil
}

func (c *stream) LocalAddr() net.Addr  { return Addr{Device: c.s.ep.self()} }
func (c *stream) RemoteAddr() net.Addr { return Addr{Device: c.s.peer} }

// PeerKey is the static public key the device at the other end proved in the session's handshake.
func (c *stream) PeerKey() []byte { return c.s.Static }

func (c *stream) SetDeadline(t time.Time) error {
	return c.SetReadDeadline(t)
}

func (c *stream) SetReadDeadline(t time.Time) error {
	c.mu.Lock()
	c.rdl = t
	c.mu.Unlock()
	c.nudge()
	return nil
}

// SetWriteDeadline is taken and ignored: a write never waits on the other end, only on the relay's connection, which has its own.
func (c *stream) SetWriteDeadline(time.Time) error { return nil }
