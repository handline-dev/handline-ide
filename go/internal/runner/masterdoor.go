package runner

import (
	"slices"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
)

// keepMasterDoor keeps the doors a heartbeat's answer says the master has now, and the fingerprint they present, in place of the list
// this runner has: the master's addresses change with its network, and its answer, over a door pinned to it or over the relay's
// key, is what says who it is. hlclient.SaidDoors says which answers are taken; one from a master (from) this runner no longer obeys
// is not: it can arrive after the switch.
func (r *Runner) keepMasterDoor(from joined.Master, raw any) {
	r.recordMu.Lock()
	defer r.recordMu.Unlock()
	r.mu.Lock()
	addrs, fp, changed := hlclient.SaidDoors(r.cfg.Master, raw)
	if !changed || from.Node != r.cfg.Master.Node || from.Signer != r.cfg.Master.Signer {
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

// keepFoundDoor keeps a door heard on the LAN, and answered as the master (its fingerprint), with the doors this runner has: the next
// dial tries it with the others.
func (r *Runner) keepFoundDoor(addr string) {
	r.recordMu.Lock()
	defer r.recordMu.Unlock()
	r.mu.Lock()
	if slices.Contains(r.cfg.Master.Addrs, addr) {
		r.mu.Unlock()
		return
	}
	r.cfg.Master.Addrs = append(slices.Clone(r.cfg.Master.Addrs), addr)
	token := r.cfg.Master.Token
	r.mu.Unlock()
	if _, err := joined.Update(r.cfg.Home, token, func(m *joined.Master) {
		if !slices.Contains(m.Addrs, addr) {
			m.Addrs = append(m.Addrs, addr)
		}
	}); err != nil {
		r.cfg.Log("runner: the main computer's address %s was not kept: %v", addr, err)
	}
}
