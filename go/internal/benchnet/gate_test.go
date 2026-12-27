//go:build bench

package benchnet

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func setBenchMode(t *testing.T, file, mode string) {
	t.Helper()
	if err := os.WriteFile(file, []byte(`{"mode":"`+mode+`"}`), 0600); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(time.Second)
	for Current().Mode != mode && time.Now().Before(end) {
		time.Sleep(10 * time.Millisecond)
	}
	if Current().Mode != mode {
		t.Fatalf("mode did not become %s", mode)
	}
}

func TestStateAndGate(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HANDLINE_HOME", home)
	t.Setenv("HANDLINE_BENCH_NET", filepath.Join(home, "bench-net.json"))
	set := func(mode string) {
		t.Helper()
		data, err := json.Marshal(State{Mode: mode})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(home, "bench-net.json"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	set("offline")
	if _, err := Dial(true)(context.Background(), "tcp", "127.0.0.1:1"); !errors.Is(err, syscall.ENETUNREACH) {
		t.Fatalf("dial: %v", err)
	}
	left, right := net.Pipe()
	defer left.Close()
	defer right.Close()
	conn := Wrap(left, false)
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(50 * time.Millisecond))
	if _, err := conn.Write([]byte("lost")); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("offline write: %v", err)
	}
	_ = conn.SetWriteDeadline(time.Time{})
	go func() { _, _ = right.Write([]byte("ok")) }()
	_ = conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	data := make([]byte, 2)
	if _, err := conn.Read(data); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("offline read: %v", err)
	}
	set("relay-only")
	if !Read(filepath.Join(home, "bench-net.json")).Blocked(false) || Read(filepath.Join(home, "bench-net.json")).Blocked(true) {
		t.Fatal("relay-only did not distinguish paths")
	}
	set("online")
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if n, err := conn.Read(data); err != nil || string(data[:n]) != "ok" {
		t.Fatalf("online read: %q %v", data[:n], err)
	}
	set("offline")
	_ = conn.SetReadDeadline(time.Time{})
	closed := make(chan error, 1)
	go func() { _, err := conn.Read(data); closed <- err }()
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-closed; !errors.Is(err, net.ErrClosed) {
		t.Fatalf("close: %v", err)
	}
}

