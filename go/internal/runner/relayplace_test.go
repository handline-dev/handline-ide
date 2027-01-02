package runner

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/protocol/rpc"
)

// relayMaster is a master's end of a link that answers device.relay: place by the call's renew, which it keeps in renews, or the error
// refuse gives the call, counted from 1.
type relayMaster struct {
	place   func(renew bool) map[string]any
	refuse  func(call int) *rpc.Error
	renews  []bool
	answers chan []byte
}

func (m *relayMaster) ReadMessage(time.Duration) ([]byte, error) {
	if b, ok := <-m.answers; ok {
		return b, nil
	}
	return nil, errors.New("hung up")
}

func (m *relayMaster) WriteMessage(b []byte) error {
	var call struct {
		ID     string `json:"id"`
		Params struct {
			Renew bool `json:"renew"`
		} `json:"params"`
	}
	if err := json.Unmarshal(b, &call); err != nil {
		return err
	}
	m.renews = append(m.renews, call.Params.Renew)
	reply := map[string]any{"jsonrpc": "2.0", "id": call.ID}
	if e := m.refusal(); e != nil {
		reply["error"] = map[string]any{"code": e.RPCCode, "message": e.Message}
	} else {
		reply["result"] = map[string]any{"relay": m.place(call.Params.Renew)}
	}
	answer, err := json.Marshal(reply)
	m.answers <- answer
	return err
}

func (m *relayMaster) refusal() *rpc.Error {
	if m.refuse == nil {
		return nil
	}
	return m.refuse(len(m.renews))
}

func (m *relayMaster) Pending() bool { return false }

// A home that keeps another master's key asks this one for a key of its own, once; one that keeps this master's asks for none.
func TestARunnerThatKeepsAnotherMastersRelayKeyAsksForItsOwn(t *testing.T) {
	const server = "https://account.test"
	place := func(device, key string) map[string]any {
		p := map[string]any{"server": server, "device": device}
		if key != "" {
			p["key"] = key
		}
		return p
	}
	for _, c := range []struct {
		name         string
		first, again map[string]any
		renews       []bool
		device, key  string // kept at the end
	}{
		{"this master's", place("d1", ""), nil, []bool{false}, "d1", "k1"},
		{"another's", place("d2", ""), place("d2", "k2"), []bool{false, true}, "d2", "k2"},
		{"another's, the key answered at once", place("d2", "k2"), nil, []bool{false}, "d2", "k2"},
		{"still no key", place("d2", ""), place("d2", ""), []bool{false, true}, "d1", "k1"},
		{"a master not signed in", nil, nil, []bool{false}, "d1", "k1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("HANDLINE_AGENT", "") // the daemon writes the protected store; an agent running this test may not
			t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
			home := t.TempDir()
			if err := accountsrv.Save(home, accountsrv.Kept{Server: server, Device: "d1", Key: "k1"}); err != nil {
				t.Fatal(err)
			}
			m := &relayMaster{answers: make(chan []byte, 4), place: func(renew bool) map[string]any {
				if renew {
					return c.again
				}
				return c.first
			}}
			l := rpc.NewLink(m, nil)
			ended := make(chan struct{})
			go func() {
				defer close(ended)
				_ = l.Run(time.Minute) // ends when the master hangs up
			}()
			over := make(chan struct{})
			if c.first == nil {
				close(over) // it would ask again until then
			}
			(&Runner{cfg: Config{Home: home, Log: t.Logf, Waits: Waits{AskPlace: time.Hour}}}).placeOnRelay(l, over)
			close(m.answers)
			<-ended
			k, _ := accountsrv.Load(home)
			if !slices.Equal(m.renews, c.renews) || k.Device != c.device || k.Key != c.key {
				t.Fatalf("asked with renew %v, kept %s %s", m.renews, k.Device, k.Key)
			}
		})
	}
}

