package peer

import (
	"net"
	"os"
	"path/filepath"
	"testing"
)

func TestListenPrivateServesAtThePathAt0600AndLeavesNothingBeside(t *testing.T) {
	dir, err := os.MkdirTemp("", "ls") // short: a socket path is bounded
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "d.sock")
	ln, err := ListenPrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o600 || st.Mode()&os.ModeSocket == 0 {
		t.Fatalf("the socket is %v %v", st, err)
	}
	go func() {
		if c, err := ln.Accept(); err == nil {
			c.Close()
		}
	}()
	c, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if left, _ := os.ReadDir(dir); len(left) != 1 {
		t.Fatalf("beside the socket: %v", left)
	}
	ln.Close()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("closing left the socket: %v", err)
	}
}

func TestClosingAReplacedListenerLeavesTheNewSocket(t *testing.T) {
	dir, err := os.MkdirTemp("", "ls")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "d.sock")
	old, err := ListenPrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	os.Remove(path)
	newer, err := ListenPrivate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer newer.Close()
	old.Close()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the older listener's close took the newer socket: %v", err)
	}
}
