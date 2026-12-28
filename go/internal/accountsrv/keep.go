package accountsrv

import (
	"crypto/mldsa"
	"crypto/mlkem"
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
	Server       string `json:"server"`
	Cluster      string `json:"cluster"`
	Device       string `json:"device"`
	Key          string `json:"key"`
	Owner        bool   `json:"owner"`
	Email        string `json:"email,omitempty"`          // the account's, on the machine that signed in
	Provider     string `json:"provider,omitempty"`       // google or github, which that sign-in went through, when the server said
	Own          bool   `json:"own,omitempty"`            // this home signed in as a master: not a place a cluster it joined gave it
	AppAccountID string `json:"app_account_id,omitempty"` // the account that registered this device through the Mac app
	AppDeviceID  string `json:"app_device_id,omitempty"`  // the team's paired device, which this Mac leads as after promotion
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
func Forget(home string) error {
	return errors.Join(protected.New(home).Delete(NS, grantName), KeepLoginOwner(home, ""))
}

// ForgetKey drops home's static key, for a home that is not used again.
func ForgetKey(home string) error { return protected.New(home).Delete(NS, staticName) }

var staticMu sync.Mutex

// StaticKey is home's static key, made the first time it is asked for: X25519, and the ML-KEM-768 key a device that dials this one
// encapsulates to. A key made before the ML-KEM key keeps its X25519 key and gets one.
func StaticKey(home string) (relay.Keypair, error) {
	staticMu.Lock()
	defer staticMu.Unlock()
	s := protected.New(home)
	var k relay.Keypair
	if raw, ok := s.Get(NS, staticName); ok {
		var stored struct{ Private, Public, Kem string }
		if json.Unmarshal([]byte(raw), &stored) != nil {
			return relay.Keypair{}, errors.New("the relay key in the protected store is unreadable")
		}
		priv, e1 := base64.RawURLEncoding.DecodeString(stored.Private)
		pub, e2 := base64.RawURLEncoding.DecodeString(stored.Public)
		if e1 != nil || e2 != nil || len(priv) != 32 || len(pub) != 32 {
			return relay.Keypair{}, errors.New("the relay key in the protected store is unreadable")
		}
		k = relay.Keypair{Private: priv, Public: pub}
		if seed, err := base64.RawURLEncoding.DecodeString(stored.Kem); err == nil && stored.Kem != "" {
			if k.Kem, err = mlkem.NewDecapsulationKey768(seed); err != nil {
				return relay.Keypair{}, errors.New("the relay key in the protected store is unreadable")
			}
			return k, nil
		} else if stored.Kem != "" {
			return relay.Keypair{}, errors.New("the relay key in the protected store is unreadable")
		}
		kem, err := mlkem.GenerateKey768()
		if err != nil {
			return relay.Keypair{}, err
		}
		k.Kem = kem
	} else {
		var err error
		if k, err = relay.NewKeypair(); err != nil {
			return relay.Keypair{}, err
		}
	}
	b, _ := json.Marshal(map[string]string{"Private": base64.RawURLEncoding.EncodeToString(k.Private),
		"Public": base64.RawURLEncoding.EncodeToString(k.Public), "Kem": base64.RawURLEncoding.EncodeToString(k.Kem.Bytes())})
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

// Account is a person's own Handline account as the account server named it: its email and the provider they signed in with.
type Account struct {
	Email    string `json:"email"`
	Provider string `json:"provider,omitempty"`
}

// KnownProvider is p when it is a provider the app draws (google, github); "" for anything else.
func KnownProvider(p string) string {
	if p == "google" || p == "github" {
		return p
	}
	return ""
}

// KeepPersonAccount keeps the account a person accepted an invite with, beside the grant, where no session reads it.
func KeepPersonAccount(home, person string, a Account) error {
	b, err := json.Marshal(a)
	if err != nil {
		return err
	}
	return protected.New(home).Put(NS, accountName(person), string(b))
}

// PersonAccount is person's kept account; false when none is kept.
func PersonAccount(home, person string) (Account, bool) {
	raw, ok := protected.New(home).Get(NS, accountName(person))
	if !ok {
		return Account{}, false
	}
	var a Account
	if json.Unmarshal([]byte(raw), &a) != nil || a.Email == "" {
		return Account{}, false
	}
	return a, true
}

// ForgetPersonAccount drops person's kept account once they are gone.
func ForgetPersonAccount(home, person string) error {
	return protected.New(home).Delete(NS, accountName(person))
}

func accountName(person string) string { return "account-" + person }

const doorSignerName = "door-signer"

// DoorSigner is home's ML-DSA-65 key, which its door signs each connection with (internal/doorsig); made the first time it is asked for.
func DoorSigner(home string) (*mldsa.PrivateKey, error) {
	staticMu.Lock()
	defer staticMu.Unlock()
	s := protected.New(home)
	if raw, ok := s.Get(NS, doorSignerName); ok {
		seed, err := base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			return nil, errors.New("the door's identity key in the protected store is unreadable")
		}
		key, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
		if err != nil {
			return nil, errors.New("the door's identity key in the protected store is unreadable")
		}
		return key, nil
	}
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		return nil, err
	}
	if err := s.Ensure(NS); err != nil {
		return nil, err
	}
	return key, s.Put(NS, doorSignerName, base64.RawURLEncoding.EncodeToString(key.Bytes()))
}
