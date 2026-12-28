// Package doorsig is what a door adds to its TLS certificate so a machine paired with it need not trust the certificate alone: the
// certificate is ECDSA, which a quantum computer could forge while a connection is made, so the door also signs what only this
// connection's key exchange gives, with an ML-DSA-65 key whose fingerprint the pairing named.
package doorsig

import (
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
)

// Header names of the door's answer to the websocket upgrade: its public key and its signature of the connection.
const (
	KeyHeader   = "Handline-Door-Key"
	SigHeader   = "Handline-Door-Signature"
	label       = "EXPORTER-handline-door-identity"
	signContext = "handline door identity v1"
	exportSize  = 32
)

// Fingerprint is the SHA-256 of pub, in hex: what a pairing link names.
func Fingerprint(pub *mldsa.PublicKey) string {
	sum := sha256.Sum256(pub.Bytes())
	return hex.EncodeToString(sum[:])
}

func message(cs tls.ConnectionState) ([]byte, error) {
	return cs.ExportKeyingMaterial(label, nil, exportSize)
}

// Sign adds the door's identity to h, the headers of its answer on the connection whose state is cs: its public key, and its signature
// of the keying material the two ends of this connection derived, which no other connection has.
func Sign(key *mldsa.PrivateKey, cs tls.ConnectionState, h http.Header) error {
	msg, err := message(cs)
	if err != nil {
		return err
	}
	sig, err := key.Sign(nil, msg, &mldsa.Options{Context: signContext})
	if err != nil {
		return err
	}
	h.Set(KeyHeader, base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes()))
	h.Set(SigHeader, base64.RawURLEncoding.EncodeToString(sig))
	return nil
}

// Verify checks that the door that answered with h, on the connection whose state is cs, holds the key whose fingerprint is want and
// signed this connection.
func Verify(cs tls.ConnectionState, h http.Header, want string) error {
	raw, err := base64.RawURLEncoding.DecodeString(h.Get(KeyHeader))
	if err != nil || len(raw) == 0 {
		return errors.New("the door gave no identity key: its Handline is older than the pairing link")
	}
	pub, err := mldsa.NewPublicKey(mldsa.MLDSA65(), raw)
	if err != nil {
		return errors.New("the door's identity key is not an ML-DSA-65 key")
	}
	if subtle.ConstantTimeCompare([]byte(Fingerprint(pub)), []byte(want)) != 1 {
		return errors.New("the door's identity key is not the one the pairing link names")
	}
	sig, err := base64.RawURLEncoding.DecodeString(h.Get(SigHeader))
	if err != nil {
		return errors.New("the door's signature is not readable")
	}
	msg, err := message(cs)
	if err != nil {
		return err
	}
	if mldsa.Verify(pub, msg, sig, &mldsa.Options{Context: signContext}) != nil {
		return errors.New("the door did not sign this connection with its identity key")
	}
	return nil
}
