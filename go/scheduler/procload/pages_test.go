package procload

import (
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
)

func TestServesPage(t *testing.T) {
	for _, test := range []struct {
		name, contentType string
		status            int
		want              bool
	}{
		{"html", "text/html; charset=utf-8", http.StatusOK, true},
		{"redirect", "text/html", http.StatusFound, true},
		{"json", "application/json", http.StatusOK, false},
		{"missing content type", "", http.StatusOK, false},
		{"error page", "text/html", http.StatusNotFound, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var requests atomic.Int32
			web := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requests.Add(1)
				if r.Method != http.MethodGet || r.URL.Path != "/" {
					t.Errorf("got %s %s", r.Method, r.URL.Path)
				}
				w.Header().Set("Content-Type", test.contentType)
				w.Header().Set("Location", "/redirected")
				w.WriteHeader(test.status)
			}))
			defer web.Close()
			addr, portText, err := net.SplitHostPort(web.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			port, err := strconv.Atoi(portText)
			if err != nil {
				t.Fatal(err)
			}
			if addr == "127.0.0.1" {
				addr = "0.0.0.0"
			}
			if got := servesPage(Server{Port: port, Addr: addr}); got != test.want || requests.Load() != 1 {
				t.Fatalf("page = %v, requests = %d, want %v and 1", got, requests.Load(), test.want)
			}
			if servesPage(Server{Port: port, Addr: "localhost"}) || servesPage(Server{Port: port, Addr: "192.0.2.1"}) {
				t.Fatal("accepted a listener outside numeric loopback")
			}
		})
	}
}

func TestPageIsProbedOnceUntilTheListenerDisappears(t *testing.T) {
	rows := []Raw{{PID: 100, PPID: 1, Start: 1}, {PID: 104, PPID: 100, Start: 5}}
	tr := tracker(&rows, nil, map[string]int{"alice": 100})
	sockets := []Listener{{104, "127.0.0.1", 5173}, {104, "127.0.0.1", 5174}}
	tr.Listen = func() ([]Listener, error) { return sockets, nil }
	var probes atomic.Int32
	tr.PageProbe = func(server Server) bool {
		probes.Add(1)
		return server.Port == 5173
	}
	for _, now := range []int64{1000, 1005, 1015} {
		if err := tr.Sample(now); err != nil {
			t.Fatal(err)
		}
		servers := tr.ServersOf("alice")
		if len(servers) != 2 || !servers[0].Page || servers[1].Page || probes.Load() != 2 {
			t.Fatalf("sample %d: servers %+v, probes %d", now, servers, probes.Load())
		}
	}
	previous := sockets
	sockets = nil
	if err := tr.Sample(1030); err != nil {
		t.Fatal(err)
	}
	sockets = previous
	if err := tr.Sample(1045); err != nil {
		t.Fatal(err)
	}
	if probes.Load() != 4 {
		t.Fatalf("got %d probes after listeners reappeared, want 4", probes.Load())
	}
}

func TestWildcardPageProbeSkipsAnotherProcessOnLoopback(t *testing.T) {
	server := Server{PID: 12, Port: 5173, Addr: "0.0.0.0"}
	sockets := []Listener{{12, "0.0.0.0", 5173}, {13, "127.0.0.1", 5173}}
	if canProbe(server, sockets) {
		t.Fatal("the probe would reach process 13")
	}
	if !canProbe(server, sockets[:1]) {
		t.Fatal("the wildcard listener is reachable over loopback")
	}
}
