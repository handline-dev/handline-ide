package browser

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/handline/handline/go/internal/screenpipe"
)

// Where names the page the agent works in and where its history goes, and Follow tells each move of it and whether it loads, until
// stopped. A person moves it through the cast as a browser's bar does.
func TestWhereAndFollowThePage(t *testing.T) {
	b := testBrowser(t)
	srv := testSite(t)
	slow := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }))
	t.Cleanup(slow.Close)
	t.Cleanup(slow.CloseClientConnections)
	if _, ok := Where(t.TempDir()); ok {
		t.Error("no browser runs there")
	}
	var moves atomic.Int64
	f, err := Follow(b.Dir, func() { moves.Add(1) }, func() { t.Error("ended while the browser runs") })
	if err != nil {
		t.Fatal(err)
	}
	p := page(t, b)
	if _, err := p.Open(srv.URL + "/two"); err != nil {
		t.Fatal(err)
	}
	until(t, "the page named", func() bool {
		s, ok := Where(b.Dir)
		return ok && s.URL == srv.URL+"/two" && s.Title == "Two" && s.CanBack && !s.CanForward
	})
	until(t, "the move told", func() bool { return moves.Load() > 0 })
	cast, err := OpenCast(b.Dir)
	if err != nil {
		t.Fatal(err)
	}
	defer cast.Stop()
	nav := func(how, url string) error { return cast.Input(screenpipe.Input{Kind: "nav", Go: how, URL: url}) }
	spot := func() Spot { s, _ := Where(b.Dir); return s }
	if err := nav("forward", ""); err == nil {
		t.Error("forward from the last page")
	}
	if err := nav("open", slow.URL); err != nil {
		t.Fatal(err)
	}
	until(t, "the slow page loading", func() bool { return f.Loading(spot().ID) })
	if err := nav("stop", ""); err != nil {
		t.Fatal(err)
	}
	until(t, "the load stopped", func() bool { return !f.Loading(spot().ID) })
	if err := nav("back", ""); err != nil {
		t.Fatal(err)
	}
	until(t, "the page before, with one to go forward to", func() bool {
		s := spot()
		return s.CanForward && s.URL != srv.URL+"/two" && !f.Loading(s.ID)
	})
	if err := nav("forward", ""); err != nil {
		t.Fatal(err)
	}
	until(t, "forward again", func() bool { s := spot(); return s.URL == srv.URL+"/two" && !s.CanForward })
	if err := nav("reload", ""); err != nil {
		t.Fatal(err)
	}
	f.Stop()
	f.Stop()
}
