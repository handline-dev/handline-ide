package webtab

import (
	"fmt"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// An app back after a drop names the user it last heard of: a daemon that knows another, or none, tells it so; one that agrees is quiet.
func TestAnAppIsToldTheUserItLastHeardOfIsGone(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/ann")
	ann := teamtest.Key(t, home, "gp/ann")
	server := func(agent string) *rpc.Server {
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		return s
	}
	endpoint := func(n int) string { return fmt.Sprintf("http://127.0.0.1:%d/%s", 4100+n, token) }
	set := func(w *peer, n int, heard string) {
		result(t, w.call("webtab.set", fmt.Sprintf(`"tab":"t1","url":"about:blank","title":"","endpoint":%q,"user":%q,"request_id":"s%d"`, endpoint(n), heard, n)))
	}

	// a restarted daemon knows no user of the tab
	fresh := New()
	w := dialPeer(t, fresh, server(""), "founder")
	result(t, w.call("webtab.serve", `"request_id":"s0"`))
	set(w, 1, ann)
	if u := w.notice("webtab_user"); u["tab"] != "t1" || u["agent"] != nil {
		t.Fatalf("restarted: %v", u)
	}

	// ann uses it: a set naming ann tells nothing, one naming another is told ann
	a := dialPeer(t, fresh, server(ann), "agent")
	used := make(chan map[string]any, 1)
	go func() { used <- a.call("webtab.use", `"tab":"t1","request_id":"u1"`) }()
	if u := w.notice("webtab_user"); u["agent"] != ann {
		t.Fatalf("use: %v", u)
	}
	set(w, 2, "")
	result(t, <-used)
	set(w, 3, ann)
	set(w, 4, "gp.bob")
	if u := w.notice("webtab_user"); u["tab"] != "t1" || u["agent"] != ann {
		t.Fatalf("another heard of: %v", u)
	}
	select {
	case m := <-w.notices:
		t.Fatalf("a set naming the user it has told %v", m)
	case <-time.After(300 * time.Millisecond):
	}
}
