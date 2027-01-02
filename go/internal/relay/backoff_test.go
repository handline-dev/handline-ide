package relay

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestTheWaitGrowsUntilALinkLasts(t *testing.T) {
	var b backoff
	for i, at := range []struct {
		lasted  time.Duration
		expired bool
		want    time.Duration
	}{
		{0, false, time.Second},
		{0, false, 2 * time.Second},
		{0, false, 4 * time.Second},
		{time.Second, true, time.Second}, // the first expiry goes on at once
		{time.Second, true, 2 * time.Second},
		{time.Second, true, 4 * time.Second},
		{0, false, 8 * time.Second},
		{time.Hour, true, time.Second}, // an expiry of a long link
		{time.Second, true, 2 * time.Second},
		{time.Hour, false, time.Second},
	} {
		if got := b.after(at.lasted, at.expired); got != at.want {
			t.Fatalf("step %d: waits %s, want %s", i, got, at.want)
		}
	}
	const expired = true
	for range 10 {
		b.after(time.Second, expired)
	}
	if got := b.after(time.Second, expired); got != time.Minute {
		t.Fatalf("waits %s, want a minute at most", got)
	}
}

// A relay that calls every new token expired is dialled with a new one each time, and after a longer wait each time.
func TestKeepWaitsLongerForARelayThatCallsEveryTokenExpired(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, req, nil)
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.WriteMessage(websocket.TextMessage, []byte(`{"type":"peers","peers":[]}`))
		_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(CodeExpired, "expired"), time.Now().Add(time.Second))
		_, _, _ = c.ReadMessage() // until the other end has read the close
	}))
	t.Cleanup(srv.Close)
	waits, renewals := make(chan time.Duration, 8), make(chan bool, 8)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		Keep(srv.URL, func(expired bool) (string, error) { renewals <- expired; return "m1:owner", nil }, keypair(t), NewListener(), stop,
			func(_ string, args ...any) { waits <- args[len(args)-1].(time.Duration) }, nil)
	}()
	first, second := <-waits, <-waits
	close(stop)
	<-done
	if first != time.Second || second != 2*time.Second {
		t.Fatalf("waited %s, then %s", first, second)
	}
	if asked, again := <-renewals, <-renewals; asked || !again {
		t.Fatalf("token(expired): %v, then %v", asked, again)
	}
}

// A relay may say a device was removed while the token held is still good: a new token is asked, which tells the account server's reason.
func TestKeepAsksANewTokenOfARelayThatRemovedIt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error":"removed"}`, http.StatusForbidden)
	}))
	t.Cleanup(srv.Close)
	renewals := make(chan bool, 8)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		Keep(srv.URL, func(renew bool) (string, error) { renewals <- renew; return "m1:owner", nil }, keypair(t), NewListener(), stop,
			func(string, ...any) {}, nil)
	}()
	first, second := <-renewals, <-renewals
	close(stop)
	<-done
	if first || !second {
		t.Fatalf("token(renew): %v, then %v", first, second)
	}
}
