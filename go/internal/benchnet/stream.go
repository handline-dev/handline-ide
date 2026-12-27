//go:build bench

package benchnet

import (
	"net"
	"os"
	"sync"
	"time"
)

type readResult struct {
	data []byte
	err  error
}
type connection struct {
	net.Conn
	relay                       bool
	readMu, writeMu             sync.Mutex
	mu                          sync.Mutex
	readDeadline, writeDeadline time.Time
	readWake, writeWake         chan struct{}
	closed                      chan struct{}
	closeOnce                   sync.Once
	input                       chan readResult
	pending                     []byte
	pendingErr                  error
}

func Wrap(inner net.Conn, relay bool) net.Conn {
	conn := &connection{Conn: inner, relay: relay, readWake: make(chan struct{}, 1), writeWake: make(chan struct{}, 1), closed: make(chan struct{}), input: make(chan readResult, 1)}
	go conn.pump()
	return conn
}

func (conn *connection) pump() {
	for {
		data := make([]byte, 32*1024)
		n, err := conn.Conn.Read(data)
		select {
		case conn.input <- readResult{data: data[:n], err: err}:
		case <-conn.closed:
			return
		}
		if err != nil {
			return
		}
	}
}

func (conn *connection) deadline(read bool) time.Time {
	conn.mu.Lock()
	defer conn.mu.Unlock()
	if read {
		return conn.readDeadline
	}
	return conn.writeDeadline
}

func (conn *connection) wait(read bool, input <-chan readResult) (readResult, bool, error) {
	deadline := conn.deadline(read)
	wait := 50 * time.Millisecond
	if !deadline.IsZero() {
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return readResult{}, false, os.ErrDeadlineExceeded
		}
		if remaining < wait {
			wait = remaining
		}
	}
	wake := conn.writeWake
	if read {
		wake = conn.readWake
	}
	_, changed := current()
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-conn.closed:
		return readResult{}, false, net.ErrClosed
	case value := <-input:
		return value, true, nil
	case <-wake:
		return readResult{}, false, nil
	case <-changed:
		return readResult{}, false, nil
	case <-timer.C:
		return readResult{}, false, nil
	}
}

func (conn *connection) Read(data []byte) (int, error) {
	conn.readMu.Lock()
	defer conn.readMu.Unlock()
	if len(data) == 0 {
		return 0, nil
	}
	for {
		select {
		case <-conn.closed:
			return 0, net.ErrClosed
		default:
		}
		if !conn.deadline(true).IsZero() && !time.Now().Before(conn.deadline(true)) {
			return 0, os.ErrDeadlineExceeded
		}
		if !Current().Blocked(conn.relay) {
			if len(conn.pending) != 0 {
				n := copy(data, conn.pending)
				conn.pending = conn.pending[n:]
				return n, nil
			}
			if conn.pendingErr != nil {
				return 0, conn.pendingErr
			}
		}
		var input <-chan readResult
		if len(conn.pending) == 0 && conn.pendingErr == nil {
			input = conn.input
		}
		result, received, err := conn.wait(true, input)
		if err != nil {
			return 0, err
		}
		if received {
			conn.pending, conn.pendingErr = result.data, result.err
		}
	}
}

// A write already inside the kernel when a fault starts completes under its original connection semantics.
func (conn *connection) Write(data []byte) (int, error) {
	conn.writeMu.Lock()
	defer conn.writeMu.Unlock()
	state := Current()
	delay := state.DelayMS
	if state.StallEveryMS > 0 && state.StallMS > 0 && time.Now().UnixMilli()%int64(state.StallEveryMS) < int64(state.StallMS) {
		delay += state.StallMS
	}
	readyAt := time.Now().Add(time.Duration(max(delay, 0)) * time.Millisecond)
	for Current().Blocked(conn.relay) || time.Now().Before(readyAt) {
		if _, _, err := conn.wait(false, nil); err != nil {
			return 0, err
		}
	}
	select {
	case <-conn.closed:
		return 0, net.ErrClosed
	default:
	}
	if deadline := conn.deadline(false); !deadline.IsZero() && !time.Now().Before(deadline) {
		return 0, os.ErrDeadlineExceeded
	}
	n, err := conn.Conn.Write(data)
	if err != nil {
		select {
		case <-conn.closed:
			return n, net.ErrClosed
		default:
		}
	}
	return n, err
}

func signal(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}
func (conn *connection) SetReadDeadline(deadline time.Time) error {
	conn.mu.Lock()
	conn.readDeadline = deadline
	conn.mu.Unlock()
	signal(conn.readWake)
	return nil
}
func (conn *connection) SetWriteDeadline(deadline time.Time) error {
	conn.mu.Lock()
	select {
	case <-conn.closed:
		conn.mu.Unlock()
		return net.ErrClosed
	default:
	}
	conn.writeDeadline = deadline
	err := conn.Conn.SetWriteDeadline(deadline)
	conn.mu.Unlock()
	signal(conn.writeWake)
	return err
}
func (conn *connection) SetDeadline(deadline time.Time) error {
	_ = conn.SetReadDeadline(deadline)
	return conn.SetWriteDeadline(deadline)
}
func (conn *connection) Close() error {
	var err error
	conn.closeOnce.Do(func() {
		conn.mu.Lock()
		close(conn.closed)
		if park(conn.Conn, conn.relay) {
			_ = conn.Conn.SetWriteDeadline(time.Unix(1, 0))
		} else {
			err = conn.Conn.Close()
		}
		conn.mu.Unlock()
	})
	return err
}
