//go:build bench

package benchnet

import (
	"net"
	"os"
	"sync"
	"time"
)

type packetResult struct {
	data []byte
	addr net.Addr
	err  error
}
type packetConn struct {
	net.PacketConn
	readMu                  sync.Mutex
	mu                      sync.Mutex
	readDeadline            time.Time
	writeDeadline           time.Time
	wake, writeWake, closed chan struct{}
	closeOnce               sync.Once
	input                   chan packetResult
	pendingErr              error
}

func Packets(inner net.PacketConn) net.PacketConn {
	conn := &packetConn{PacketConn: inner, wake: make(chan struct{}, 1), writeWake: make(chan struct{}, 1), closed: make(chan struct{}), input: make(chan packetResult)}
	go conn.pump()
	return conn
}

func (conn *packetConn) pump() {
	for {
		data := make([]byte, 65536)
		n, addr, err := conn.PacketConn.ReadFrom(data)
		if err != nil {
			select {
			case conn.input <- packetResult{err: err}:
			case <-conn.closed:
			}
			return
		}
		packet := packetResult{data: data[:n], addr: addr}
		for !Current().Blocked(false) {
			_, changed := current()
			timer := time.NewTimer(50 * time.Millisecond)
			select {
			case conn.input <- packet:
				timer.Stop()
				goto next
			case <-conn.closed:
				timer.Stop()
				return
			case <-changed:
				timer.Stop()
			case <-timer.C:
			}
		}
	next:
	}
}

func (conn *packetConn) ReadFrom(data []byte) (int, net.Addr, error) {
	conn.readMu.Lock()
	defer conn.readMu.Unlock()
	for {
		if conn.pendingErr != nil && !Current().Blocked(false) {
			return 0, nil, conn.pendingErr
		}
		conn.mu.Lock()
		deadline := conn.readDeadline
		conn.mu.Unlock()
		wait := 50 * time.Millisecond
		if !deadline.IsZero() {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				return 0, nil, os.ErrDeadlineExceeded
			}
			if remaining < wait {
				wait = remaining
			}
		}
		timer := time.NewTimer(wait)
		_, changed := current()
		select {
		case <-conn.closed:
			timer.Stop()
			return 0, nil, net.ErrClosed
		case packet := <-conn.input:
			timer.Stop()
			if packet.err != nil {
				conn.pendingErr = packet.err
				continue
			}
			if !Current().Blocked(false) {
				return copy(data, packet.data), packet.addr, nil
			}
		case <-conn.wake:
			timer.Stop()
		case <-changed:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (conn *packetConn) WriteTo(data []byte, addr net.Addr) (int, error) {
	state := Current()
	delay := state.DelayMS
	if state.StallEveryMS > 0 && state.StallMS > 0 && time.Now().UnixMilli()%int64(state.StallEveryMS) < int64(state.StallMS) {
		delay += state.StallMS
	}
	readyAt := time.Now().Add(time.Duration(max(delay, 0)) * time.Millisecond)
	for {
		conn.mu.Lock()
		deadline := conn.writeDeadline
		conn.mu.Unlock()
		if !deadline.IsZero() && !time.Now().Before(deadline) {
			return 0, os.ErrDeadlineExceeded
		}
		select {
		case <-conn.closed:
			return 0, net.ErrClosed
		default:
		}
		if Current().Blocked(false) {
			return len(data), nil
		}
		if !time.Now().Before(readyAt) {
			return conn.PacketConn.WriteTo(data, addr)
		}
		wait := min(time.Until(readyAt), 50*time.Millisecond)
		if !deadline.IsZero() {
			wait = min(wait, time.Until(deadline))
		}
		timer := time.NewTimer(wait)
		_, changed := current()
		select {
		case <-conn.closed:
			timer.Stop()
			return 0, net.ErrClosed
		case <-conn.writeWake:
			timer.Stop()
		case <-changed:
			timer.Stop()
		case <-timer.C:
		}
	}
}
func (conn *packetConn) SetReadDeadline(deadline time.Time) error {
	conn.mu.Lock()
	conn.readDeadline = deadline
	conn.mu.Unlock()
	signal(conn.wake)
	return nil
}
func (conn *packetConn) SetWriteDeadline(deadline time.Time) error {
	conn.mu.Lock()
	conn.writeDeadline = deadline
	err := conn.PacketConn.SetWriteDeadline(deadline)
	conn.mu.Unlock()
	signal(conn.writeWake)
	return err
}
func (conn *packetConn) SetDeadline(deadline time.Time) error {
	_ = conn.SetReadDeadline(deadline)
	return conn.SetWriteDeadline(deadline)
}
func (conn *packetConn) SetReadBuffer(size int) error {
	if inner, ok := conn.PacketConn.(interface{ SetReadBuffer(int) error }); ok {
		return inner.SetReadBuffer(size)
	}
	return nil
}
func (conn *packetConn) SetWriteBuffer(size int) error {
	if inner, ok := conn.PacketConn.(interface{ SetWriteBuffer(int) error }); ok {
		return inner.SetWriteBuffer(size)
	}
	return nil
}
func (conn *packetConn) Close() error {
	var err error
	conn.closeOnce.Do(func() { close(conn.closed); err = conn.PacketConn.Close() })
	return err
}