func TestOfflineReadHoldsBytesAndEOFUntilOnline(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HANDLINE_HOME", home)
	file := filepath.Join(home, "bench-net.json")
	t.Setenv("HANDLINE_BENCH_NET", file)
	set := func(mode string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(`{"mode":"`+mode+`"}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	set("offline")
	left, right := net.Pipe()
	conn := Wrap(left, false)
	defer conn.Close()
	go func() { _, _ = right.Write([]byte("hello")); _ = right.Close() }()
	read := make(chan string, 1)
	go func() {
		data := make([]byte, 5)
		n, err := conn.Read(data)
		if err != nil {
			read <- err.Error()
		} else {
			read <- string(data[:n])
		}
	}()
	select {
	case got := <-read:
		t.Fatalf("offline delivered %q", got)
	case <-time.After(100 * time.Millisecond):
	}
	set("online")
	select {
	case got := <-read:
		if got != "hello" {
			t.Fatalf("read %q", got)
		}
	case <-time.After(time.Second):
		t.Fatal("read did not resume")
	}
	data := make([]byte, 1)
	if _, err := conn.Read(data); !errors.Is(err, io.EOF) {
		t.Fatalf("EOF: %v", err)
	}
}

func TestCloseWhileCutHidesEOFUntilPathRecovers(t *testing.T) {
	file := filepath.Join(t.TempDir(), "bench-net.json")
	t.Setenv("HANDLINE_BENCH_NET", file)
	set := func(mode string) { setBenchMode(t, file, mode) }
	set("offline")
	left, right := net.Pipe()
	defer right.Close()
	conn := Wrap(left, false)
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Read(make([]byte, 1)); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("local read after close: %v", err)
	}
	_ = right.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, err := right.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("peer saw close while offline: %v", err)
	}
	set("relay-only") // A direct path is still cut.
	_ = right.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if _, err := right.Read(make([]byte, 1)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("peer saw close while relay-only: %v", err)
	}
	set("online")
	_ = right.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := right.Read(make([]byte, 1)); !errors.Is(err, io.EOF) {
		t.Fatalf("peer did not see close after recovery: %v", err)
	}
}

func TestCloseWhileCutInterruptsAnInFlightWrite(t *testing.T) {
	file := filepath.Join(t.TempDir(), "bench-net.json")
	t.Setenv("HANDLINE_BENCH_NET", file)
	set := func(mode string) { setBenchMode(t, file, mode) }
	set("online")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	left, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	peer, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	if err := left.(*net.TCPConn).SetWriteBuffer(4096); err != nil {
		t.Fatal(err)
	}
	conn := Wrap(left, false)
	result := make(chan error, 1)
	go func() { _, err := conn.Write(make([]byte, 8<<20)); result <- err }()
	select {
	case err := <-result:
		t.Fatalf("write did not block: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	set("offline")
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if !errors.Is(err, net.ErrClosed) {
			t.Fatalf("write after close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("close did not interrupt the write")
	}
	if err := conn.SetWriteDeadline(time.Time{}); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("deadline after close: %v", err)
	}
	_ = peer.SetReadDeadline(time.Now().Add(150 * time.Millisecond))
	if _, err := io.Copy(io.Discard, peer); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("peer saw close while offline: %v", err)
	}
	set("online")
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := io.Copy(io.Discard, peer); err != nil {
		t.Fatalf("peer did not see EOF after recovery: %v", err)
	}
}

func TestWriteDeadlineCanMoveEarlier(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HANDLINE_HOME", home)
	file := filepath.Join(home, "bench-net.json")
	t.Setenv("HANDLINE_BENCH_NET", file)
	set := func(mode string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(`{"mode":"`+mode+`"}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	set("offline")
	left, right := net.Pipe()
	defer right.Close()
	conn := Wrap(left, false)
	defer conn.Close()
	result := make(chan error, 1)
	go func() { _, err := conn.Write([]byte("unsent")); result <- err }()
	_ = conn.SetWriteDeadline(time.Now().Add(80 * time.Millisecond))
	select {
	case err := <-result:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("offline write: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("offline deadline did not wake write")
	}
	set("online")
	_ = right.SetReadDeadline(time.Now().Add(80 * time.Millisecond))
	if _, err := right.Read(make([]byte, 8)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("offline bytes reached peer: %v", err)
	}
	_ = conn.SetWriteDeadline(time.Time{})
	go func() { _, err := conn.Write([]byte("blocked")); result <- err }()
	_ = conn.SetWriteDeadline(time.Now().Add(80 * time.Millisecond))
	select {
	case err := <-result:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Fatalf("online write: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("online deadline did not wake write")
	}
}

func TestOfflinePacketsAreDropped(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HANDLINE_HOME", home)
	file := filepath.Join(home, "bench-net.json")
	t.Setenv("HANDLINE_BENCH_NET", file)
	set := func(mode string) { setBenchMode(t, file, mode) }
	set("offline")
	left, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	right, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer right.Close()
	conn := Packets(left)
	defer conn.Close()
	if _, err := conn.WriteTo([]byte("lost"), right.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	_ = right.SetReadDeadline(time.Now().Add(80 * time.Millisecond))
	if _, _, err := right.ReadFrom(make([]byte, 10)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("offline send: %v", err)
	}
	if _, err := right.WriteTo([]byte("lost"), conn.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(80 * time.Millisecond))
	if _, _, err := conn.ReadFrom(make([]byte, 10)); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("offline receive: %v", err)
	}
	set("online")
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := right.WriteTo([]byte("ok"), conn.LocalAddr()); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 10)
	if n, _, err := conn.ReadFrom(data); err != nil || string(data[:n]) != "ok" {
		t.Fatalf("online receive %q: %v", data[:n], err)
	}
}

func TestInstanceAndEngineShareNetworkState(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "bench-net.json")
	if err := os.WriteFile(file, []byte(`{"mode":"online"}`), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HANDLINE_BENCH_NET", file)
	t.Setenv("HANDLINE_HOME", filepath.Join(root, "home"))
	if Current().Mode != "online" {
		t.Fatal("instance is not online")
	}
	t.Setenv("HANDLINE_HOME", filepath.Join(root, "home-clusters", "engine"))
	if err := os.WriteFile(file, []byte(`{"mode":"offline"}`), 0600); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(time.Second)
	for Current().Mode != "offline" && time.Now().Before(end) {
		time.Sleep(10 * time.Millisecond)
	}
	if Current().Mode != "offline" {
		t.Fatal("engine did not see the instance fault")
	}
	t.Setenv("HANDLINE_HOME", filepath.Join(root, "home"))
	if Current().Mode != "offline" {
		t.Fatal("instance and engine read different state")
	}
}

func TestOfflinePeerDoorRejectsNewConnections(t *testing.T) {
	home := t.TempDir()
	file := filepath.Join(home, "bench-net.json")
	t.Setenv("HANDLINE_BENCH_NET", file)
	if err := os.WriteFile(file, []byte(`{"mode":"offline"}`), 0600); err != nil {
		t.Fatal(err)
	}
	inner, err := net.Listen("tcp", "[::1]:0")
	if err != nil {
		t.Skipf("IPv6 loopback unavailable: %v", err)
	}
	listener := Listen(inner)
	defer listener.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, _ := listener.Accept()
		if conn != nil {
			_ = conn.Close()
		}
	}()
	peer, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	_ = peer.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := peer.Read(make([]byte, 1)); err == nil {
		t.Fatal("offline peer was accepted")
	} else if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("offline peer was not closed")
	}
	_ = listener.Close()
	<-done
}
