package webtab

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/screenpipe"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// The app pictures an agent's web tab only while it is watched: the watch asks it on and off, its frames reach the watch and none after,
// only the app sends one, and the watch ends when the tab is no longer the agent's or the app stops serving. A person's input and who
// holds the page are told to the app.
func TestATabIsPicturedOnlyWhileWatched(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	tabs := New()
	server := func(agent string) *rpc.Server {
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		return s
	}
	a, w := dialPeer(t, tabs, server(ann), "agent"), dialPeer(t, tabs, server(""), "founder")
	if _, err := tabs.Watch(ann, func(screenpipe.Frame) {}, func() {}, nil); !errors.Is(err, screenpipe.ErrNotOpen) {
		t.Fatalf("a watch of no tab: %v", err)
	}
	result(t, w.call("webtab.serve", `"request_id":"s"`))
	set := func(n int) {
		result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"u","title":"","endpoint":"http://127.0.0.1:%d/%s","request_id":"s%d"`, 4100+n, token, n)))
	}
	use := func(id string, n int) {
		got := make(chan map[string]any, 1)
		go func() { got <- a.call("webtab.use", `"tab":"t1","request_id":"`+id+`"`) }()
		w.notice("webtab_user")
		set(n)
		result(t, <-got)
	}
	set(1)
	use("u1", 2)

	frames, ended, passkeys := make(chan screenpipe.Frame, 4), make(chan struct{}, 4), make(chan bool, 4)
	watch := func() func() {
		stop, err := tabs.Watch(ann, func(f screenpipe.Frame) { frames <- f }, func() { ended <- struct{}{} }, func(p bool) { passkeys <- p })
		if err != nil {
			t.Fatal(err)
		}
		if n := w.notice("webtab_watch"); n["tab"] != "t1" || n["on"] != true {
			t.Fatalf("watch on: %v", n)
		}
		return stop
	}
	frame := func(p *peer, id string) map[string]any {
		return p.call("webtab.frame", `"tab":"t1","data":"anBn","width":800,"height":600,"request_id":"`+id+`"`)
	}
	result(t, frame(w, "f0")) // nobody watches: dropped
	stop := watch()
	result(t, frame(w, "f1"))
	if f := <-frames; string(f.JPEG) != "jpg" || f.Width != 800 || f.Height != 600 {
		t.Fatalf("frame %+v", f)
	}
	result(t, w.call("webtab.passkey", `"tab":"t1","pending":true,"request_id":"p1"`))
	if p := <-passkeys; !p {
		t.Fatal("the app's word that the page waits on a passkey did not reach the watch")
	}
	if got := a.call("webtab.passkey", `"tab":"t1","pending":false,"request_id":"p2"`); errText(got) == "" {
		t.Fatalf("an agent said whether its page waits on a passkey: %v", got)
	}
	if got := frame(a, "f2"); errText(got) == "" {
		t.Fatalf("an agent sent a frame: %v", got)
	}
	if got := w.call("webtab.frame", `"tab":"t1","data":"anBn","width":0,"height":600,"request_id":"f3"`); errText(got) == "" {
		t.Fatalf("a frame of no size: %v", got)
	}
	stop()
	if n := w.notice("webtab_watch"); n["on"] != false {
		t.Fatalf("watch off: %v", n)
	}
	result(t, frame(w, "f4"))
	select {
	case f := <-frames:
		t.Fatalf("a frame after the watch ended: %+v", f)
	case <-time.After(50 * time.Millisecond):
	}

	stop = watch()
	if err := tabs.Input(ann, screenpipe.Input{Kind: "text", Text: "hi"}); err != nil {
		t.Fatal(err)
	}
	if n := w.notice("webtab_input"); n["tab"] != "t1" || n["event"].(map[string]any)["text"] != "hi" {
		t.Fatalf("input: %v", n)
	}
	tabs.Holder(ann, "Sam", nil)
	if n := w.notice("webtab_holder"); n["tab"] != "t1" || n["name"] != "Sam" {
		t.Fatalf("holder: %v", n)
	}
	tabs.Holder(ann, "", nil)
	if n := w.notice("webtab_holder"); n["name"] != nil {
		t.Fatalf("holder ended: %v", n)
	}
	result(t, a.call("webtab.release", `"request_id":"r1"`))
	w.notice("webtab_user")
	if n := w.notice("webtab_watch"); n["on"] != false {
		t.Fatalf("the app is not told the watch ended: %v", n)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("letting go of the tab did not end its watch")
	}
	stop() // after its end: tells nothing
	if err := tabs.Input(ann, screenpipe.Input{Kind: "text", Text: "x"}); !errors.Is(err, screenpipe.ErrNotOpen) {
		t.Fatalf("input to no tab: %v", err)
	}

	use("u2", 3)
	watch()
	tabs.Holder(ann, "Sam", nil)
	w.notice("webtab_holder")
	result(t, w.call("webtab.serve", `"request_id":"s8"`)) // a window that came back
	w.notice("webtab_user")
	if n := w.notice("webtab_holder"); n["name"] != "Sam" {
		t.Fatalf("a window that came back is not told who holds the tab: %v", n)
	}
	w.notice("webtab_watch")
	result(t, w.call("webtab.serve", `"stop":true,"request_id":"s9"`))
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("an app that stopped serving left the watch")
	}
	if got := w.call("webtab.frame", `"tab":"t1","data":"!!","width":1,"height":1,"request_id":"f9"`); !strings.Contains(errText(got), "base64") {
		t.Fatalf("a frame not in base64: %v", got)
	}
}
