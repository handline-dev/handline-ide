package watcher

import "github.com/handline/handline/go/kit/addr"

// A notice is read by the app's main process, which has no directory: its words carry names, not keys.

// nameOf is the name anyone would use for key.
func nameOf(q addr.Q, key string) string { return addr.Name(q, addr.Who{}, key) }

// named is text with each <@key> written out as @ and its name.
func named(q addr.Q, text string) string { return addr.Render(q, addr.Who{}, text) }

// withName sets data's agent_name when key has a name other than itself.
func withName(q addr.Q, data map[string]any, key string) map[string]any {
	if key == "" {
		return data
	}
	if n := nameOf(q, key); n != key {
		data["agent_name"] = n
	}
	return data
}
