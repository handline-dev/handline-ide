package runner

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestRemovedDoorRefusesEveryPageAndAttributesOnlyTheRemovedPairing(t *testing.T) {
	const pairing = "fixture-pairing"
	recent := time.Now().Unix()
	for _, removal := range []struct {
		name string
		at   int64
	}{
		{"master attribution", recent},
		{"bare refusal", 0},
		{"expired attribution", time.Unix(recent, 0).Add(-devices.RemovalRetention).Unix()},
	} {
		t.Run(removal.name, func(t *testing.T) {
			refusal := rpc.UnpairedError()
			if removal.at != 0 {
				refusal.Data["removed"], refusal.Data["by"], refusal.Data["at"] = true, "Alex", removal.at
				refusal.Data["extra"] = "master-only detail"
			}
			upgrader := websocket.Upgrader{}
			master := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				ws, err := upgrader.Upgrade(w, req, nil)
				if err != nil {
					return
				}
				defer ws.Close()
				rpc.RefuseUnpaired(rpc.NewWSTransport(ws), time.Second, pairing, time.Now().Add(time.Minute), refusal)
			}))
			defer master.Close()

			retiring, proceed := make(chan struct{}), make(chan struct{})
			runner, err := Start(Config{
				Home: t.TempDir(), Master: joined.Master{Addrs: []string{strings.TrimPrefix(master.URL, "http://")}, Token: pairing},
				Term: &fakeTerm{}, Tokens: &fakeTokens{}, Auth: fakeAuth{},
				Log: func(format string, _ ...any) {
					if strings.Contains(format, "this runner stops dialling it") {
						close(retiring)
						<-proceed
					}
				},
			})
			if err != nil {
				t.Fatal(err)
			}
			defer runner.Close()
			defer close(proceed)
			select {
			case <-retiring:
			case <-time.After(5 * time.Second):
				t.Fatal("the runner did not retire")
			}

			for _, page := range []struct {
				name, method string
				params       map[string]any
				paired       bool
			}{
				{"paired hello", "hello", map[string]any{"token": pairing}, true},
				{"wrong token", "hello", map[string]any{"token": "fixture-pairinh"}, false},
				{"missing token", "hello", nil, false},
				{"other method", "status", map[string]any{"token": pairing}, false},
			} {
				t.Run(page.name, func(t *testing.T) {
					data := removedDoorReply(t, runner, page.method, page.params)
					if page.paired && removal.at == recent {
						if data["removed"] != true || data["by"] != "Alex" || data["at"] != float64(recent) {
							t.Fatalf("removal facts did not reach the paired page: %v", data)
						}
					} else if data["removed"] != nil || data["by"] != nil || data["at"] != nil {
						t.Fatalf("expected a bare refusal: %v", data)
					}
					if _, exists := data["extra"]; exists {
						t.Fatalf("master-only detail reached the page: %v", data)
					}
				})
			}
		})
	}
}

func removedDoorReply(t *testing.T, runner *Runner, method string, params map[string]any) map[string]any {
	t.Helper()
	dialer := websocket.Dialer{HandshakeTimeout: time.Second, NetDialContext: func(context.Context, string, string) (net.Conn, error) {
		page, door := net.Pipe()
		go runner.serveRelayConn(door)
		return page, nil
	}}
	ws, response, err := dialer.Dial("ws://loopback/rpc", http.Header{"Origin": {"https://app.example"}})
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetWriteDeadline(time.Now().Add(time.Second))
	_ = ws.SetReadDeadline(time.Now().Add(time.Second))
	if err := ws.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params}); err != nil {
		t.Fatal(err)
	}
	var reply struct {
		ID    int
		Error struct {
			Code int
			Data map[string]any
		}
	}
	if err := ws.ReadJSON(&reply); err != nil {
		t.Fatal(err)
	}
	if reply.ID != 1 || reply.Error.Code != rpc.RefusedCode || reply.Error.Data["gate"] != "unpaired" {
		t.Fatalf("expected an unpaired refusal: %+v", reply)
	}
	return reply.Error.Data
}
