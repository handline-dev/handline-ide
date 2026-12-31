package webtab

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/screenpipe"
)

// A pause made while a Continue is emptying the page stays, and the tab stays marked as a person's: it is told again to an app that
// comes back, and not shut as a free one.
func TestAPauseMadeDuringAContinueKeepsTheTabsMarks(t *testing.T) {
	for name, c := range map[string]struct{ another, same bool }{
		"nobody pauses it":       {},
		"another person pauses":  {another: true},
		"the same person clicks": {same: true},
	} {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			d := teamtest.Seed(t, home, "gp", "gp/ann")
			ann := teamtest.Key(t, home, "gp/ann")
			tabs := New()
			hub := &screenpipe.Hub{WebTab: tabs.Tab, TabUse: tabs.TabUse, TabHolder: tabs.Holder}
			var during func()
			tabs.Hooks = Hooks{Hold: hub.HoldTab, Held: hub.HeldTab, Unhold: hub.GiveBackLeftTab,
				Continue: func(agent, _ string, use uint64) error {
					return hub.GiveBackTab(agent, use, func() error { during(); return nil })
				}}
			dial := func() *peer { return dialPeer(t, tabs, hubServer(d, hub, ""), "founder") }
			serving, person := dial(), dial()
			result(t, serving.call("webtab.serve", `"request_id":"s"`))
			result(t, serving.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"u","title":"","endpoint":"http://127.0.0.1:4101/%s","request_id":"s1"`, token)))
			if _, _, err := tabs.assign("t1", ann, unlessUsed); err != nil {
				t.Fatal(err)
			}
			result(t, person.call("webtab.held", `"tab":"t1","request_id":"h1"`))
			during = func() {
				switch {
				case c.another:
					hub.HoldTab(ann, "Sam", tabs.TabUse(ann)) // local-ref-ok: a made-up holder
				case c.same:
					result(t, person.call("webtab.held", `"tab":"t1","request_id":"h2"`))
				}
			}
			result(t, serving.call("webtab.continue", `"tab":"t1","request_id":"c"`))
			want := c.another || c.same
			if held := hub.HeldTab(ann) != ""; held != want {
				t.Fatalf("held %v after the Continue, want %v", held, want)
			}
			tabs.mu.Lock()
			defer tabs.mu.Unlock()
			if tabs.taken["t1"] != want {
				t.Fatalf("marked as a person's: %v, want %v", tabs.taken["t1"], want)
			}
		})
	}
}
