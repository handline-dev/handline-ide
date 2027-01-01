package relay

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/relay/relaytest"
)

type fakeRelay struct {
	*relaytest.Relay
	srv *httptest.Server
}

func newFakeRelay(t *testing.T) *fakeRelay {
	r := relaytest.New()
	mux := http.NewServeMux()
	mux.Handle("/v1/relay", r)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &fakeRelay{Relay: r, srv: srv}
}

func token(s string) func() (string, error) { return func() (string, error) { return s, nil } }

func renewing(s string) func(bool) (string, error) {
	return func(bool) (string, error) { return s, nil }
}

func keypair(t *testing.T) Keypair {
	k, err := NewKeypair()
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// master keeps an owner machine on r with key, serving an echo on every stream; stop ends it.
func master(t *testing.T, r *fakeRelay, device string, key Keypair) (stop func()) {
	ln := NewListener()
	quit := make(chan struct{})
	go Keep(r.srv.URL, renewing(device+":owner"), key, ln, quit, t.Logf, nil)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { _, _ = io.Copy(c, c); c.Close() }()
		}
	}()
	var once sync.Once
	stop = func() { once.Do(func() { close(quit); ln.Close() }) }
	t.Cleanup(stop)
	return stop
}

func dialer(r *fakeRelay, device string, keys ...[]byte) *Dialer {
	return &Dialer{Base: r.srv.URL, Token: token(device + ":device"), Key: Keypair{}, Keys: func() [][]byte { return keys }}
}

func dial(t *testing.T, d *Dialer) net.Conn {
	t.Helper()
	if d.Key.Public == nil {
		d.Key = keypair(t)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := d.DialContext(ctx, "", "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func echo(t *testing.T, c net.Conn, b []byte) {
	t.Helper()
	go func() { _, _ = c.Write(b) }()
	got := make([]byte, len(b))
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := io.ReadFull(c, got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, b) {
		t.Fatal("the echo differs from what was sent")
	}
}

func TestADeviceReachesItsMasterEndToEndAndTheRelaySeesOnlyCiphertext(t *testing.T) {
	r := newFakeRelay(t)
	mk := keypair(t)
	master(t, r, "m1", mk)
	d := dialer(r, "phone", mk.Public)
	c := dial(t, d)
	secret := []byte("the board says: ship it")
	echo(t, c, secret)
	big := bytes.Repeat([]byte("0123456789abcdef"), 1<<16) // 1 MiB, many transport messages
	echo(t, dial(t, d), big)
	echo(t, c, []byte("still open beside another"))
	for _, p := range r.Seen() {
		if bytes.Contains(p, []byte("ship it")) || bytes.Contains(p, []byte("0123456789abcdef")) {
			t.Fatal("the relay saw plaintext")
		}
	}
}

func TestADialRefusesAMasterWithAnotherKey(t *testing.T) {
	r := newFakeRelay(t)
	master(t, r, "m1", keypair(t))
	d := dialer(r, "phone", keypair(t).Public)
	d.Key = keypair(t)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if _, err := d.DialContext(ctx, "", ""); !errors.Is(err, ErrNoMaster) {
		t.Fatalf("got %v, want ErrNoMaster", err)
	}
}

func TestAMovedMasterIsReachedWithTheKeysTheDeviceKeeps(t *testing.T) {
	r := newFakeRelay(t)
	k1, k2 := keypair(t), keypair(t)
	stop := master(t, r, "m1", k1)
	d := dialer(r, "phone", k1.Public, k2.Public)
	c := dial(t, d)
	echo(t, c, []byte("before"))
	stop()
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("a stream outlived its master")
	}
	master(t, r, "m2", k2)
	echo(t, dial(t, d), []byte("after"))
}

// A frame the account's rate dropped ends only its stream: at its next frame, or by the sync the slow notice brings when it was the
// last; another stream of the session goes on.
func TestADroppedFrameEndsOnlyItsStream(t *testing.T) {
	r := newFakeRelay(t)
	mk := keypair(t)
	master(t, r, "m1", mk)
	d := dialer(r, "phone", mk.Public)
	beside, last, gap := dial(t, d), dial(t, d), dial(t, d)
	echo(t, beside, []byte("one"))
	echo(t, last, []byte("one"))
	echo(t, gap, []byte("one"))

	r.SlowNext()
	_, _ = last.Write([]byte("dropped"))
	ended(t, last)
	r.SlowNext()
	_, _ = gap.Write([]byte("dropped"))
	_, _ = gap.Write([]byte("after it"))
	ended(t, gap)
	echo(t, beside, []byte("still open"))
}

// A frame the master's answer lost ends that stream only: a stream it took and has not answered yet stays open.
func TestAMastersDroppedFrameLeavesAStreamItHasNotAnswered(t *testing.T) {
	r := newFakeRelay(t)
	mk := keypair(t)
	ln := NewListener()
	quit := make(chan struct{})
	t.Cleanup(func() { close(quit); ln.Close() })
	go Keep(r.srv.URL, renewing("m1:owner"), mk, ln, quit, t.Logf, nil)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				first := make([]byte, 1)
				if _, err := io.ReadFull(c, first); err != nil {
					return
				}
				if first[0] == 'd' {
					r.SlowNext()
				}
				_, _ = c.Write(first)
				_, _ = io.Copy(c, c)
			}()
		}
	}()
	d := dialer(r, "phone", mk.Public)
	waiting, answered := dial(t, d), dial(t, d)
	_, _ = answered.Write([]byte("d"))
	ended(t, answered)
	echo(t, waiting, []byte("answered at last"))
}

