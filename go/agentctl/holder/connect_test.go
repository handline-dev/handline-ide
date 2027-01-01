package holder_test

import (
	"bufio"
	"context"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/agentctl/holder/holdertest"
)

// A holder from before Attach is proven one: it is read by Open and takes a plain write.
func TestConnectProvesAHolderFromBeforeAttach(t *testing.T) {
	sock := holder.ShortSocket(t)
	holdertest.Start(t, sock, holdertest.Old)
	rd, legacy, err := holder.Connect(context.Background(), sock, 0)
	if err != nil || !legacy || rd.Instance() != "" || rd.Node() != "" {
		t.Fatalf("connected %+v legacy %v: %v", rd, legacy, err)
	}
	defer rd.Close()
	if rec, err := rd.Next(); err != nil || rec.Seq != 1 {
		t.Fatalf("read %+v %v", rec, err)
	}
	if err := holder.Write(sock, []byte(`{}`)); err != nil {
		t.Fatal(err)
	}
}

// A current holder is attached to, and is never called an old one.
func TestConnectAttachesToACurrentHolder(t *testing.T) {
	sock := holder.ShortSocket(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = holder.Run(ctx, holder.Config{Argv: []string{"/bin/cat"}, Socket: sock, Linger: 10 * time.Millisecond})
	}()
	t.Cleanup(func() { cancel(); <-done })
	for end := time.Now().Add(5 * time.Second); !holder.Alive(sock); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("no holder")
		}
	}
	rd, legacy, err := holder.Connect(ctx, sock, 0)
	if err != nil || legacy || rd.Instance() == "" || rd.Node() != "" {
		t.Fatalf("connected %+v legacy %v: %v", rd, legacy, err)
	}
	rd.Close()
}

// No other failed Attach proves anything, though Open may work.
func TestConnectProvesNothingFromAnotherFailedAttach(t *testing.T) {
	for _, kind := range []string{holdertest.Ending, holdertest.Replaced, holdertest.Partial, holdertest.Slow} {
		t.Run(kind, func(t *testing.T) {
			sock := holder.ShortSocket(t)
			holdertest.Start(t, sock, kind)
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			if rd, legacy, err := holder.Connect(ctx, sock, 0); err == nil || legacy || rd != nil {
				t.Fatalf("connected %+v legacy %v: %v", rd, legacy, err)
			}
		})
	}
}

// A socket this program serves is a relay's, and one with no live process named proves nothing either.
func TestConnectProvesNothingWithoutAnotherProcessToName(t *testing.T) {
	for name, pid := range map[string]string{"own": strconv.Itoa(os.Getpid()), "none": "", "gone": "999999999"} {
		t.Run(name, func(t *testing.T) {
			sock := holder.ShortSocket(t)
			ln, err := net.Listen("unix", sock)
			if err != nil {
				t.Fatal(err)
			}
			defer ln.Close()
			if err := os.WriteFile(holder.PidFile(sock), []byte(pid), 0o600); err != nil {
				t.Fatal(err)
			}
			go func() { // closes each request after reading it, with no byte
				for {
					c, err := ln.Accept()
					if err != nil {
						return
					}
					_, _ = bufio.NewReader(c).ReadString('\n')
					c.Close()
				}
			}()
			if rd, legacy, err := holder.Connect(context.Background(), sock, 0); err == nil || legacy || rd != nil {
				t.Fatalf("connected %+v legacy %v: %v", rd, legacy, err)
			}
		})
	}
}
