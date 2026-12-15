package daemon

import (
	"time"

	"github.com/handline/handline/go/protocol/devices"
)

// pairCode is a one-time code that lives a minute on Handline's pick of door, with its link.
func pairCode(m *devices.Manager) (c, link string) {
	c, _, door, _, _ := m.PairOn(time.Minute, "", "")
	return c, devices.WebLink(door, c)
}

// redeem trades a code for a device token.
func redeem(m *devices.Manager, c, name, kind, node, remote string) (token string, d devices.Device, err error) {
	token, d, _, _, err = m.RedeemReplacing(devices.Redeeming{Code: c, Name: name, Kind: kind, Node: node, Remote: remote})
	return token, d, err
}
