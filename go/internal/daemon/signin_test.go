package daemon

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
)

// signInServer is an account server that answers a stored key as mode says and approves every device code.
type signInServer struct {
	url  string
	mode atomic.Value // "", "unauthorized", "suspended" or "down"
}

func newSignInServer(t *testing.T) *signInServer {
	t.Helper()
	s := &signInServer{}
	s.mode.Store("")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/signin/device":
			fmt.Fprint(w, `{"device_code":"next","user_code":"NEXT","interval":1}`)
			return
		case "/v1/signin/token":
			fmt.Fprint(w, `{"cluster":"c1","device":{"id":"d2","key":"approved"},"account":{"email":"o@x"}}`)
			return
		}
		switch s.mode.Load() {
		case "unauthorized":
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, `{"error":"unauthorized"}`)
		case "suspended":
			w.WriteHeader(http.StatusForbidden)
			fmt.Fprint(w, `{"error":"suspended"}`)
		case "down":
			w.WriteHeader(http.StatusServiceUnavailable)
			fmt.Fprint(w, `{"error":"unavailable"}`)
		default:
			if r.Method == http.MethodDelete {
				w.WriteHeader(http.StatusNoContent)
				return
			}
			fmt.Fprint(w, `{"token":"t","expires_at":1,"devices":[],"members":[]}`)
		}
	}))
	t.Cleanup(srv.Close)
	s.url = srv.URL
	return s
}

// keepSignIn keeps a grant of home at s, then has the server say what mode does of it.
func (s *signInServer) keepSignIn(t *testing.T, home, mode string) {
	t.Helper()
	if err := accountsrv.Save(home, accountsrv.Kept{Server: s.url, Device: "d1", Key: "key", Email: "o@x", Own: true}); err != nil {
		t.Fatal(err)
	}
	if mode != "" {
		s.mode.Store(mode)
		_ = accountsrv.Stored(home, s.url, nil).RemoveDevice("key", "another")
	}
}

// A daemon that starts again goes on from the sign-in it finds: it polls a code still good, settles a sign-out, asks whether a
// suspension is over, and leaves the rest as it is.
func TestARestartGoesOnFromEachStateOfTheSignIn(t *testing.T) {
	t.Parallel()
	code := func(expires time.Duration) accountsrv.Attempt {
		return accountsrv.Attempt{DeviceCode: "next", UserCode: "NEXT", Interval: 1, ExpiresAt: time.Now().Add(expires).Unix()}
	}
	wait := func(t *testing.T, s *signInServer, home string, expires time.Duration) {
		a := code(expires)
		a.Server = s.url
		if _, err := accountsrv.Wait(home, a); err != nil {
			t.Fatal(err)
		}
	}
	signOut := func(t *testing.T, s *signInServer, home string) {
		s.keepSignIn(t, home, "")
		if _, err := accountsrv.SignOut(home); err != nil {
			t.Fatal(err)
		}
	}
	for name, tc := range map[string]struct {
		before func(t *testing.T, s *signInServer, home string)
		state  accountsrv.State
		reason accountsrv.Reason
	}{
		"signed out": {func(*testing.T, *signInServer, string) {}, accountsrv.StateSignedOut, ""},
		"waiting": {func(t *testing.T, s *signInServer, home string) { wait(t, s, home, time.Hour) },
			accountsrv.StateSignedIn, ""},
		"waiting on a code that expired": {func(t *testing.T, s *signInServer, home string) { wait(t, s, home, -time.Second) },
			accountsrv.StateSignedOut, ""},
		"waiting after a refusal": {func(t *testing.T, s *signInServer, home string) {
			s.keepSignIn(t, home, "unauthorized")
			s.mode.Store("")
			wait(t, s, home, time.Hour)
		}, accountsrv.StateSignedIn, ""},
		"signed in": {func(t *testing.T, s *signInServer, home string) { s.keepSignIn(t, home, "") }, accountsrv.StateSignedIn, ""},
		"ended": {func(t *testing.T, s *signInServer, home string) { s.keepSignIn(t, home, "unauthorized") },
			accountsrv.StateRefused, accountsrv.Ended},
		"suspended": {func(t *testing.T, s *signInServer, home string) { s.keepSignIn(t, home, "suspended") },
			accountsrv.StateRefused, accountsrv.Suspended},
		"suspension lifted": {func(t *testing.T, s *signInServer, home string) {
			s.keepSignIn(t, home, "suspended")
			s.mode.Store("")
		}, accountsrv.StateSignedIn, ""},
		"signing out": {signOut, accountsrv.StateSignedOut, ""},
		"signing out, no answer": {func(t *testing.T, s *signInServer, home string) {
			signOut(t, s, home)
			s.mode.Store("down")
		}, accountsrv.StateSigningOut, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			s := newSignInServer(t)
			cfg := tlsConfig(t, t.TempDir())
			cfg.AccountServer = s.url
			tc.before(t, s, cfg.Home)
			daemon, err := Start(cfg)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(daemon.Close)
			until(t, string(tc.state), func() bool {
				at := accountsrv.GrantStanding(cfg.Home)
				asked := tc.state != accountsrv.StateSigningOut || at.RetryAt > time.Now().Unix()
				return at.State == tc.state && at.Reason == tc.reason && asked
			})
			st, _ := daemon.signInStatus()
			if st["state"] != tc.state || st["signed_in"] != (tc.state == accountsrv.StateSignedIn || tc.state == accountsrv.StateRefused) {
				t.Fatalf("signin.status: %v", st)
			}
		})
	}
}

