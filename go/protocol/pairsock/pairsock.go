// Package pairsock connects a client to a test daemon with no socket file, since a sandbox may refuse every bind:
// each connection is a socketpair, made in process or sent by a child over a unix socket it inherited.
package pairsock

import (
	"net"
	"os"

	"golang.org/x/sys/unix"
)

// FileConn is the connection on fd, which it takes over.
func FileConn(fd int) (net.Conn, error) {
	f := os.NewFile(uintptr(fd), "socketpair")
	defer f.Close()
	return net.FileConn(f)
}

// DialOver is a child's dial: a fresh socketpair, one end sent over ctl to the pairsocktest.Listener whose Control it inherited.
// That end is closed only once the listener says it holds it: macOS can drop a descriptor whose sender closed it in
// flight.
func DialOver(ctl *net.UnixConn) func() (net.Conn, error) {
	return func() (net.Conn, error) {
		fds, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM, 0)
		if err != nil {
			return nil, err
		}
		defer unix.Close(fds[1])
		_, _, err = ctl.WriteMsgUnix([]byte{0}, unix.UnixRights(fds[1]), nil)
		if err == nil {
			_, err = ctl.Read(make([]byte, 1))
		}
		if err != nil {
			unix.Close(fds[0])
			return nil, err
		}
		return FileConn(fds[0])
	}
}
