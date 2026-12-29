package placement

// Hold holds new sessions and turns for a workspace or agent until Unhold; a turn under way goes on.
func (p *Placer) Hold(ws, why string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.holds == nil {
		p.holds = map[string]string{}
	}
	p.holds[ws] = why
}

// Unhold ends Hold.
func (p *Placer) Unhold(ws string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.holds, ws)
	delete(p.movingAgents, ws)
}

// HoldAgent reserves an agent for a task move unless its workspace is moving.
func (p *Placer) HoldAgent(agent, why string) bool {
	n, err := p.needOf(agent)
	if err != nil || n.agent == "" {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.holds[n.agent] != "" || p.holds[n.workspace] != "" {
		return false
	}
	if p.holds == nil {
		p.holds = map[string]string{}
	}
	if p.movingAgents == nil {
		p.movingAgents = map[string]string{}
	}
	p.holds[n.agent] = why
	p.movingAgents[n.agent] = n.workspace
	return true
}

// HoldWorkspace reserves a workspace unless one of its agents is moving.
func (p *Placer) HoldWorkspace(workspace, why string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.holds[workspace] != "" {
		return false
	}
	for _, held := range p.movingAgents {
		if held == workspace {
			return false
		}
	}
	if p.holds == nil {
		p.holds = map[string]string{}
	}
	p.holds[workspace] = why
	return true
}

// Picking reports a start that passed placement and has not yet finished opening.
func (p *Placer) Picking(agent string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.picked[agent]
	return ok
}

func (p *Placer) release(agent string) {
	if node, had := p.picked[agent]; had {
		p.reserved[node]--
		delete(p.picked, agent)
	}
}
