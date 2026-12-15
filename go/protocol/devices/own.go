package devices

import "time"

// OwnStore keeps the master's own device.
type OwnStore interface {
	// KeepOwn keeps the device the node row of d.Node names while keptHash ("" for none) is its token's: kept, with its id. Else it
	// puts d with tokenHash in that device's place, as the node's person's and under the name the old one had.
	KeepOwn(d Device, keptHash, tokenHash string) (device string, kept bool, err error)
}

// EnsureOwn is the master's own device, the one its node row names: kept when kept is still its token, else made anew with a new token
// (kind is mac or server, as a join names it), named name only when it had none. The board keeps only the hash, so the copy carries
// it to the master that takes over.
func EnsureOwn(s OwnStore, node, name, kind, kept string, now time.Time) (token, device string, err error) {
	keptHash := ""
	if kept != "" {
		keptHash = hashOf(kept)
	}
	token = "hld_" + random(32)
	device, same, err := s.KeepOwn(Device{ID: "dev_" + random(6), Name: name, Created: now.Unix(), Kind: kind, Node: node}, keptHash, hashOf(token))
	if err != nil {
		return "", "", err
	}
	if same {
		token = kept
	}
	return token, device, nil
}
