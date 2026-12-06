package browser

import (
	"sync/atomic"
	"testing"
)

// Where names the page the agent works in, and Follow tells each move of it until stopped.
func TestWhereAndFollowThePage(t *testing.T) {
	b := testBrowser(t)
	srv := testSite(t)
	if _, _, ok := Where(t.TempDir()); ok {
		t.Error("no browser runs there")
	}
	var moves atomic.Int64
	stop, err := Follow(b.Dir, func() { moves.Add(1) }, func() { t.Error("ended while the browser runs") })
	if err != nil {
		t.Fatal(err)
	}
	p := page(t, b)
	if _, err := p.Open(srv.URL + "/two"); err != nil {
		t.Fatal(err)
	}
	until(t, "the page named", func() bool {
		url, title, ok := Where(b.Dir)
		return ok && url == srv.URL+"/two" && title == "Two"
	})
	until(t, "the move told", func() bool { return moves.Load() > 0 })
	stop()
	stop()
}
