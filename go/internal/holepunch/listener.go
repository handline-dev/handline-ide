package holepunch

import (
	"context"
	"net"
	"sync"
)

// Listener is the streams of every path it serves as one net.Listener, which an http.Server serves as it serves a door.
type Listener struct {
	ch   chan net.Conn
	done chan struct{}
	once sync.Once
}

// NewListener is a listener with no path yet.
func NewListener() *Listener { return &Listener{ch: make(chan net.Conn), done: make(chan struct{})} }

// Serve hands Accept each stream p's other end opens, until p ends or the listener closes, which ends p.
func (l *Listener) Serve(p *Path) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-l.done:
			_ = p.Close()
		case <-p.Done():
		}
		cancel()
	}()
	for {
		c, err := p.Accept(ctx)
		if err != nil {
			return
		}
		select {
		case l.ch <- c:
		case <-l.done:
			c.Close()
			return
		}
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

// Close stops the listener and ends every path it serves.
func (l *Listener) Close() error {
	l.once.Do(func() { close(l.done) })
	return nil
}

func (l *Listener) Addr() net.Addr { return Addr{} }
