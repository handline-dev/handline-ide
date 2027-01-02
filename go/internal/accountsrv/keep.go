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

// Load is home's grant; false when it has none, or is signing out of it. A refused grant still loads: the server may take its key again.
func Load(home string) (Kept, bool) {
	r := read(home, grantName)
	if !r.usable() {
		return Kept{}, false
	}
	return r.Kept, true
}

// Save keeps k, the place a cluster gave home, as its grant; refused while a sign-out is owed (ErrSigningOut).
func Save(home string, k Kept) error {
	_, err := step(home, grantName, placed, nil, func(r *record) { r.Kept = k })
	return err
}

// Redeem is Save for a person's own sign-in, which a suspended account refuses too (ErrSuspended).
func Redeem(home string, k Kept) error {
	_, err := step(home, grantName, redeemed, nil, func(r *record) { r.Kept = k })
	return err
}

// Forget drops home's grant without a word to the server, for a home or a place that is not used again; its static key stays, so the
// devices that know it still reach this machine.
func Forget(home string) error {
	return errors.Join(protected.New(home).Delete(NS, grantName), KeepLoginOwner(home, ""))
}

// ForgetKey drops home's static key, for a home that is not used again.
func ForgetKey(home string) error { return protected.New(home).Delete(NS, staticName) }

// StaticKey is home's static key, made the first time it is asked for: X25519, and the ML-KEM-768 key a device that dials this one
// encapsulates to. A key made before the ML-KEM key keeps its X25519 key and gets one. It is read and made under the entry's lock,
// which holds across processes, so the daemon and an hl command asking at once get the same key.
func StaticKey(home string) (relay.Keypair, error) {
	var k relay.Keypair
	err := protected.New(home).Update(NS, staticName, func(raw string, ok bool) (string, bool, error) {
		write := true
		if ok {
			var err error
			if k, write, err = readStaticKey(raw); err != nil {
				return "", false, err
			}
		} else {
			var err error
			if k, err = relay.NewKeypair(); err != nil {
				return "", false, err
			}
		}
		if !write {
			return "", false, nil
		}
		b, _ := json.Marshal(map[string]string{"Private": base64.RawURLEncoding.EncodeToString(k.Private),
			"Public": base64.RawURLEncoding.EncodeToString(k.Public), "Kem": base64.RawURLEncoding.EncodeToString(k.Kem.Bytes())})
		return string(b), true, nil
	})
	if err != nil {
		return relay.Keypair{}, err
	}
	return k, nil
}

// readStaticKey is the static key stored as raw, and whether it needs writing: a key made before the ML-KEM key gets one.
func readStaticKey(raw string) (k relay.Keypair, write bool, err error) {
	unreadable := errors.New("the relay key in the protected store is unreadable")
	var stored struct{ Private, Public, Kem string }
	if json.Unmarshal([]byte(raw), &stored) != nil {
		return k, false, unreadable
	}
	priv, e1 := base64.RawURLEncoding.DecodeString(stored.Private)
	pub, e2 := base64.RawURLEncoding.DecodeString(stored.Public)
	if e1 != nil || e2 != nil || len(priv) != 32 || len(pub) != 32 {
		return k, false, unreadable
	}
	k = relay.Keypair{Private: priv, Public: pub}
	if stored.Kem == "" {
		k.Kem, err = mlkem.GenerateKey768()
		return k, true, err
	}
	seed, err := base64.RawURLEncoding.DecodeString(stored.Kem)
	if err == nil {
		k.Kem, err = mlkem.NewDecapsulationKey768(seed)
	}
	if err != nil {
		return k, false, unreadable
	}
	return k, false, nil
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
	if expired {
		t.tok = "" // the next call asks too, whether or not this one is answered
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
	Cluster  string `json:"cluster,omitempty"` // the team this main computer kept it under: a person left there is removed only by that team's members list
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

// DoorSigner is home's ML-DSA-65 key, which its door signs each connection with (internal/doorsig); made the first time it is asked for,
// under the entry's lock, which holds across processes, so the daemon and an hl command asking at once get the same key.
func DoorSigner(home string) (*mldsa.PrivateKey, error) {
	var key *mldsa.PrivateKey
	err := protected.New(home).Update(NS, doorSignerName, func(raw string, ok bool) (string, bool, error) {
		var err error
		if ok {
			seed, derr := base64.RawURLEncoding.DecodeString(raw)
			if derr == nil {
				key, err = mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
			}
			if derr != nil || err != nil {
				return "", false, errors.New("the door's identity key in the protected store is unreadable")
			}
			return "", false, nil
		}
		if key, err = mldsa.GenerateKey(mldsa.MLDSA65()); err != nil {
			return "", false, err
		}
		return base64.RawURLEncoding.EncodeToString(key.Bytes()), true, nil
	})
	if err != nil {
		return nil, err
	}
	return key, nil
}
