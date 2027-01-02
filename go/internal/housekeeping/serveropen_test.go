package housekeeping

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/handline/handline/go/scheduler/procload"
)

func TestOpenRecordedServerChecksTheTreeAndListener(t *testing.T) {
	for _, test := range []struct {
		name          string
		address       string
		foreign       string
		worker        bool
		before, after func([]procload.Listener, []procload.Raw) ([]procload.Listener, []procload.Raw)
		status        int
	}{
		{name: "present"},
		{name: "listener gone", before: func(_ []procload.Listener, rows []procload.Raw) ([]procload.Listener, []procload.Raw) {
			return nil, rows
		}, status: 410},
		{name: "pid reused", before: func(sockets []procload.Listener, rows []procload.Raw) ([]procload.Listener, []procload.Raw) {
			rows[0].Start++
			return sockets, rows
		}, status: 410},
		{name: "top gone", before: func(sockets []procload.Listener, _ []procload.Raw) ([]procload.Listener, []procload.Raw) {
			return sockets, nil
		}, status: 410},
		{name: "listener replaced", after: func(sockets []procload.Listener, rows []procload.Raw) ([]procload.Listener, []procload.Raw) {
			sockets[0].PID = 222
			return sockets, rows
		}, status: 409},
		{name: "foreign same agent", after: func(sockets []procload.Listener, rows []procload.Raw) ([]procload.Listener, []procload.Raw) {
			return append(sockets, procload.Listener{PID: 222, Addr: sockets[0].Addr, Port: sockets[0].Port}), rows
		}, status: 409},
		{name: "foreign wildcard below specific", foreign: "0.0.0.0"},
		{name: "foreign specific above wildcard", address: "0.0.0.0", foreign: "127.0.0.1", status: 409},
		{name: "forked worker", worker: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer server.Close()
			port := server.Addr().(*net.TCPAddr).Port
			address := test.address
			if address == "" {
				address = "127.0.0.1"
			}
			reads := 0
			cleaner := &Orphans{Processes: func() ([]procload.Proc, bool) {
				return []procload.Proc{{PID: 111, PPID: 1, Start: 42, Agent: "a1", Mine: true}}, true
			}}
			cleaner.ReadNetwork = func(context.Context) ([]procload.Listener, []procload.Raw, error) {
				reads++
				sockets := []procload.Listener{{PID: 111, Addr: address, Port: port}}
				rows := []procload.Raw{{PID: 111, PPID: 1, Start: 42}, {PID: 222, PPID: 1, Start: 43}}
				if test.worker {
					sockets[0].PID = 333
					rows = append(rows, procload.Raw{PID: 333, PPID: 111, Start: 44})
				}
				if reads == 2 && test.foreign != "" {
					sockets = append(sockets, procload.Listener{PID: 222, Addr: test.foreign, Port: port})
				}
				if reads == 1 && test.before != nil {
					sockets, rows = test.before(sockets, rows)
				}
				if reads == 2 && test.after != nil {
					sockets, rows = test.after(sockets, rows)
				}
				return sockets, rows, nil
			}
			conn, err := cleaner.OpenServer(context.Background(), "111.42", address, port)
			if test.status == 0 {
				if err != nil {
					t.Fatal(err)
				}
				conn.Close()
				return
			}
			var refusal *OpenError
			if !errors.As(err, &refusal) || refusal.Status != test.status || conn != nil {
				t.Fatalf("connection=%v error=%v", conn, err)
			}
			if test.status == 410 {
				if err := server.(*net.TCPListener).SetDeadline(time.Now().Add(50 * time.Millisecond)); err != nil {
					t.Fatal(err)
				}
				if accepted, err := server.Accept(); err == nil {
					accepted.Close()
					t.Fatal("dialled after precheck failed")
				}
			}
		})
	}
}

func TestRunningServerAddressValidation(t *testing.T) {
	cleaner := &Orphans{}
	for _, address := range []string{"localhost", "fe80::1", "127.0.0.1%zone"} {
		_, err := cleaner.OpenServer(context.Background(), "1.2", address, 10)
		var refusal *OpenError
		if !errors.As(err, &refusal) || refusal.Status != 400 {
			t.Fatalf("%s: %v", address, err)
		}
	}
}

