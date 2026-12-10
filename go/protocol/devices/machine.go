package devices

// Machine is a machine device's row on the Cluster page: its load and agents while it is online, and its version.
type Machine struct {
	Online          bool
	Working, Agents int      // its agents mid-turn, and all with a session there
	Keys            []string // the agents with a session there, in key order: the ones Agents counts
	CPU, Mem        *int     // percent: the share of the machine busy (what its CPU limit compares), and memory in use; nil when not measured
	Cores           int      // its cores, 0 when not measured
	RAMTotal        int64    // its memory in bytes, 0 when not measured
	Version         string
	UpdateTo        string // the version its Update installs, "" when it runs the newest it can take
}

// addMachine adds the Cluster page's fields to a device's row: master, online, agents, cpu_pct, mem_pct, cores, ram_total, version and
// update_to.
// A phone or a browser is online while connected and has none of the rest.
func (m *Manager) addMachine(r map[string]any, d Device) {
	r["master"] = m.Self != "" && d.Node == m.Self
	r["online"] = r["connected"]
	r["agents"], r["cpu_pct"], r["mem_pct"], r["cores"], r["ram_total"], r["version"], r["update_to"] = nil, nil, nil, nil, nil, nil, nil
	if d.Node == "" || m.Machine == nil {
		return
	}
	v := m.Machine(d.Node)
	if v == nil {
		return
	}
	r["online"], r["version"], r["update_to"] = v.Online, orNil(v.Version), orNil(v.UpdateTo)
	if !v.Online {
		return
	}
	keys := v.Keys
	if keys == nil {
		keys = []string{}
	}
	r["agents"] = map[string]any{"working": v.Working, "total": v.Agents, "keys": keys}
	if v.CPU != nil {
		r["cpu_pct"] = *v.CPU
	}
	if v.Mem != nil {
		r["mem_pct"] = *v.Mem
	}
	if v.Cores > 0 {
		r["cores"] = v.Cores
	}
	if v.RAMTotal > 0 {
		r["ram_total"] = v.RAMTotal
	}
}

// Percent is part of whole in whole percent, nil when whole is not known (0).
func Percent(part, whole float64) *int {
	if whole <= 0 {
		return nil
	}
	p := int(part*100/whole + 0.5)
	return &p
}
