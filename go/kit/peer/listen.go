package peer

import (
	"context"
	"net"
	"os"
	"path/filepath"
)

// ListenPrivate binds a unix socket at path that no other user can reach at any moment: it is bound inside a folder only this user
// can enter, made 0600, then moved to path. It does not change the process's umask, which every file another goroutine makes
// meanwhile would take (a folder made at that moment can not be entered). Closing the listener removes the socket.
func ListenPrivate(path string) (net.Listener, error) {
	dir, err := os.MkdirTemp(filepath.Dir(path), ".s")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	bound := filepath.Join(dir, "s")
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", bound)
	if err != nil {
		return nil, err
	}
	un := ln.(*net.UnixListener)
	un.SetUnlinkOnClose(false)
	if err := os.Chmod(bound, 0o600); err != nil {
		un.Close()
		return nil, err
	}
	if err := os.Rename(bound, path); err != nil {
		un.Close()
		return nil, err
	}
	mine, err := os.Stat(path)
	if err != nil {
		un.Close()
		return nil, err
	}
	return &private{UnixListener: un, path: path, mine: mine}, nil
}

type private struct {
	*net.UnixListener
	path string
	mine os.FileInfo
}

// Close removes the socket unless a newer listener has replaced it at the path.
func (p *private) Close() error {
	err := p.UnixListener.Close()
	if now, serr := os.Stat(p.path); serr == nil && os.SameFile(p.mine, now) {
		os.Remove(p.path)
	}
	return err
}
