package runner

import (
	"encoding/json"
	"slices"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
)

// keepMasterDoor keeps the doors a heartbeat's answer says the master has now, and the fingerprint they present, in place of the list
// this runner has: the master's addresses change with its network, and its answer, over a door pinned to it or over the relay's
// key, is what says who it is. An address the fingerprint (or a Tailscale name) cannot vouch for is left out; an answer with none
// left changes nothing.
func (r *Runner) keepMasterDoor(raw any) {
	var said struct {
		Addrs []string `json:"addrs"`
		FP    string   `json:"fp"`
	}
	b, err := json.Marshal(raw)
	if err != nil || json.Unmarshal(b, &said) != nil {
		return
	}
	addrs := slices.DeleteFunc(said.Addrs, func(a string) bool { return !hlclient.TrustedAddr(a, said.FP) })
	if len(addrs) == 0 {
		return
	}
	r.recordMu.Lock()
	defer r.recordMu.Unlock()
	r.mu.Lock()
	// a pinned door is never made a plain one by an answer, and a machine holding no identity key cannot dial a pinned one
	if said.FP == "" && r.cfg.Master.Fingerprint != "" || said.FP != "" && r.cfg.Master.Signer == "" {
		r.mu.Unlock()
		return
	}
	if slices.Equal(r.cfg.Master.Addrs, addrs) && r.cfg.Master.Fingerprint == said.FP {
		r.mu.Unlock()
		return
	}
	r.cfg.Master.Addrs, r.cfg.Master.Fingerprint = addrs, said.FP
	token := r.cfg.Master.Token
	r.mu.Unlock()
	if _, err := joined.Update(r.cfg.Home, token, func(m *joined.Master) { m.Addrs, m.Fingerprint = addrs, said.FP }); err != nil {
		r.cfg.Log("runner: the main computer's addresses were not kept: %v", err)
	}
}
