package screenpipe

// Sources is the agent's open sources, whether each is in use and what each shows (AgentView.screens).
func (h *Hub) Sources(agent string) []any {
	out := []any{}
	if h == nil {
		return out
	}
	h.mu.Lock()
	h.init()
	rows := []map[string]any{}
	for _, s := range Sources {
		if row := h.rowLocked(key{agent, s}); row != nil {
			rows = append(rows, row)
		}
	}
	if w := h.windows[agent]; w != nil {
		row := map[string]any{"source": Window, "in_use": h.inUseLocked(key{agent, Window}), "app": w.app, "title": w.title}
		h.markStoppedLocked(key{agent, Window}, row)
		rows = append(rows, row)
	}
	h.mu.Unlock()
	for _, row := range rows {
		s, _ := row["source"].(string)
		if s != Window {
			about := h.about(agent, s)
			h.mu.Lock()
			h.told[key{agent, s}] = about
			h.mu.Unlock()
			for f, v := range about {
				row[f] = v
			}
		}
		out = append(out, row)
	}
	return out
}

func (h *Hub) markStoppedLocked(k key, row map[string]any) {
	if at, ok := h.stops[k]; ok {
		row["stopped"] = at.UTC().Format("2006-01-02T15:04:05Z")
	}
}

// rowLocked is k's row of the agent's view, nil when it has no page: a browser has one while its own runs or it drives a web tab, and
// while the owner's stop of it shows. An agent's web tab is in use for as long as it has it; a need of a person's login is use too.
func (h *Hub) rowLocked(k key) map[string]any {
	tab := ""
	if k.source == "browser" && h.WebTab != nil {
		tab = h.WebTab(k.agent)
	}
	_, stopped := h.stops[k]
	if !h.open[k] && tab == "" && !stopped {
		return nil
	}
	row := map[string]any{"source": k.source, "in_use": h.inUseLocked(k) || tab != "" || h.needs[k] != nil}
	if n := h.needs[k]; n != nil {
		row["needs"], row["needs_for"] = "login", n.what
	}
	h.markStoppedLocked(k, row)
	if held := h.heldLocked(k); len(held) > 0 {
		row["holder"] = held[0].shown()
	}
	if tab != "" {
		row["web_tab"] = tab
		if on := h.tabMachine(k.agent); on != "" {
			row["machine"] = on
		}
	}
	if ch := h.chans[k]; ch != nil {
		ch.mu.Lock()
		if ch.passkey {
			row["passkey_pending"] = true
		}
		ch.mu.Unlock()
	}
	return row
}

func (h *Hub) tabMachine(agent string) string {
	if h.WebTabOn == nil {
		return ""
	}
	return h.WebTabOn(agent)
}