func TestRecordedServerRejectsReparentedChild(t *testing.T) {
	tree := []procload.Proc{{PID: 111, Start: 42}, {PID: 333, PPID: 111, Start: 44}}
	rows := []procload.Raw{{PID: 111, PPID: 1, Start: 42}, {PID: 333, PPID: 1, Start: 44}}
	sockets := []procload.Listener{{PID: 333, Addr: "127.0.0.1", Port: 1234}}
	if ownsListener(tree, rows, sockets, net.ParseIP("127.0.0.1"), 1234) {
		t.Fatal("accepted a listener whose process left the selected tree")
	}
}

func TestRecordedServerUsesFreshOperatingSystemReads(t *testing.T) {
	if _, err := exec.LookPath("lsof"); err != nil {
		t.Skip("lsof is unavailable")
	}
	server, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()
	_, rows, err := procload.FreshNetwork(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var current procload.Raw
	for _, row := range rows {
		if row.PID == os.Getpid() {
			current = row
			break
		}
	}
	if current.PID == 0 {
		t.Fatal("test process was not in the fresh read")
	}
	cleaner := &Orphans{Processes: func() ([]procload.Proc, bool) {
		return []procload.Proc{{PID: current.PID, PPID: current.PPID, Start: current.Start, Agent: "a1", Mine: true}}, true
	}}
	id := (Thing{Procs: []procload.Proc{{PID: current.PID, Start: current.Start}}}).ID()
	conn, err := cleaner.OpenServer(context.Background(), id, "127.0.0.1", server.Addr().(*net.TCPAddr).Port)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}

func TestFreshReadDoesNotJoinAReadStartedBeforeConnection(t *testing.T) {
	started := make(chan struct{}, 2)
	release := make(chan struct{})
	cleaner := &Orphans{ReadNetwork: func(context.Context) ([]procload.Listener, []procload.Raw, error) {
		started <- struct{}{}
		<-release
		return nil, nil, nil
	}}
	first := make(chan error, 1)
	go func() { _, _, err := cleaner.networkAfter(context.Background(), time.Now()); first <- err }()
	<-started
	boundary := time.Now()
	second := make(chan error, 1)
	go func() { _, _, err := cleaner.networkAfter(context.Background(), boundary); second <- err }()
	select {
	case <-started:
	case <-time.After(time.Second):
		close(release)
		t.Fatal("post-connect check reused the earlier read")
	}
	close(release)
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := <-second; err != nil {
		t.Fatal(err)
	}
}

func TestFreshReadRefusesAnExpiredCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	close(done)
	cleaner := &Orphans{fresh: &networkRead{started: time.Now(), done: done}}
	for range 100 {
		if _, _, err := cleaner.networkAfter(ctx, time.Time{}); !errors.Is(err, context.Canceled) {
			t.Fatalf("expired caller received a read: %v", err)
		}
	}
}

func TestRecordedServerCannotDialANonlocalAddress(t *testing.T) {
	cleaner := &Orphans{Processes: func() ([]procload.Proc, bool) {
		return []procload.Proc{{PID: 111, PPID: 1, Start: 42, Agent: "a1", Mine: true}}, true
	},
		ReadNetwork: func(context.Context) ([]procload.Listener, []procload.Raw, error) {
			return []procload.Listener{{PID: 111, Addr: "192.0.2.1", Port: 43210}}, []procload.Raw{{PID: 111, PPID: 1, Start: 42}}, nil
		}}
	conn, err := cleaner.OpenServer(context.Background(), "111.42", "192.0.2.1", 43210)
	if conn != nil {
		conn.Close()
		t.Fatal("connected to a nonlocal address")
	}
	var refusal *OpenError
	if !errors.As(err, &refusal) || refusal.Status != 502 {
		t.Fatalf("error=%v", err)
	}
}
