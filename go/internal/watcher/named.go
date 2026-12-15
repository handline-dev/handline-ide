package watcher

import "github.com/handline/handline/go/kit/addr"

// A notice is read by the app's main process, which has no directory: its words carry names, not keys.

// named is text with each <@key> written out as @ and its name.
func named(q addr.Q, text string) string { return addr.Render(q, addr.Who{}, text) }
