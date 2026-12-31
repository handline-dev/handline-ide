package screenpipe

import (
	"testing"
	"time"
)

// A holder who takes the page again while it is being given back was told they have it: it stays theirs.
func TestAPageTakenAgainWhileGivenBackStaysHeld(t *testing.T) {
	for name, again := range map[string]func(t *testing.T, w *world, p *client){
		"a take": func(t *testing.T, _ *world, p *client) { result(t, p.call("screen.take", page+req())) },
		"a click in the tab": func(_ *testing.T, w *world, _ *client) {
			w.hub.HoldTab("a1", w.hub.HeldTab("a1"), 0)
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.hub.WebTab = func(string) string { return "t1" }
			w.openTab()
			p := dial(t, w.founder, "founder")
			result(t, p.call("screen.attach", page))
			result(t, p.call("screen.take", page+req()))
			if err := w.hub.GiveBackTab("a1", 0, func() error { again(t, w, p); return nil }); err != nil {
				t.Fatal(err)
			}
			if w.hub.HeldTab("a1") == "" {
				t.Fatal("the give-back under way ended the newer take")
			}
			if err := w.hub.GiveBackTab("a1", 0, nil); err != nil {
				t.Fatal(err)
			}
			if who := w.hub.HeldTab("a1"); who != "" {
				t.Fatalf("still held by %q", who)
			}
		})
	}
}

// releasing runs atRelease as what was typed into the source is cleared.
type releasing struct {
	*fake
	atRelease *func()
}

func (r releasing) Release() error {
	if f := *r.atRelease; f != nil {
		*r.atRelease = nil
		f()
	}
	return r.fake.Release()
}

// A page taken again while the idle wait gives it back stays held, and waits its idle time anew.
func TestAPageTakenAgainWhileItIdlesOutIsGivenBackLater(t *testing.T) {
	w := newWorld(t)
	now := time.Unix(1000, 0)
	var fire []func()
	w.hub.Now = func() time.Time { return now }
	w.hub.IdleGiveBack = func(string) time.Duration { return 30 * time.Second }
	w.hub.After = func(_ time.Duration, f func()) func() {
		fire = append(fire, f)
		return func() {}
	}
	var atRelease func()
	w.hub.Open = func(string, string) (Source, error) { return releasing{w.src, &atRelease}, nil }
	p := dial(t, w.founder, "founder")
	result(t, p.call("screen.attach", page))
	result(t, p.call("screen.take", page+req()))
	held := func() bool { return w.hub.holder(key{"a1", "browser"})["kind"] == "person" }
	atRelease = func() { result(t, p.call("screen.take", page+req())) }
	now = now.Add(30 * time.Second)
	armed := len(fire)
	fire[armed-1]()
	if !held() {
		t.Fatal("the idle give-back ended the newer take")
	}
	if len(fire) != armed+1 {
		t.Fatalf("%d idle waits after the newer take, want one more than %d", len(fire), armed)
	}
	now = now.Add(30 * time.Second)
	fire[armed]()
	if held() {
		t.Fatal("the newer take never idles out")
	}
}
