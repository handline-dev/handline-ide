// Package joined is the master a home joined (hl device join), kept in the home's protected store, out of an agent's reach to write.
package joined

import (
	"encoding/json"

	"github.com/handline/handline/go/kit/protected"
)

const ns, name = "master", "credential"

// NS is the store folder of what a home keeps of its masters, device tokens among it: a session is kept from reading it.
const NS = ns

// Master is the master's address, the certificate fingerprint pinned at join ("" for a plain door), the device token that is this
// machine's credential there, its device id, and when it joined; Node and Number are the master's node id and master number as its
// hello last said them (0 before one did).
type Master struct {
	// Addrs are the doors the master answered at, host:port each, every one a candidate: a dial tries them all at once and the
	// fingerprint (or the relay's key) decides who answered. The master sends its current list, which replaces this one.
	Addrs       []string `json:"addrs"`
	Fingerprint string   `json:"fp"`
	Token       string   `json:"token"`
	Device      string   `json:"device"`
	At          int64    `json:"at"`
	Node        string   `json:"node,omitempty"`
	Number      int64    `json:"number,omitempty"`
	Version     string   `json:"version,omitempty"` // the master's Handline version as its last hello said: a kept build of it runs at start
	Cluster     string   `json:"cluster,omitempty"` // the cluster's name as the master's last heartbeat answer said
	// Person is the person this machine belongs to (their key) and Shared whether Share this Mac is on, as the master's last heartbeat
	// answer said them; "" before one did. Only that answer writes them.
	Person string `json:"person,omitempty"`
	Shared bool   `json:"shared,omitempty"`
	// Keys are the cluster's owner machines' public keys (base64url X25519), any of which this machine takes as its master over the relay.
	Keys []string `json:"keys,omitempty"`
	// Signer is the SHA-256 (hex) of the ML-DSA-65 key the master's door signs each connection with, as the pairing link named it; "" when
	// the link named none, which pins the certificate alone.
	Signer string `json:"sg,omitempty"`
}

// UnmarshalJSON reads a master kept before it had a list of doors as a list of that one: its single address was kept as "master".
func (m *Master) UnmarshalJSON(data []byte) error {
	type plain Master
	var v struct {
		plain
		Legacy string `json:"master"`
	}
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	*m = Master(v.plain)
	if len(m.Addrs) == 0 && v.Legacy != "" {
		m.Addrs = []string{v.Legacy}
	}
	return nil
}

// First is the first door, the one the master is named by in a log or a line; "" when it has none.
func (m Master) First() string {
	if len(m.Addrs) == 0 {
		return ""
	}
	return m.Addrs[0]
}

// Of is the master home joined; false when it joined none.
func Of(home string) (Master, bool) {
	if home == "" {
		return Master{}, false
	}
	return OfStore(protected.New(home))
}

// OfStore is Of read from s, the home's protected store.
func OfStore(s *protected.Store) (Master, bool) {
	raw, ok := s.Get(ns, name)
	if !ok {
		return Master{}, false
	}
	var m Master
	if err := json.Unmarshal([]byte(raw), &m); err != nil || m.Token == "" {
		return Master{}, false
	}
	return m, true
}

// Keep keeps m as the master home joined.
func Keep(home string, m Master) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return protected.New(home).Put(ns, name, string(b))
}

// Update changes the joined master only while its token still names this join. change must do no store I/O.
func Update(home, token string, change func(*Master)) (bool, error) {
	matched := false
	err := protected.New(home).Update(ns, name, func(raw string, ok bool) (string, bool, error) {
		var master Master
		if !ok || json.Unmarshal([]byte(raw), &master) != nil || master.Token == "" || master.Token != token {
			return "", false, nil
		}
		change(&master)
		data, err := json.Marshal(master)
		if err != nil {
			return "", false, err
		}
		matched = true
		return string(data), true, nil
	})
	return matched, err
}

// Forget drops the master home joined.
func Forget(home string) error { return protected.New(home).Delete(ns, name) }

// removedName is the mark a runner leaves once its master no longer knows its device.
const removedName = "removed"

// Removed is that mark: when, the master that refused the device, the cluster's name ("" when its master never said one), and the
// worktrees whose work could not be pushed, which the app that keeps the home leaves on disk.
type Removed struct {
	At      int64    `json:"at"`
	By      string   `json:"by,omitempty"`
	Master  string   `json:"master"`
	Cluster string   `json:"cluster,omitempty"`
	Kept    []string `json:"kept,omitempty"`
}

// MarkRemoved leaves r as home's mark that its master no longer knows its device.
func MarkRemoved(home string, r Removed) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	return protected.New(home).Put(ns, removedName, string(b))
}

// RemovedOf is home's removed mark; false when it has none.
func RemovedOf(home string) (Removed, bool) {
	raw, ok := protected.New(home).Get(ns, removedName)
	var r Removed
	return r, ok && json.Unmarshal([]byte(raw), &r) == nil
}

// ClearRemoved drops that mark: the master knows the device again.
func ClearRemoved(home string) error { return protected.New(home).Delete(ns, removedName) }

// ownName is where a master keeps its own device's token: the board holds its hash, so the copy carries it, and the master that takes
// over knows it. It is the token this machine joins with when another master outranks it.
const ownName = "own"

// Own is a master's own device: its token and id.
type Own struct {
	Token  string `json:"token"`
	Device string `json:"device"`
}

// OwnOf is the master's own device home keeps; false when it keeps none.
func OwnOf(home string) (Own, bool) {
	raw, ok := protected.New(home).Get(ns, ownName)
	if !ok {
		return Own{}, false
	}
	var o Own
	if err := json.Unmarshal([]byte(raw), &o); err != nil || o.Token == "" {
		return Own{}, false
	}
	return o, true
}

// KeepOwn keeps o as the master's own device.
func KeepOwn(home string, o Own) error {
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	return protected.New(home).Put(ns, ownName, string(b))
}

// Become makes home a runner of m: m kept as the master it joined, its own device forgotten, as m.Token is now that device's token there.
func Become(home string, m Master) error {
	if err := Keep(home, m); err != nil {
		return err
	}
	return protected.New(home).Delete(ns, ownName)
}

// Lead makes home a master: the token it joined with is kept as its own device, and the master it joined forgotten with any removed
// mark. The record of its own board goes: it runs the cluster's board now, and its own stays aside.
func Lead(home string, m Master) error {
	if err := KeepOwn(home, Own{Token: m.Token, Device: m.Device}); err != nil {
		return err
	}
	if err := ForgetBoard(home); err != nil {
		return err
	}
	if err := ClearRemoved(home); err != nil {
		return err
	}
	return Forget(home)
}