// A sign-in refused by name: from a suspended account, and while a sign-out the server does not take is still owed.
func TestSigningInIsRefusedByNameAndSigningOutGoesOn(t *testing.T) {
	t.Parallel()
	s := newSignInServer(t)
	cfg := tlsConfig(t, t.TempDir())
	cfg.AccountServer = s.url
	daemon, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(daemon.Close)
	refused := func(why string) {
		t.Helper()
		_, err := daemon.startSignIn("", "")
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Fatalf("start: %v, want %s", err, why)
		}
	}
	s.keepSignIn(t, cfg.Home, "suspended")
	refused("suspended")
	s.mode.Store("down")
	if err := daemon.signOut(); err != nil {
		t.Fatal(err)
	}
	st, _ := daemon.signInStatus()
	if st["state"] != accountsrv.StateSigningOut || st["signed_in"] != false || st["email"] != "o@x" {
		t.Fatalf("after signing out unanswered: %v", st)
	}
	refused("signing_out")
	s.mode.Store("")
	if _, err := daemon.startSignIn("", ""); err != nil {
		t.Fatalf("once the server answers: %v", err)
	}
}

func TestCancelSignInDiscardsInFlightGrant(t *testing.T) {
	t.Parallel()
	pollStarted, releasePoll := make(chan struct{}), make(chan struct{})
	release := sync.OnceFunc(func() { close(releasePoll) })
	started := sync.OnceFunc(func() { close(pollStarted) })
	var codes atomic.Int32
	accountServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v1/signin/device":
			if codes.Add(1) == 1 {
				fmt.Fprint(response, `{"device_code":"first","user_code":"FIRST","interval":1}`)
				return
			}
			fmt.Fprint(response, `{"device_code":"second","user_code":"SECOND","interval":60}`)
		case "/v1/signin/token":
			started()
			<-releasePoll
			fmt.Fprint(response, `{"cluster":"new-cluster","device":{"id":"new-device","key":"new-key"}}`)
		case "/v1/devices/gone":
			response.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(response, `{"error":"unauthorized"}`)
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
	if err := daemon.account(accountServer.URL).RemoveDevice(kept.Key, "gone"); err == nil { // the server ends the key
		t.Fatal("no refusal")
	}
	begin := func(id, want string) {
		t.Helper()
		result := rpcAs(owner, "signin.start", fmt.Sprintf(`{"request_id":%q}`, id))["result"].(map[string]any)
		if pending, ok := result["pending"].(map[string]any); !ok || pending["user_code"] != want || result["reason"] != "ended" {
			t.Fatalf("sign-in did not start: %v", result)
		}
	}
	begin("start-first", "FIRST")
	_, statusChanged := daemon.signInStatus()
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
	if status["pending"] != nil || status["error"] != nil || status["state"] != accountsrv.StateRefused {
		t.Fatalf("after cancellation: %v", status)
	}
	cancel("no-pending", noPendingAttempt)

	begin("start-second", "SECOND")
	cancel("cancel-first", accepted) // Retrying the first cancellation leaves the second attempt in place.
	release()
	time.Sleep(100 * time.Millisecond) // the first poll's answer arrives

	status, _ = daemon.signInStatus()
	if second, ok := status["pending"].(map[string]any); !ok || second["user_code"] != "SECOND" {
		t.Fatalf("late grant disturbed the new attempt: %v", status)
	}
	if current, ok := accountsrv.Load(cfg.Home); !ok || current.Device != kept.Device || current.Key != kept.Key {
		t.Fatal("late grant replaced the existing session")
	}
	cancel("cancel-second", accepted)
}
