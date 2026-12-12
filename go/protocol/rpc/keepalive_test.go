package rpc

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// A client that answers no ping is hung up once it has been silent for the time given; one that answers stays.
func TestAClientThatAnswersNoPingIsHungUp(t *testing.T) {
	for _, answers := range []bool{true, false} {
		ended := make(chan error, 1)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ws, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
			if err != nil {
				return
			}
			tr := NewWSTransport(ws)
			done := make(chan struct{})
			defer close(done)
			go tr.KeepAlive(200*time.Millisecond, done)
			_, err = tr.ReadMessage(time.Minute)
			ended <- err
		}))
		cl, resp, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(srv.URL, "http"), nil)
		if resp != nil {
			resp.Body.Close()
		}
		if err != nil {
			t.Fatal(err)
		}
		if answers {
			go func() { _, _, _ = cl.ReadMessage() }() // a read answers the pings
		}
		select {
		case err := <-ended:
			if answers {
				t.Errorf("a client answering pings was hung up: %v", err)
			}
		case <-time.After(time.Second):
			if !answers {
				t.Error("a silent client was not hung up")
			}
		}
		cl.Close()
		srv.Close()
	}
}
