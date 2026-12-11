package runner

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/protocol/rpc"
)

// relayMaster is a master's end of a link that answers device.relay: place by the call's renew, which it keeps in renews.
type relayMaster struct {
	place   func(renew bool) map[string]any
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
	answer, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": call.ID, "result": map[string]any{"relay": m.place(call.Params.Renew)}})
	m.answers <- answer
	return err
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
			(&Runner{cfg: Config{Home: home, Log: t.Logf}}).placeOnRelay(l)
			close(m.answers)
			<-ended
			k, _ := accountsrv.Load(home)
			if !slices.Equal(m.renews, c.renews) || k.Device != c.device || k.Key != c.key {
				t.Fatalf("asked with renew %v, kept %s %s", m.renews, k.Device, k.Key)
			}
		})
	}
}
