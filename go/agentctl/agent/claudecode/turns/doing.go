package turns

import (
	"encoding/json"
	"strings"
	"time"
)

// Doing is the running turn's newest tool call, as the contract's AgentView.doing has it: the tool, a space and the first line of the
// call's description, else of what it was asked (ToolText), cut to doingCap code points; At is when the call began, unix seconds.
type Doing struct {
	Text string
	At   int64
}

const doingCap = 60

// doingEvery bounds how often a new call alone changes what Doing says, so a turn that calls tools fast pushes its view at most this often.
const doingEvery = 5 * time.Second

// callCap is how much of a call's command Call keeps.
const callCap = 2000

// toolCall is the last tool call of an assistant entry as Doing shows it, and as Call keeps it (its ToolText); nil for an entry with none.
func toolCall(line []byte) (shown, call *Doing) {
	var e struct {
		Type      string `json:"type"`
		Timestamp string `json:"timestamp"`
		Message   struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &e) != nil || e.Type != "assistant" {
		return nil, nil
	}
	var parts []struct {
		Type  string         `json:"type"`
		Name  string         `json:"name"`
		Input map[string]any `json:"input"`
	}
	json.Unmarshal(e.Message.Content, &parts)
	for i := len(parts) - 1; i >= 0; i-- {
		if p := parts[i]; p.Type == "tool_use" && p.Name != "" {
			text := p.Name
			if first, _, _ := strings.Cut(doingText(p.Input), "\n"); first != "" {
				text += " " + first
			}
			if r := []rune(text); len(r) > doingCap {
				text = string(r[:doingCap])
			}
			at := time.Now().Unix()
			if ts, err := time.Parse(time.RFC3339Nano, e.Timestamp); err == nil {
				at = ts.Unix()
			}
			full := ToolText(p.Input)
			if r := []rune(full); len(r) > callCap {
				full = string(r[:callCap])
			}
			return &Doing{Text: text, At: at}, &Doing{Text: full, At: at}
		}
	}
	return nil, nil
}

// Doing is the agent's running turn's newest tool call as last released, nil when no turn runs or it has called no tool yet.
func (t *Tracker) Doing(agent string) *Doing {
	t.mu.Lock()
	defer t.mu.Unlock()
	if tr := t.agents[agent]; tr != nil && tr.state == Working {
		return tr.doing
	}
	return nil
}

// Call is the newest tool call of the agent's running turn on this machine, as it was asked (ToolText), at once; nil when no turn runs
// here or it has called no tool yet.
func (t *Tracker) Call(agent string) *Doing {
	t.mu.Lock()
	defer t.mu.Unlock()
	if tr := t.agents[agent]; tr != nil && tr.state == Working && tr.call != nil {
		c := *tr.call
		return &c
	}
	return nil
}

// called takes a tool call seen in the running turn: it shows at once when the last one shown is doingEvery old, else when it is.
func (t *Tracker) called(agent string, d, call *Doing) {
	t.calledAt(agent, d, call, t.TurnMark(agent).Epoch)
}

func (t *Tracker) calledAt(agent string, d, call *Doing, epoch uint64) {
	t.mu.Lock()
	tr := t.get(agent)
	if tr.state != Working || tr.epoch != epoch {
		t.mu.Unlock()
		return
	}
	tr.call = call
	tr.nextDoing = d
	if tr.release != nil {
		t.mu.Unlock()
		return
	}
	if wait := doingEvery - t.clock().Sub(tr.shownAt); wait > 0 {
		gen := tr.gen
		after := t.after
		if after == nil {
			after = func(d time.Duration, f func()) func() bool { return time.AfterFunc(d, f).Stop }
		}
		tr.release = after(wait, func() { t.show(agent, tr, gen) })
		t.mu.Unlock()
		return
	}
	gen := tr.gen
	t.mu.Unlock()
	t.show(agent, tr, gen)
}

// show releases the newest call seen, unless the turn it was seen in has ended (a new turn starts with none).
func (t *Tracker) show(agent string, tr *turn, gen int) {
	t.mu.Lock()
	if tr.gen != gen || tr.nextDoing == nil {
		t.mu.Unlock()
		return
	}
	tr.release = nil
	tr.doing, tr.nextDoing, tr.shownAt = tr.nextDoing, nil, t.clock()
	changed := t.changed
	t.mu.Unlock()
	if changed != nil {
		changed(agent)
	}
}

func (t *Tracker) clock() time.Time {
	if t.now != nil {
		return t.now()
	}
	return time.Now()
}

// clearDoing forgets the calls of a turn that ended or was replaced.
func (tr *turn) clearDoing() {
	tr.doing, tr.nextDoing, tr.call = nil, nil, nil
	tr.gen++
	if tr.release != nil {
		tr.release()
		tr.release = nil
	}
}

// doingText is the call's description when it has one, as Bash's says what a command does, else ToolText.
func doingText(input map[string]any) string {
	if v, ok := input["description"].(string); ok && v != "" {
		return v
	}
	return ToolText(input)
}

// ToolText is what a tool call was asked to do, in one string: the command, else the path, pattern, address or description.
func ToolText(input map[string]any) string {
	for _, k := range []string{"command", "file_path", "path", "pattern", "url", "query", "description", "prompt"} {
		if v, ok := input[k].(string); ok && v != "" {
			return v
		}
	}
	return ""
}
