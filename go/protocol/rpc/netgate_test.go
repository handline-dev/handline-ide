package rpc

import (
	"bufio"
	"errors"
	"io"
	"net"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/storetest"
)

var errUnread = errors.New("database is locked")

// unreadNet cannot read its devices: at the gate (Know) when atGate, else at the hello's login.
type unreadNet struct{ atGate bool }

func (g unreadNet) Know(string) (bool, error) {
	if g.atGate {
		return false, errUnread
	}
	return true, nil
}
func (unreadNet) Login(string, string, func()) (string, string, string, func(), bool, error) {
	return "", "", "", nil, false, errUnread
}
func (unreadNet) Live(string) bool  { return true }
func (unreadNet) Owner(string) bool { return false }

// A client takes the unpaired refusal as its device removed, so a devices read that fails never answers with it: the gate closes the
// connection with no reply, and a hello's login answers a plain internal error, which says nothing of the token, and closes it.
func TestADevicesReadErrorIsNeverTheUnpairedRefusal(t *testing.T) {
	hello := `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"token":"t1"}}`
	for _, atGate := range []bool{true, false} {
		srv := writeServer(t, storetest.Open(t), new(int), unreadNet{atGate: atGate})
		cl, sv := net.Pipe()
		done := make(chan struct{})
		go func() { srv.Serve(NewLineTransport(sv), 0); sv.Close(); close(done) }()
		c := &client{cl, bufio.NewReader(cl)}
		if !atGate {
			if code, _ := errOf(t, c.raw(t, hello)); code != Internal {
				t.Errorf("a hello whose login could not read its device answered %d, want internal", code)
			}
		} else {
			if err := cl.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := cl.Write([]byte(hello + "\n")); err != nil {
				t.Fatal(err)
			}
		}
		if b, err := c.r.ReadBytes('\n'); !errors.Is(err, io.EOF) {
			t.Errorf("at gate %v: got %q %v; want the connection closed", atGate, b, err)
		}
		cl.Close()
		<-done
	}

	db, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(nil, "x", 1, "network", t.Logf)
	s.DB = db
	db.Close()
	if got, err := s.deviceCaller("d1", "phone", "p2"); !errors.Is(err, errUnreadDevices) {
		t.Errorf("a person read error: %+v %v", got, err)
	}
}
