package placement

import "github.com/handline/handline/go/kit/hold"

// Refuses is why Where would open agent's session nowhere now, none when it would. It holds no slot and logs nothing: a wake asks it
// before it chooses or writes anything, and waits on it tick after tick.
func (p *Placer) Refuses(agent string) hold.Reason {
	n, err := p.needOf(agent)
	p.keepPlaced(n, err)
	passes := p.passes(agent)
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.refusal(agent, n, err, passes)
}

// refusal is the rule Where and Refuses share: a machine at its CPU limit alone lets a start through that passes it.
func (p *Placer) refusal(agent string, n need, err error, passes bool) hold.Reason {
	if err != nil {
		return hold.Reason{Kind: hold.DeviceUnfit, Cause: "where it starts could not be read"}
	}
	if why := p.lacksBut(agent, n); !why.None() && (!why.IsBusy() || !passes) {
		return why
	}
	return hold.Reason{}
}
