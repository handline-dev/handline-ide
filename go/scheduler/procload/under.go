package procload

import "sort"

// Under is the view with each agent in origin counted in the row of the agent it stands for (a temp under the agent it was hired
// from): its processes, its counts and its heaviest join that row, and each agent shows once.
func (v View) Under(origin map[string]string) View {
	if len(origin) == 0 {
		return v
	}
	of := func(a string) string {
		if o := origin[a]; o != "" {
			return o
		}
		return a
	}
	at := map[string]int{}
	var agents []AgentUse
	for _, a := range v.Agents {
		name := of(a.Agent)
		top := make([]Proc, len(a.Top))
		for j, p := range a.Top {
			p.Agent = of(p.Agent)
			top[j] = p
		}
		i, ok := at[name]
		if !ok {
			at[name] = len(agents)
			agents = append(agents, AgentUse{Agent: name, Use: a.Use, Env: a.Env, Tree: a.Tree, Top: top})
			continue
		}
		g := &agents[i]
		g.CPU, g.RSS, g.Processes, g.Env, g.Tree = g.CPU+a.CPU, g.RSS+a.RSS, g.Processes+a.Processes, g.Env+a.Env, g.Tree+a.Tree
		g.Top = append(g.Top, top...)
		sort.Slice(g.Top, func(x, y int) bool { return heavier(g.Top[x], g.Top[y]) })
		g.Top = g.Top[:min(len(g.Top), topN)]
	}
	sortAgents(agents)
	v.Agents = agents
	procs := make([]Proc, len(v.Processes))
	for i, p := range v.Processes {
		p.Agent = of(p.Agent)
		procs[i] = p
	}
	v.Processes = procs
	return v
}

// sortAgents puts the heaviest agent first: by CPU, then memory, then key.
func sortAgents(agents []AgentUse) {
	sort.Slice(agents, func(i, j int) bool {
		a, b := agents[i], agents[j]
		if a.CPU == b.CPU && a.RSS == b.RSS {
			return a.Agent < b.Agent
		}
		return heavier(Proc{CPU: a.CPU, RSS: a.RSS}, Proc{CPU: b.CPU, RSS: b.RSS})
	})
}
