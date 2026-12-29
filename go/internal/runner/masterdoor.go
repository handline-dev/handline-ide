package runner

import (
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
)

// keepMasterDoor keeps the doors a heartbeat's answer says the master has now, and the fingerprint they present, in place of the list
// this runner has: the master's addresses change with its network, and its answer, over a door pinned to it or over the relay's
// key, is what says who it is. hlclient.SaidDoors says which answers are taken.
func (r *Runner) keepMasterDoor(raw any) {
	r.recordMu.Lock()
	defer r.recordMu.Unlock()
	r.mu.Lock()
	addrs, fp, changed := hlclient.SaidDoors(r.cfg.Master, raw)
	if !changed {
		r.mu.Unlock()
		return
	}
	r.cfg.Master.Addrs, r.cfg.Master.Fingerprint = addrs, fp
	token := r.cfg.Master.Token
	r.mu.Unlock()
	if _, err := joined.Update(r.cfg.Home, token, func(m *joined.Master) { m.Addrs, m.Fingerprint = addrs, fp }); err != nil {
		r.cfg.Log("runner: the main computer's addresses were not kept: %v", err)
	}
}
