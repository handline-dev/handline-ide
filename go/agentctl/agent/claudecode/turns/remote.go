package turns

// View is an agent's turn as its tracker holds it, for a tracker on another machine: a runner's tracker watches its sessions and sends
// its View on each change, and the master's tracker holds it (SetView) so its readers see a runner's agent as one of its own.
type View struct {
	Launch     string `json:"launch"`
	State      State  `json:"state"`
	At         int64  `json:"at"`
	Doing      *Doing `json:"doing,omitempty"`
	Background []Job  `json:"background,omitempty"`
	BgKnown    bool   `json:"bg_known"`
	Settled    bool   `json:"settled"`
	Live       bool   `json:"live"`  // its session process is watched there
	Ended      bool   `json:"ended"` // its session ended there
	Unprompted bool   `json:"unprompted,omitempty"`
}

// ViewOf is agent's turn as this tracker holds it.
func (t *Tracker) ViewOf(agent string) View {
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.agents[agent]
	if tr == nil {
		return View{}
	}
	v := View{Launch: tr.launch, State: tr.state, At: tr.at, BgKnown: tr.bgKnown, Settled: tr.settled, Live: tr.pid != 0 || tr.live, Ended: tr.ended,
		Unprompted: tr.started && !tr.turned && tr.state == Unknown && !tr.ended,
		Background: append([]Job(nil), tr.background...)}
	if tr.state == Working {
		v.Doing = tr.doing
	}
	return v
}

// SetView takes agent's turn as the tracker on its machine holds it, in place of anything this one held, and tells OnChange's func.
func (t *Tracker) SetView(agent string, v View) {
	t.SetViewQuiet(agent, v)
	t.Refresh(agent)
}

// SetViewQuiet installs a view without calling observers; callers with an outer lock refresh after releasing it.
func (t *Tracker) SetViewQuiet(agent string, v View) {
	t.mu.Lock()
	tr := t.get(agent)
	if v.Launch != tr.launch || v.State == Unknown && !v.Live {
		tr.epoch++
	}
	tr.stopWatch()
	tr.stopPid()
	tr.set(v.State)
	tr.launch, tr.at, tr.doing, tr.background, tr.bgKnown, tr.settled = v.Launch, v.At, v.Doing, v.Background, v.BgKnown, v.Settled
	tr.us = 0
	tr.live, tr.ended = v.Live, v.Ended
	tr.started, tr.turned = v.Unprompted, false
	t.mu.Unlock()
}

// Prepared invalidates the old turn and fences all later evidence to this launch.
func (t *Tracker) Prepared(agent, launch string) {
	t.mu.Lock()
	tr := t.get(agent)
	tr.stopWatch()
	tr.stopPid()
	tr.set(Unknown)
	tr.launch, tr.noted, tr.at, tr.us = "", launch, 0, 0
	tr.epoch++
	tr.heard, tr.legacyReady = false, false
	tr.started, tr.turned = false, false
	tr.session, tr.transcript = "", ""
	tr.turnID = ""
	tr.background, tr.bgKnown = nil, false
	tr.settled, tr.ended, tr.live = false, false, false
	t.mu.Unlock()
}

// Current reports whether launch is the one Prepared named, or none was named.
func (t *Tracker) Current(agent, launch string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.agents[agent]
	return tr == nil || tr.noted == "" || tr.noted == launch
}

// AcceptViewQuiet checks the launch and applies a runner view under the same lock.
func (t *Tracker) AcceptViewQuiet(agent string, v View, tagged bool) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.get(agent)
	var accepted bool
	v, accepted = tr.acceptLaunchView(v, tagged)
	if !accepted {
		return false
	}
	if v.Launch != tr.launch {
		tr.epoch++
	}
	tr.stopWatch()
	tr.stopPid()
	tr.set(v.State)
	tr.launch, tr.at, tr.doing, tr.background, tr.bgKnown, tr.settled = v.Launch, v.At, v.Doing, v.Background, v.BgKnown, v.Settled
	tr.us = 0
	tr.live, tr.ended = v.Live, v.Ended
	tr.started, tr.turned = v.Unprompted, false
	return true
}

func (tr *turn) acceptLaunchView(v View, tagged bool) (View, bool) {
	if tr.noted == "" {
		return v, true
	}
	if tagged && v.Launch != tr.noted {
		return View{}, v.Launch == ""
	}
	if !tagged && !tr.legacyReady {
		if v.State == Idle {
			return v, false
		}
		tr.legacyReady = true
	}
	return v, true
}

// Forget drops agent's turn: its state is Unknown again, as after a restart (a runner gone offline).
func (t *Tracker) Forget(agent string) { t.SetView(agent, View{}) }

// NeedsRecovery reports whether no hook has spoken for the agent in this tracker yet.
func (t *Tracker) NeedsRecovery(agent string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.agents[agent]
	return tr == nil || !tr.heard
}

// Recover uses a local session record only until the first hook, and never claims background is known.
func (t *Tracker) Recover(agent string, state State, live bool) bool {
	accepted, changed := t.RecoverQuiet(agent, state, live, "")
	if changed {
		t.Refresh(agent)
	}
	return accepted
}

// RecoverQuiet installs a record-derived state without calling observers under an outer lock.
func (t *Tracker) RecoverQuiet(agent string, state State, live bool, launch string) (accepted, changed bool) {
	t.mu.Lock()
	tr := t.get(agent)
	if tr.heard || tr.noted != "" && tr.noted != launch {
		t.mu.Unlock()
		return false, false
	}
	changed = tr.state != state || tr.live != live || tr.launch != launch
	if changed {
		tr.set(state)
		tr.live = live
		tr.launch = launch
		tr.background, tr.bgKnown = nil, false
	}
	t.mu.Unlock()
	return true, changed
}
