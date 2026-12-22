package hlclient

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestRelayDeviceRemovalRequiresAnUnknownDeviceKey(t *testing.T) {
	for _, scenario := range []struct {
		name, signal, code string
		status             int
		refresh, unpaired  bool
	}{
		{name: "blocked reconnect", signal: "removed", status: http.StatusUnauthorized, code: "unauthorized", refresh: true, unpaired: true},
		{name: "blocked websocket", signal: "close", status: http.StatusUnauthorized, code: "unauthorized", refresh: true, unpaired: true},
		{name: "token already gone", status: http.StatusUnauthorized, code: "unauthorized", unpaired: true},
		{name: "suspension", signal: "removed", status: http.StatusForbidden, code: "suspended", refresh: true},
		{name: "account server unavailable", signal: "close", status: http.StatusServiceUnavailable, code: "unavailable", refresh: true},
		{name: "other relay refusal", signal: "forbidden", status: http.StatusUnauthorized, code: "unauthorized"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var calls atomic.Int32
			mux := http.NewServeMux()
			mux.HandleFunc("/v1/relay-token", func(w http.ResponseWriter, _ *http.Request) {
				if calls.Add(1) == 1 && scenario.signal != "" {
					fmt.Fprintf(w, `{"token":"fixture","expires_at":%d}`, time.Now().Add(24*time.Hour).Unix())
					return
				}
				w.WriteHeader(scenario.status)
				fmt.Fprintf(w, `{"error":%q}`, scenario.code)
			})
			mux.HandleFunc("/v1/relay", func(w http.ResponseWriter, req *http.Request) {
				if scenario.signal != "close" {
					w.WriteHeader(http.StatusForbidden)
					fmt.Fprintf(w, `{"error":%q}`, scenario.signal)
					return
				}
				upgrader := websocket.Upgrader{}
				ws, err := upgrader.Upgrade(w, req, nil)
				if err == nil {
					defer ws.Close()
					_ = ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(4003, "removed"), time.Now().Add(time.Second))
				}
			})
			server := httptest.NewServer(mux)
			defer server.Close()
			tokens := &accountsrv.Tokens{C: accountsrv.New(server.URL), Key: "fixture"}
			dialer := &DeviceRelay{Dialer: &relay.Dialer{Base: server.URL, Token: tokens.Get,
				Keys: func() [][]byte { return [][]byte{[]byte("owner")} }}, tokens: tokens}
			defer dialer.Close()
			conn, err := dialer.DialContext(t.Context(), "tcp", "master")
			if conn != nil || err == nil || rpc.IsUnpaired(err) != scenario.unpaired {
				t.Fatalf("dial = %v, %v; want unpaired = %v", conn, err, scenario.unpaired)
			}
			want := int32(1)
			if scenario.refresh {
				want++
			}
			if got := calls.Load(); got != want {
				t.Fatalf("%d token requests, want %d", got, want)
			}
		})
	}
}
