package daemon

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
)

func TestCancelSignInDiscardsInFlightGrant(t *testing.T) {
	t.Parallel()
	pollStarted, releasePoll := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(releasePoll) })
	accountServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/signin/device":
			fmt.Fprint(response, `{"device_code":"second","user_code":"SECOND","interval":60}`)
		case "/v1/signin/token":
			close(pollStarted)
			<-releasePoll
			fmt.Fprint(response, `{"cluster":"new-cluster","device":{"id":"new-device","key":"new-key"}}`)
		default:
			http.NotFound(response, request)
		}
	}))
	defer accountServer.Close()
	defer release()

	cfg := tlsConfig(t, t.TempDir())
	cfg.AccountServer = accountServer.URL
	daemon, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(daemon.Close)
	kept := accountsrv.Kept{Server: accountServer.URL, Device: "existing-device", Key: "existing-key", Own: true}
	if err := accountsrv.Save(cfg.Home, kept); err != nil {
		t.Fatal(err)
	}
	pairingCode, _ := pairCode(daemon.dev)
	joined := joinAs(t, daemon, pairingCode, "owner-phone", "ios", "")["result"].(map[string]any)
	owner := helloAs(t, daemon, joined["token"].(string))

	pending := &pendingSignIn{
		code:    accountsrv.DeviceCode{DeviceCode: "first", UserCode: "FIRST", Interval: 1},
		expires: time.Now().Add(time.Minute),
		done:    make(chan struct{}),
	}
	daemon.signin.mu.Lock()
	daemon.signin.pending = pending
	daemon.signin.mu.Unlock()
	_, statusChanged := daemon.signInStatus()
	pollFinished := make(chan struct{})
	go func() {
		defer close(pollFinished)
		daemon.pollSignIn(accountsrv.New(accountServer.URL), pending, "public-key")
	}()
	select {
	case <-pollStarted:
	case <-time.After(hangWait):
		t.Fatal("poll did not start")
	}

	const accepted, noPendingAttempt = true, false
	cancel := func(requestID string, wantAccepted bool) {
		t.Helper()
		reply := rpcAs(owner, "signin.cancel", fmt.Sprintf(`{"request_id":%q}`, requestID))
		if result, ok := reply["result"].(map[string]any); !ok || result["accepted"] != wantAccepted {
			t.Fatalf("signin.cancel = %v, want accepted %v", reply, wantAccepted)
		}
	}
	cancel("cancel-first", accepted)
	select {
	case <-statusChanged:
	default:
		t.Fatal("cancellation did not wake status waiters")
	}
	status, _ := daemon.signInStatus()
	if status["pending"] != nil || status["error"] != nil || status["signed_in"] != true {
		t.Fatalf("after cancellation: %v", status)
	}
	cancel("no-pending", noPendingAttempt)

	started := rpcAs(owner, "signin.start", `{"request_id":"start-second"}`)["result"].(map[string]any)
	if second, ok := started["pending"].(map[string]any); !ok || second["user_code"] != "SECOND" {
		t.Fatalf("new sign-in did not start: %v", started)
	}
	cancel("cancel-first", accepted) // Retrying the first cancellation leaves the second attempt in place.
	release()
	select {
	case <-pollFinished:
	case <-time.After(hangWait):
		t.Fatal("cancelled poll did not finish")
	}

	status, _ = daemon.signInStatus()
	if second, ok := status["pending"].(map[string]any); !ok || second["user_code"] != "SECOND" {
		t.Fatalf("late grant disturbed the new attempt: %v", status)
	}
	if current, ok := accountsrv.Load(cfg.Home); !ok || current.Device != kept.Device || current.Key != kept.Key {
		t.Fatal("late grant replaced the existing session")
	}
	cancel("cancel-second", accepted)
}
