package accountsrv

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

// NS is the protected store's folder of this home's account grant and static key. A session never reads it (sessiontoken.HiddenFolders).
const NS = sessiontoken.RelayNS

const grantName, staticName = "grant", "static"

// Kept is this home's place at the account server: the server, its cluster, and this device with its key.
type Kept struct {
	Server  string `json:"server"`
	Cluster string `json:"cluster"`
	Device  string `json:"device"`
	Key     string `json:"key"`
	Owner   bool   `json:"owner"`
	Email   string `json:"email,omitempty"` // the account's, on the machine that signed in
	Own     bool   `json:"own,omitempty"`   // this home signed in as a master: not a place a cluster it joined gave it
}

// Load is home's grant; false when it has none.
func Load(home string) (Kept, bool) {
	raw, ok := protected.New(home).Get(NS, grantName)
	if !ok {
		return Kept{}, false
	}
	var k Kept
	if json.Unmarshal([]byte(raw), &k) != nil || k.Key == "" || k.Server == "" {
		return Kept{}, false
	}
	return k, true
}

// Save keeps k as home's grant.
func Save(home string, k Kept) error {
	b, err := json.Marshal(k)
	if err != nil {
		return err
	}
	s := protected.New(home)
	if err := s.Ensure(NS); err != nil {
		return err
	}
	return s.Put(NS, grantName, string(b))
}

// Forget drops home's grant; its static key stays, so the devices that know it still reach this machine.
func Forget(home string) error { return protected.New(home).Delete(NS, grantName) }

// ForgetKey drops home's static key, for a home that is not used again.
func ForgetKey(home string) error { return protected.New(home).Delete(NS, staticName) }

var staticMu sync.Mutex

// StaticKey is home's static X25519 key, made the first time it is asked for.
func StaticKey(home string) (relay.Keypair, error) {
	staticMu.Lock()
	defer staticMu.Unlock()
	s := protected.New(home)
	if raw, ok := s.Get(NS, staticName); ok {
		var k struct{ Private, Public string }
		if json.Unmarshal([]byte(raw), &k) == nil {
			priv, e1 := base64.RawURLEncoding.DecodeString(k.Private)
			pub, e2 := base64.RawURLEncoding.DecodeString(k.Public)
			if e1 == nil && e2 == nil && len(priv) == 32 && len(pub) == 32 {
				return relay.Keypair{Private: priv, Public: pub}, nil
			}
		}
		return relay.Keypair{}, errors.New("the relay key in the protected store is unreadable")
	}
	k, err := relay.NewKeypair()
	if err != nil {
		return relay.Keypair{}, err
	}
	b, _ := json.Marshal(map[string]string{"Private": base64.RawURLEncoding.EncodeToString(k.Private),
		"Public": base64.RawURLEncoding.EncodeToString(k.Public)})
	if err := s.Ensure(NS); err != nil {
		return relay.Keypair{}, err
	}
	if err := s.Put(NS, staticName, string(b)); err != nil {
		return relay.Keypair{}, err
	}
	return k, nil
}

// Tokens hands out relay tokens for a device key, asking the account server again an hour before the one it holds expires.
type Tokens struct {
	C   *Client
	Key string

	mu  sync.Mutex
	tok string
	exp int64
}

// Get is a relay token good for an hour at least.
func (t *Tokens) Get() (string, error) { return t.Fresh(false) }

// Fresh is Get, asking the account server again when expired: the relay said the one held expired, whatever this clock says.
func (t *Tokens) Fresh(expired bool) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.tok != "" && !expired && time.Now().Add(time.Hour).Unix() < t.exp {
		return t.tok, nil
	}
	tok, exp, err := t.C.RelayToken(t.Key)
	if err != nil {
		return "", err
	}
	t.tok, t.exp = tok, exp
	return tok, nil
}

// KeepInviteLink keeps person's invite link, which carries its ticket, beside the grant, where no session reads it, so an owner reads it
// again from any window (people.list).
func KeepInviteLink(home, person, link string) error {
	return protected.New(home).Put(NS, inviteName(person), link)
}

// InviteLink is person's kept invite link; "" when none is kept.
func InviteLink(home, person string) string {
	link, _ := protected.New(home).Get(NS, inviteName(person))
	return link
}

// ForgetInviteLink drops person's invite link once it is spent or the person is gone.
func ForgetInviteLink(home, person string) error {
	return protected.New(home).Delete(NS, inviteName(person))
}

func inviteName(person string) string { return "invite-" + person }