// ended is c ending with no byte read.
func ended(t *testing.T, c net.Conn) {
	t.Helper()
	_ = c.SetReadDeadline(time.Now().Add(5 * time.Second))
	if n, err := c.Read(make([]byte, 16)); n > 0 || err == nil || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("read %d, %v: the stream did not end", n, err)
	}
}

func TestHTTPAndAWebSocketRunOverTheRelay(t *testing.T) {
	r := newFakeRelay(t)
	mk := keypair(t)
	ln := NewListener()
	quit := make(chan struct{})
	t.Cleanup(func() { close(quit); ln.Close() })
	go Keep(r.srv.URL, renewing("m1:owner"), mk, ln, quit, t.Logf, nil)
	up := websocket.Upgrader{}
	mux := http.NewServeMux()
	mux.HandleFunc("/hi", func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, "hello over the relay") })
	mux.HandleFunc("/ws", func(w http.ResponseWriter, req *http.Request) {
		ws, err := up.Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer ws.Close()
		for {
			typ, m, err := ws.ReadMessage()
			if err != nil {
				return
			}
			_ = ws.WriteMessage(typ, m)
		}
	})
	srv := &http.Server{Handler: mux}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() { srv.Close() })

	d := dialer(r, "laptop", mk.Public)
	d.Key = keypair(t)
	client := &http.Client{Transport: &http.Transport{DialContext: d.DialContext}, Timeout: 5 * time.Second}
	resp, err := client.Get("http://master/hi")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "hello over the relay" {
		t.Fatalf("body %q", body)
	}
	wd := websocket.Dialer{NetDialContext: d.DialContext, HandshakeTimeout: 5 * time.Second}
	ws, resp, err := wd.Dial("ws://master/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	defer ws.Close()
	_ = ws.WriteMessage(websocket.TextMessage, []byte(`{"method":"hello"}`))
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, m, err := ws.ReadMessage(); err != nil || string(m) != `{"method":"hello"}` {
		t.Fatalf("got %q, %v", m, err)
	}
}

func TestProbeSeesAMasterAnsweringAndNoneAfterItLeaves(t *testing.T) {
	r := newFakeRelay(t)
	mk := keypair(t)
	stop := master(t, r, "m1", mk)
	d := dialer(r, "d1", mk.Public)
	d.Key = keypair(t)
	t.Cleanup(d.Close)
	owners, answered, err := d.Probe(context.Background(), 5*time.Second)
	if err != nil || !answered || !owners["m1"] {
		t.Fatalf("master up: %v %v %v", owners, answered, err)
	}
	stop()
	d2 := dialer(r, "d2", mk.Public)
	d2.Key = keypair(t)
	t.Cleanup(d2.Close)
	if _, answered, err := d2.Probe(context.Background(), 500*time.Millisecond); err != nil || answered {
		t.Fatalf("master gone: %v %v", answered, err)
	}
}

// rawDevice is a device on the relay that speaks frames itself, as another version of Handline would.
type rawDevice struct {
	link  *Link
	got   chan []byte
	peers chan Peer
}

