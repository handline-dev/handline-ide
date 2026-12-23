package devices

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// oneCall is a client that makes one call and hangs up after its answer, which it takes when sent is nil.
type oneCall struct {
	call []byte
	got  []byte // the answer
	sent error
	seen func() // when the answer is written
	next func() // when the daemon reads on after the call: it reads ahead of answering
}

func (o *oneCall) ReadMessage(time.Duration) ([]byte, error) {
	if b := o.call; b != nil {
		o.call = nil
		return b, nil
	}
	o.next()
	return nil, errors.New("hung up")
}

func (o *oneCall) WriteMessage(b []byte) error {
	o.got = b
	o.seen()
	return o.sent
}

func (o *oneCall) Pending() bool { return false }

// A machine's old connection is open, and still its device's, while the account server is asked and until its new token is answered, and
// closes after; it closes too when the answer cannot be sent. So with a plain device another replaces.
func TestAnOldConnectionClosesOnlyAfterTheNewTokenIsAnswered(t *testing.T) {
	for _, c := range []struct {
		name, kind, node string
		sent             error
	}{
		{"machine", "mac", "n1", nil},
		{"machine, answer not sent", "mac", "n1", errors.New("gone")},
		{"replaced", "web", "", nil},
		{"replaced, answer not sent", "web", "", errors.New("gone")},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := New(NewMemStore())
			code, _ := pair(m, time.Minute)
			token, d, err := redeem(m, code, "a", c.kind, c.node, "")
			if err != nil {
				t.Fatal(err)
			}
			closed, portClosed := make(chan struct{}), make(chan struct{})
			if _, _, _, _, ok, _ := m.Login(token, "", func() { close(closed) }); !ok {
				t.Fatal("the first token did not log in")
			}
			m.Port(token, func() { close(portClosed) })
			open := func(when string) {
				t.Helper()
				select {
				case <-closed:
					t.Error("the old connection closed " + when)
				case <-portClosed:
					t.Error("the old /port connection closed " + when)
				default:
				}
				if !m.Live(d.ID) {
					t.Error("the old connection is refused " + when)
				}
			}
			asked, goOn := make(chan struct{}), make(chan struct{})
			m.Relay = &Relay{Enroll: func(Device, string, bool) (map[string]any, error) {
				close(asked)
				<-goOn
				return nil, nil
			}}
			s := rpc.NewServer(nil, "", 0, "network", t.Logf)
			s.Net = m
			Register(s, m, nil)
			code, _ = pair(m, time.Minute)
			params := map[string]any{"code": code, "name": "a", "kind": c.kind, "enc_pub": "PUB", "request_id": "r"}
			if c.node != "" {
				params["node"] = c.node
			} else {
				params["replaces"] = d.ID
			}
			call, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "device.redeem", "params": params})
			isClosed := func() {
				t.Helper()
				for _, ch := range []chan struct{}{closed, portClosed} {
					select {
					case <-ch:
					default:
						t.Error("an old connection is still open")
					}
				}
				if m.Live(d.ID) {
					t.Error("the old connection still passes")
				}
			}
			ended := make(chan struct{})
			go func() {
				defer close(ended)
				s.ServeNet(&oneCall{call: call, sent: c.sent, seen: func() { open("before the answer was sent") }, next: func() {}}, "h", rpc.RelayDoor, func() {})
			}()
			select {
			case <-asked:
			case <-ended:
				t.Fatal("the account server was not asked")
			}
			open("while the account server was asked")
			close(goOn)
			<-ended
			isClosed()
		})
	}
}

// A machine at the master's own door has its token with the account server never answering; over the relay it waits for its place there.
func TestAMachineAtTheMastersOwnDoorDoesNotWaitOnTheAccountServer(t *testing.T) {
	for _, c := range []struct {
		name, door string
		relayed    bool
	}{{"own door", "10.0.0.2", false}, {"relay", rpc.RelayDoor, true}} {
		t.Run(c.name, func(t *testing.T) {
			hang := make(chan struct{})
			t.Cleanup(func() { close(hang) })
			m := New(NewMemStore())
			m.Relay = &Relay{Enroll: func(Device, string, bool) (map[string]any, error) {
				if !c.relayed {
					<-hang
				}
				return map[string]any{"device": "acct"}, nil
			}}
			s := rpc.NewServer(nil, "", 0, "network", t.Logf)
			s.Net = m
			Register(s, m, nil)
			code, _ := pair(m, time.Minute)
			call, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "device.redeem", "params": map[string]any{
				"code": code, "name": "a", "kind": "mac", "node": "n1", "enc_pub": "PUB", "request_id": "r"}})
			o := &oneCall{call: call, seen: func() {}, next: func() {}}
			ended := make(chan struct{})
			go func() {
				defer close(ended)
				s.ServeNet(o, "h", c.door, func() {})
			}()
			select {
			case <-ended:
			case <-time.After(10 * time.Second):
				t.Fatal("the machine waits on the account server")
			}
			var answer struct {
				Result struct {
					Token string
					Relay map[string]any
				}
			}
			if err := json.Unmarshal(o.got, &answer); err != nil {
				t.Fatal(err)
			}
			if r := answer.Result; r.Token == "" || (r.Relay["device"] == "acct") != c.relayed {
				t.Fatalf("answered %s", o.got)
			}
		})
	}
}

// What closes a machine's old connections leaves the ones its new token has opened since.
func TestAMachineThatJoinsAgainKeepsItsNewConnections(t *testing.T) {
	m := New(NewMemStore())
	join := func(closeOld func(func())) string {
		t.Helper()
		code, _ := pair(m, time.Minute)
		token, _, _, _, err := m.RedeemReplacing(Redeeming{Code: code, Name: "a", Kind: "mac", Node: "n1", CloseOld: closeOld})
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	var closed []string
	if _, _, _, _, ok, _ := m.Login(join(nil), "", func() { closed = append(closed, "old") }); !ok {
		t.Fatal("the first token did not log in")
	}
	var closeAll func()
	id, _, _, _, ok, _ := m.Login(join(func(f func()) { closeAll = f }), "", func() { closed = append(closed, "new") })
	closeAll()
	if !ok || len(closed) != 1 || closed[0] != "old" || !m.Live(id) {
		t.Fatalf("logged in %v, closed %v, live %v", ok, closed, m.Live(id))
	}
}
