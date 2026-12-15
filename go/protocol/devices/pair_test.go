package devices

import "time"

// pair is a one-time code that lives ttl on Handline's pick of door, with its link.
func pair(m *Manager, ttl time.Duration) (c, link string) {
	c, _, door, _, _ := m.PairOn(ttl, "", "")
	return c, WebLink(door, c)
}

// redeem trades a code for a device token.
func redeem(m *Manager, c, name, kind, node, remote string) (token string, d Device, err error) {
	token, d, _, _, err = m.RedeemReplacing(Redeeming{Code: c, Name: name, Kind: kind, Node: node, Remote: remote})
	return token, d, err
}
