package holder

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"
)

// held starts a holder of cat at sock, and ends it when stop is called.
func held(t *testing.T, sock string) (stop func()) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = Run(ctx, Config{Argv: []string{"/bin/cat"}, Socket: sock, Linger: 10 * time.Millisecond})
	}()
	stop = func() { cancel(); <-done }
	t.Cleanup(stop)
	for end := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if _, err := Identify(sock); err == nil {
			return stop
		}
		if time.Now().After(end) {
			t.Fatal("no holder")
		}
	}
}

func shortSocket(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "hi")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "a.sock")
}

// A line bound to an instance reaches that instance only: a holder that replaced it at the socket takes nothing, and the old
// instance is proven gone.
func TestABoundWriteReachesItsInstanceOnly(t *testing.T) {
	sock := shortSocket(t)
	stop := held(t, sock)
	first, err := Identify(sock)
	if err != nil {
		t.Fatal(err)
	}
	rd, err := Attach(context.Background(), sock, 0) // nothing to read yet, and the instance is known
	if err != nil || rd.Instance() != first {
		t.Fatalf("attached to %v %v, want %s", rd, err, first)
	}
	for range 2 { // asked again, as after a lost reply, the instance writes it once
		if err := WriteTo(sock, first, []byte(`{"n":1}`)); err != nil {
			t.Fatal(err)
		}
	}
	if err := WriteTo(sock, first, []byte(`{"n":0}`)); err != nil {
		t.Fatal(err)
	}
	if rec, err := rd.Next(); err != nil || string(rec.Line) != `{"n":1}` || rec.ID != first {
		t.Fatalf("read %+v %v", rec, err)
	}
	if rec, err := rd.Next(); err != nil || string(rec.Line) != `{"n":0}` {
		t.Fatalf("read %s %v after the repeat", rec.Line, err)
	}
	if serves, err := ServesHere(sock, first); !serves || err != nil {
		t.Fatalf("serves %v %v", serves, err)
	}
	rd.Close()
	stop()
	if serves, err := ServesHere(sock, first); serves || err != nil {
		t.Fatalf("an ended holder serves %v %v", serves, err)
	}

	held(t, sock)
	if err := WriteTo(sock, first, []byte(`{"n":2}`)); !errors.Is(err, ErrReplaced) || errors.Is(err, ErrUnsettled) {
		t.Fatalf("a write for the replaced holder: %v", err)
	}
	if serves, err := ServesHere(sock, first); serves || err != nil {
		t.Fatalf("a replaced holder serves %v %v", serves, err)
	}
	second, err := Identify(sock)
	if err != nil || second == first {
		t.Fatalf("instance %s %v", second, err)
	}
	if err := WriteTo(sock, second, []byte(`{"n":3}`)); err != nil {
		t.Fatal(err)
	}
	rd, err = Attach(context.Background(), sock, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer rd.Close()
	if rec, err := rd.Next(); err != nil || string(rec.Line) != `{"n":3}` {
		t.Fatalf("the new holder got %s %v", rec.Line, err)
	}
}

// A request whose reply is lost is unsettled; one that could not be sent is not.
func TestAWriteWithNoReplyIsUnsettled(t *testing.T) {
	sock := shortSocket(t)
	if err := WriteTo(sock, "x", []byte(`{}`)); err == nil || errors.Is(err, ErrUnsettled) {
		t.Fatalf("a write to no holder: %v", err)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() { // takes each request and hangs up
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = c.Read(make([]byte, 1024))
			c.Close()
		}
	}()
	for _, err := range []error{Write(sock, []byte(`{}`)), WriteTo(sock, "x", []byte(`{}`))} {
		if !errors.Is(err, ErrUnsettled) {
			t.Fatalf("a write with no reply: %v", err)
		}
	}
}

// A live holder from before Identify hangs up on it, and its records told its instance: nothing proves that instance gone.
func TestAHolderThatCannotSayItsInstanceIsNotProvenGone(t *testing.T) {
	sock := shortSocket(t)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := os.WriteFile(PidFile(sock), []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
		t.Fatal(err)
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_, _ = c.Read(make([]byte, 1024))
			c.Close()
		}
	}()
	if serves, err := ServesHere(sock, "from-a-record"); serves || err == nil {
		t.Fatalf("serves %v %v, want not known", serves, err)
	}
}