func (d *rawDevice) Frame(_ string, p []byte)   { d.got <- append([]byte(nil), p...) }
func (d *rawDevice) PeerUp(p Peer)              { d.peers <- p }
func (d *rawDevice) PeerDown(string)            {}
func (d *rawDevice) Lost(string, time.Duration) {}
func newRaw(t *testing.T, r *fakeRelay, device, role string) *rawDevice {
	t.Helper()
	l, err := Dial(r.srv.URL, device+":"+role)
	if err != nil {
		t.Fatal(err)
	}
	d := &rawDevice{link: l, got: make(chan []byte, 8), peers: make(chan Peer, 8)}
	for _, peer := range l.Peers {
		d.PeerUp(peer)
	}
	l.Start(d)
	t.Cleanup(func() { l.Close() })
	return d
}

// A session mixes the ML-KEM secret into the handshake: with another secret at each end the handshake does not finish, so a session
// is closed to anyone who holds the X25519 keys alone.
func TestAHandshakeWithAnotherMLKEMSecretDoesNotFinish(t *testing.T) {
	l, d := &Endpoint{key: keypair(t)}, &Endpoint{key: keypair(t)}
	for name, listenerPSK := range map[string][]byte{"same": bytes.Repeat([]byte{1}, 32), "other": bytes.Repeat([]byte{2}, 32)} {
		ih, _ := d.handshake(l.key.Public, bytes.Repeat([]byte{1}, 32))
		m1, _, _, _ := ih.WriteMessage(nil, nil)
		rh, _ := l.handshake(nil, nil)
		if _, _, _, err := rh.ReadMessage(nil, m1); err != nil {
			t.Fatal(err)
		}
		_ = rh.SetPresharedKey(listenerPSK)
		m2, _, _, _ := rh.WriteMessage(nil, nil)
		_, cs, _, err := ih.ReadMessage(nil, m2)
		if (err == nil && cs != nil) != (name == "same") {
			t.Fatalf("%s secret: finished %v, err %v", name, cs != nil, err)
		}
	}
}

// A dialer whose pairing named the fingerprint of the master's ML-KEM key reaches it; one whose fingerprint is another's is refused, so
// a key made up on the way is not taken.
func TestAPinnedMLKEMKeyIsCheckedAgainstItsFingerprint(t *testing.T) {
	r := newFakeRelay(t)
	mk := keypair(t)
	master(t, r, "m1", mk)
	echo(t, dial(t, dialer(r, "phone", mk.MasterKey())), []byte("pinned"))

	bad := mk.MasterKey()
	bad[40] ^= 1
	d := dialer(r, "phone2", bad)
	d.Key = keypair(t)
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if _, err := d.DialContext(ctx, "", ""); !errors.Is(err, ErrNoMaster) {
		t.Fatalf("got %v, want ErrNoMaster", err)
	}
}

// A device from before the hybrid gets no session: its hello is answered that it is too old, and a dialer told the same by a master says
// so.
func TestADeviceFromBeforeTheHybridIsTold(t *testing.T) {
	r := newFakeRelay(t)
	master(t, r, "m1", keypair(t))
	old := newRaw(t, r, "old", "device")
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	ready := false
	for !ready {
		select {
		case peer := <-old.peers:
			ready = peer.Device == "m1"
		case <-deadline.C:
			t.Fatal("master did not connect")
		}
	}
	if err := old.link.Send("m1", append(header(msgHello, 7), 1, 2, 3)); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-old.got:
		if p[0] != msgOutdated || p[4] != 7 {
			t.Fatalf("answered %v", p)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no answer")
	}

	newer := newRaw(t, r, "m2", "owner") // a master that finds this dialer too old, or too new
	go func() {
		for p := range newer.got {
			if p[0] == msgKeyAsk {
				_ = newer.link.Send("phone", header(msgOutdated, uint32(p[1])<<24|uint32(p[2])<<16|uint32(p[3])<<8|uint32(p[4])))
			}
		}
	}()
	d := dialer(r, "phone", keypair(t).Public)
	d.Key = keypair(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := d.DialContext(ctx, "", ""); !errors.Is(err, ErrOutdated) {
		t.Fatalf("got %v, want ErrOutdated", err)
	}
}