// A machine whose sign-out the server has yet to take asks for no place, which it could not keep; once that is done it does.
func TestARunnerFinishesASignOutBeforeItAsksForAPlace(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "") // the daemon writes the protected store; an agent running this test may not
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) }))
	defer srv.Close()
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	defer down.Close()
	for _, c := range []struct {
		server string
		renews []bool
		device string
	}{{down.URL, nil, ""}, {srv.URL, []bool{true}, "d2"}} {
		if err := accountsrv.Forget(home); err != nil {
			t.Fatal(err)
		}
		if err := accountsrv.Save(home, accountsrv.Kept{Server: c.server, Device: "d1", Key: "k1"}); err != nil {
			t.Fatal(err)
		}
		if _, err := accountsrv.SignOut(home); err != nil {
			t.Fatal(err)
		}
		m := &relayMaster{answers: make(chan []byte, 4), place: func(bool) map[string]any {
			return map[string]any{"server": c.server, "device": "d2", "key": "k2"}
		}}
		l := rpc.NewLink(m, nil)
		ended := make(chan struct{})
		go func() {
			defer close(ended)
			_ = l.Run(time.Minute) // ends when the master hangs up
		}()
		over := make(chan struct{})
		if c.renews == nil {
			close(over) // it would ask again until then
		}
		(&Runner{cfg: Config{Home: home, Log: t.Logf, Waits: Waits{AskPlace: time.Hour}}}).placeOnRelay(l, over)
		close(m.answers)
		<-ended
		k, _ := accountsrv.Load(home)
		if !slices.Equal(m.renews, c.renews) || k.Device != c.device {
			t.Fatalf("asked with renew %v, kept %q", m.renews, k.Device)
		}
	}
}

// A runner with no place on the relay asks again until it is answered one or its link ends, saying a failure once; a master from before
// the relay is asked once.
func TestARunnerAsksForItsPlaceOnTheRelayUntilItHasOne(t *testing.T) {
	down := &rpc.Error{RPCCode: rpc.Internal, Message: "down"}
	for _, c := range []struct {
		name   string
		refuse func(call int) *rpc.Error
		signed int // the call from which the master is signed in
		ends   int // the call after which the link ends; 0 never
		calls  int
		logged int
	}{
		{"an error twice, no sign-in, then a place", func(n int) *rpc.Error {
			if n <= 2 {
				return down
			}
			return nil
		}, 4, 0, 4, 1},
		{"never one", func(int) *rpc.Error { return down }, 0, 3, 3, 1},
		{"a master from before the relay", func(int) *rpc.Error { return &rpc.Error{RPCCode: rpc.NoSuchMethod} }, 0, 0, 1, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv("HANDLINE_AGENT", "") // the daemon writes the protected store; an agent running this test may not
			t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
			m, over := &relayMaster{answers: make(chan []byte, 4)}, make(chan struct{})
			m.refuse = func(n int) *rpc.Error {
				if n == c.ends {
					close(over)
				}
				return c.refuse(n)
			}
			m.place = func(bool) map[string]any {
				if len(m.renews) < c.signed {
					return nil
				}
				return map[string]any{"server": "https://account.test", "device": "d1", "key": "k1"}
			}
			l := rpc.NewLink(m, nil)
			ended, done := make(chan struct{}), make(chan struct{})
			go func() {
				defer close(ended)
				_ = l.Run(time.Minute) // ends when the master hangs up
			}()
			logged := 0
			r := &Runner{cfg: Config{Home: t.TempDir(), Log: func(string, ...any) { logged++ }, Waits: Waits{AskPlace: 50 * time.Millisecond}}}
			go func() {
				defer close(done)
				r.placeOnRelay(l, over)
			}()
			select {
			case <-done:
			case <-time.After(10 * time.Second):
				t.Fatal("it still asks")
			}
			close(m.answers)
			<-ended
			if len(m.renews) != c.calls || logged != c.logged {
				t.Fatalf("asked %d times, want %d; logged %d, want %d", len(m.renews), c.calls, logged, c.logged)
			}
		})
	}
}
