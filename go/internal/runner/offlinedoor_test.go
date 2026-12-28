package runner

import (
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// offlineRunner is a runner whose master is away, serving the connections of a listener as the relay door does with no way to the master.
func offlineRunner(t *testing.T, home string, master joined.Master) (*Runner, string) {
	t.Helper()
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	if err := joined.Keep(home, master); err != nil {
		t.Fatal(err)
	}
	r := &Runner{cfg: Config{Home: home, Log: t.Logf}, stop: make(chan struct{})}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go r.serveOffline(c)
		}
	}()
	return r, ln.Addr().String()
}

func dialWS(addr string) (*websocket.Conn, error) {
	ws, resp, err := websocket.DefaultDialer.Dial("ws://"+addr+"/rpc", nil)
	if resp != nil && resp.Body != nil {
		resp.Body.Close()
	}
	return ws, err
}

type offlineApp struct {
	t  *testing.T
	ws *websocket.Conn
	id int
}

func dialOffline(t *testing.T, addr string) *offlineApp {
	t.Helper()
	ws, err := dialWS(addr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	return &offlineApp{t: t, ws: ws}
}

func (a *offlineApp) call(method string, params map[string]any) (map[string]any, *rpc.Error) {
	a.t.Helper()
	a.id++
	if err := a.ws.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": a.id, "method": method, "params": params}); err != nil {
		a.t.Fatal(err)
	}
	_ = a.ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	var reply struct {
		Result map[string]any `json:"result"`
		Error  *struct {
			Data map[string]any `json:"data"`
		} `json:"error"`
	}
	_, raw, err := a.ws.ReadMessage()
	if err != nil {
		a.t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		a.t.Fatal(err)
	}
	if reply.Error != nil {
		return nil, &rpc.Error{Data: reply.Error.Data}
	}
	return reply.Result, nil
}

// With the main computer away, a person's own machine (not shared, holding only their store's copy) answers the app's chat read from that
// copy with its age; every other call is told the main computer is offline; the master's return closes the connection.
func TestAPersonalMachineAnswersTheChatReadFromItsCopyWhileTheMasterIsAway(t *testing.T) {
	home := t.TempDir()
	copiedStore(t, home, "p2", time.Now().Add(-time.Minute))
	r, addr := offlineRunner(t, home, joined.Master{Addrs: []string{"127.0.0.1:1"}, Token: "t", Person: "p2"})
	app := dialOffline(t, addr)
	if got, err := app.call("hello", map[string]any{"client": "app", "protocol": 1}); err != nil || got["offline"] != true {
		t.Fatalf("hello %v %v", got, err)
	}
	got, err := app.call("chat.page", map[string]any{"agent": "a1"})
	if err != nil || got["behind_s"] == nil || len(got["says"].([]any)) != 2 {
		t.Fatalf("chat.page %v %v", got, err)
	}
	if _, err := app.call("task.new", map[string]any{}); err == nil || err.Data["reason"] != "main computer offline" {
		t.Fatalf("another call: %v", err)
	}
	r.mu.Lock()
	r.link = new(rpc.Link) // the master is reached again
	r.closeOffline()
	r.mu.Unlock()
	_ = app.ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	if _, _, err := app.ws.ReadMessage(); err == nil {
		t.Fatal("the connection stayed open after the master returned")
	}
}

// A shared machine, a machine that keeps a second copy, a machine whose person is not known and one whose only copy is another person's
// are told the store is offline.
func TestAMachineThatMayNotAnswerSaysTheStoreIsOffline(t *testing.T) {
	for name, set := range map[string]struct {
		master joined.Master
		stores []string
	}{
		"shared":      {joined.Master{Person: "p2", Shared: true}, []string{"p2"}},
		"two copies":  {joined.Master{Person: "p2"}, []string{"p2", "p3"}},
		"no person":   {joined.Master{}, []string{"p2"}},
		"another one": {joined.Master{Person: "p2"}, []string{"p3"}},
		"no copy":     {joined.Master{Person: "p2"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			for _, p := range set.stores {
				copiedStore(t, home, p, time.Now())
			}
			set.master.Addrs, set.master.Token = []string{"127.0.0.1:1"}, "t"
			_, addr := offlineRunner(t, home, set.master)
			app := dialOffline(t, addr)
			if got, err := app.call("chat.page", map[string]any{"agent": "a1"}); err == nil || err.Data["reason"] != "store offline" {
				t.Fatalf("answered %v %v", got, err)
			}
		})
	}
}

// While the master is reached, the door serves nothing offline.
func TestTheOfflineDoorServesNothingWhileTheMasterIsReached(t *testing.T) {
	home := t.TempDir()
	copiedStore(t, home, "p2", time.Now())
	r, addr := offlineRunner(t, home, joined.Master{Addrs: []string{"127.0.0.1:1"}, Token: "t", Person: "p2"})
	r.mu.Lock()
	r.link = new(rpc.Link)
	r.mu.Unlock()
	if ws, err := dialWS(addr); err == nil {
		_ = ws.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, _, err := ws.ReadMessage(); err == nil {
			t.Fatal("answered with the master reached")
		}
	}
}

// What a heartbeat's answer says of the machine is kept in the joined record, and an answer that names no person leaves it as it was.
func TestAHeartbeatAnswerKeepsWhoseMachineItIs(t *testing.T) {
	home := t.TempDir()
	master := joined.Master{Addrs: []string{"127.0.0.1:1"}, Token: "t"}
	r, _ := offlineRunner(t, home, master)
	r.cfg.Master = master
	r.keepSelf(map[string]any{"person": "p2", "shared": true})
	r.keepSelf(nil)
	if got, _ := joined.Of(home); got.Person != "p2" || !got.Shared {
		t.Fatalf("kept %+v", got)
	}
	r.keepSelf(map[string]any{"person": "p2", "shared": false})
	if got, _ := joined.Of(home); got.Shared {
		t.Fatalf("still shared: %+v", got)
	}
	r.keepSelf(map[string]any{"person": "", "shared": true})
	if got, _ := joined.Of(home); got.Person != "" {
		t.Fatalf("a machine with no person keeps %+v", got)
	}
}
