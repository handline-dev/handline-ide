package db

import "github.com/handline/handline/go/protocol/devices"

// pair is a one-time code on Handline's pick of door.
func pair(m *devices.Manager) string {
	c, _, _, _, _ := m.PairOn(devices.DefaultTTL, "", "")
	return c
}

// redeem trades a code for a device token.
func redeem(m *devices.Manager, c, name, kind string) (token string, d devices.Device, err error) {
	token, d, _, _, err = m.RedeemReplacing(devices.Redeeming{Code: c, Name: name, Kind: kind})
	return token, d, err
}
