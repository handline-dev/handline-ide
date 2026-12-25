package daemon

import (
	"errors"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/stream"
)

// pairingGrace is how long past its code's expiry a pairing is let end by a device that redeemed at the last moment.
const pairingGrace = 5 * time.Second

// wirePairActions has each pairing a code was made for be an action: it runs until a device joins with the code (done), the device or
// the main computer refuses it (failed, with why), or the code runs out unused (failed); and each list of devices carry the last
// action of a device's machine and the last pairing.
func (d *Daemon) wirePairActions() {
	d.dev.PairBegan = func(pairing string, expires time.Time) {
		_, _, err := actions.Begin(d.db, actions.KindPair, pairing, "", "waiting", map[string]any{"expires_at": expires.Unix()}, time.Now().Unix())
		if err != nil && !errors.Is(err, actions.ErrRunning) {
			d.cfg.Log("pairing: %s was not recorded: %v", pairing, err)
		}
		d.endOldPairings(time.Now())
		d.devicesChanged()
	}
	pairEnded := func(state string) func(pairing, said string) {
		return func(pairing, said string) {
			if err := d.endAction(actions.KindPair, pairing, state, said); err != nil {
				d.cfg.Log("pairing: how %s ended was not recorded: %v", pairing, err)
			}
		}
	}
	d.dev.PairJoined, d.dev.PairFailed = pairEnded(actions.Done), pairEnded(actions.Failed)
	d.dev.LastAction = func(device string) map[string]any {
		node, err := d.nodeOfDevice(device)
		if err != nil {
			return nil
		}
		row, found, err := actions.LastOf(d.db, node, actions.KindUpdate, actions.KindMakeMain)
		if err != nil || !found {
			return nil
		}
		return row.Listed()
	}
	d.dev.LastPairing = func() map[string]any {
		rows, err := actions.Of(d.db, actions.KindPair)
		if err != nil || len(rows) == 0 {
			return nil
		}
		for i := len(rows) - 1; i >= 0; i-- {
			if rows[i].DismissedAt == 0 {
				return rows[i].Listed()
			}
		}
		return nil
	}
}

// endAction ends the running action of kind for subject, if there is one.
func (d *Daemon) endAction(kind, subject, state, said string) error {
	rows, err := actions.Of(d.db, kind, actions.Running)
	if err != nil {
		return err
	}
	for _, row := range rows {
		if row.Subject == subject {
			if _, err := actions.End(d.db, row.ID, state, said, time.Now().Unix()); err != nil {
				return err
			}
			d.devicesChanged()
		}
	}
	return nil
}

// endOldPairings settles the pairings whose code ran out unused: a code ends alone, so nothing else says so.
func (d *Daemon) endOldPairings(now time.Time) {
	ended := false
	defer func() {
		if ended {
			d.devicesChanged()
		}
	}()
	rows, err := actions.Of(d.db, actions.KindPair, actions.Running)
	if err != nil {
		d.cfg.Log("pairing: the pairings under way were not read: %v", err)
		return
	}
	for _, row := range rows {
		at, _ := row.Facts["expires_at"].(float64)
		if at == 0 || now.Before(time.Unix(int64(at), 0).Add(pairingGrace)) {
			continue
		}
		if _, err := actions.End(d.db, row.ID, actions.Failed, "No device used the code before it ran out.", now.Unix()); err != nil {
			d.cfg.Log("pairing: %s was not ended: %v", row.Subject, err)
			continue
		}
		ended = true
	}
}

// devicesChanged tells the screens that read devices.list that a pairing began or ended.
func (d *Daemon) devicesChanged() {
	if _, err := d.hub.Append(stream.Entry{Topic: "devices", Type: "device.pairing_changed", Data: map[string]any{}}); err != nil {
		d.cfg.Log("  stream: device.pairing_changed: %v", err)
	}
}
