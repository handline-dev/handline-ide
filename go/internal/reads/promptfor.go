package reads

import (
	"bytes"
	"slices"

	"github.com/handline/handline/go/data/stream"
)

// promptFor is prompt p with the choices the person the reads are for can take: only an owner can allow always (prompt.answer), so
// anyone else is not offered it.
func (e *Env) promptFor(p map[string]any) (map[string]any, error) {
	owner, err := e.personIsOwner()
	if err != nil {
		return nil, err
	}
	if !owner {
		dropAlways(p)
	}
	return p, nil
}

// promptItemFor is promptItemOf with the prompt's choices as promptFor gives them.
func (e *Env) promptItemFor(agent string, b row) (map[string]any, error) {
	item := promptItemOf(agent, b)
	prompt, err := e.promptFor(item["prompt"].(map[string]any))
	item["prompt"] = prompt
	return item, err
}

// dropAlways takes "always" out of p's choices, and the "once" that only means something beside it; false when p does not offer it.
func dropAlways(p map[string]any) bool {
	options, _ := p["options"].([]any)
	kept := slices.DeleteFunc(slices.Clone(options), func(o any) bool { return optionKey(o) == "always" })
	if len(kept) == len(options) {
		return false
	}
	for _, o := range kept {
		if optionKey(o) == "allow" {
			o.(map[string]any)["label"] = "Allow"
		}
	}
	p["options"] = kept
	return true
}

func optionKey(o any) string {
	m, _ := o.(map[string]any)
	k, _ := m["key"].(string)
	return k
}

// promptEventFor is an event whose data has a prompt (agent.detail, a chat's prompt item, alone or as a chat.line) as person reads it (promptFor); nil, read as
// logged, when nothing in it differs. A person whose role cannot be read is not offered always.
func (e *Env) promptEventFor(person string, ev *stream.Event) *stream.Event {
	if ev.Topic != "agents" && ev.Topic != "chat" || !bytes.Contains(ev.Data, []byte(`"always"`)) {
		return nil
	}
	data, ok := decoded(ev)
	if !ok {
		return nil
	}
	from := data
	if item, ok := data["item"].(map[string]any); ok {
		from = item
	}
	p, _ := from["prompt"].(map[string]any)
	if p == nil {
		return nil
	}
	if owner, err := e.For(person).personIsOwner(); err == nil && owner || !dropAlways(p) {
		return nil
	}
	return withData(ev, data)
}
