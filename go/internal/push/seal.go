package push

import (
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/hpke"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/protocol/devices"
)

// sealInfo starts the HPKE info of a notice; the phone's token hash follows it.
const sealInfo = "handline notice v1 "

// content is what is sealed for the phone: a notice, or the one to take down.
type content struct {
	Title    string `json:"title,omitempty"`
	Body     string `json:"body,omitempty"`
	Kind     string `json:"kind,omitempty"`
	ID       string `json:"id,omitempty"`
	Ask      string `json:"ask,omitempty"`
	Subject  string `json:"subject,omitempty"`
	Quiet    bool   `json:"quiet,omitempty"`
	Withdraw string `json:"withdraw,omitempty"`
}

// sealedFor is n for d's phone as the account server takes it.
func (n Note) sealedFor(d devices.Device) (accountsrv.Push, error) {
	p := accountsrv.Push{Token: d.Push.Token, Sandbox: d.Push.Sandbox, Silent: n.Silent}
	if !n.Reply && !n.KeepBadge {
		p.Badge = &n.Badge
	}
	c := content{Title: n.Title, Body: n.Body, Kind: n.Data["kind"], ID: n.Data["id"], Ask: n.Data["ask"],
		Subject: n.Data["subject"], Quiet: n.Quiet}
	if n.Silent {
		if n.Withdraw == "" {
			return p, nil
		}
		c = content{Withdraw: collapseID(n.Withdraw, d)}
	} else {
		p.Collapse = collapseID(n.ID, d)
	}
	text, err := json.Marshal(c)
	if err != nil {
		return p, err
	}
	p.Sealed, err = seal(text, d)
	return p, err
}

// collapseID is a notice's id as Apple sees it, which says nothing of the notice: one id is one collapse id for a phone.
func collapseID(id string, d devices.Device) string {
	mac := hmac.New(sha256.New, []byte(d.TokenHash))
	mac.Write([]byte(id))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// seal is text sealed with HPKE for d's public key, the encapsulated key first. The info holds the hash of the phone's token, which the
// account server does not know, so it cannot make up a notice the phone would open. A phone that gave a hybrid key (X-Wing: X25519 with
// ML-KEM-768) gets the hybrid seal, which stays closed to a recording if X25519 is broken later; one that did not gets the seal for its
// X25519 key.
func seal(text []byte, d devices.Device) (string, error) {
	kem, rawKey := hpke.MLKEM768X25519(), ""
	if d.Push != nil {
		rawKey = d.Push.SealPub
	}
	if rawKey == "" {
		return sealOld(text, d)
	}
	raw, err := base64.RawURLEncoding.DecodeString(rawKey)
	if err != nil {
		return "", fmt.Errorf("its seal key: %w", err)
	}
	pub, err := kem.NewPublicKey(raw)
	if err != nil {
		return "", fmt.Errorf("its seal key: %w", err)
	}
	sealed, err := hpke.Seal(pub, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), []byte(sealInfo+d.TokenHash), text)
	return base64.RawURLEncoding.EncodeToString(sealed), err
}

// sealOld is the seal for a phone's X25519 key (its relay key), for a phone that has not given a hybrid key yet.
func sealOld(text []byte, d devices.Device) (string, error) {
	raw, err := base64.RawURLEncoding.DecodeString(d.EncPub)
	if err != nil {
		return "", fmt.Errorf("its public key: %w", err)
	}
	key, err := ecdh.X25519().NewPublicKey(raw)
	if err != nil {
		return "", fmt.Errorf("its public key: %w", err)
	}
	pub, err := hpke.NewDHKEMPublicKey(key)
	if err != nil {
		return "", err
	}
	sealed, err := hpke.Seal(pub, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), []byte(sealInfo+d.TokenHash), text)
	return base64.RawURLEncoding.EncodeToString(sealed), err
}
