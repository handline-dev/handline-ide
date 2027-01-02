package accountsrv

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/protected"
)

// keep writes a record in phase p whose sign-out, when it owes one, is at server.
func keep(t *testing.T, home, name string, p phase, server string) {
	t.Helper()
	r := record{Kept: Kept{Server: server, Key: "key", Device: "device"}}
	attempt := &Attempt{Server: server, DeviceCode: "code", ExpiresAt: time.Now().Add(time.Hour).Unix()}
	switch p {
	case signedOut:
		r = record{}
	case waiting:
		r = record{standing: standing{State: StateWaiting, Attempt: attempt}}
	case waitingEnded:
		r.standing = standing{State: StateWaiting, Reason: Ended, Since: 1, Attempt: attempt}
	case ended:
		r.standing = standing{State: StateRefused, Reason: Ended, Since: 1}
	case suspended:
		r.standing = standing{State: StateRefused, Reason: Suspended, Since: 1}
	case signingOut:
		r.State = StateSigningOut
	}
	s := protected.New(home)
	if p == signedOut {
		if err := s.Delete(NS, name); err != nil {
			t.Fatal(err)
		}
		return
	}
	b, _ := json.Marshal(r)
	if err := s.Put(NS, name, string(b)); err != nil {
		t.Fatal(err)
	}
}

var phaseNames = map[phase]string{signedOut: "signed out", waiting: "waiting", waitingEnded: "waiting from ended", signedIn: "signed in",
	ended: "ended", suspended: "suspended", signingOut: "signing out"}

func TestEveryStateTakesOrIgnoresEveryEvent(t *testing.T) {
	events := []string{"device started", "redeemed", "approved", "abandoned", "unauthorized", "suspension", "accepted", "sign out",
		"removed", "removal failed", "placed"}
	// Each row is a phase, each column an event; "-" changes nothing.
	const same, no, signing = "-", "refused: suspended", "refused: signing out"
	o, w, we, in, e, s, so := "signed out", "waiting", "waiting from ended", "signed in", "ended", "suspended", "signing out"
	want := map[phase][]string{
		signedOut:    {w, in, same, same, same, same, same, same, same, same, in},
		waiting:      {same, in, in, o, same, same, same, o, same, same, in},
		waitingEnded: {same, in, in, e, same, same, same, so, same, same, in},
		signedIn:     {same, same, same, same, e, s, same, so, same, same, same},
		ended:        {we, in, same, same, same, same, same, so, same, same, in},
		suspended:    {no, no, same, same, e, same, in, so, same, same, in},
		signingOut:   {signing, signing, same, same, o, same, same, same, o, same, signing},
	}
	home := scratch(t)
	for _, name := range []string{grantName, appKeyName} {
		for from, row := range want {
			for i, expected := range row {
				keep(t, home, name, from, "https://acct.test")
				var with func(*record)
				if event(i) == redeemed || event(i) == approved || event(i) == placed { // each brings a key
					with = func(r *record) { r.Server, r.Key = "https://acct.test", "next" }
				}
				moved, err := step(home, name, event(i), nil, with)
				got := phaseNames[read(home, name).phase()]
				switch {
				case errors.Is(err, ErrSuspended):
					got = no
				case errors.Is(err, ErrSigningOut):
					got = signing
				case err != nil:
					t.Fatal(err)
				case !moved:
					got = same
				}
				if got != expected {
					t.Errorf("%s: %s, %s: got %q, want %q", name, phaseNames[from], events[i], got, expected)
				}
			}
		}
	}
}

// removalServer answers a removal with what answer holds.
func removalServer(t *testing.T, answer func(w http.ResponseWriter, r *http.Request)) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(answer))
	t.Cleanup(srv.Close)
	return srv.URL
}

func refuse(w http.ResponseWriter, status int, code string) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
}

func TestASignOutIsAskedAgainUntilTheServerHasNothingLeft(t *testing.T) {
	home := scratch(t)
	var answer func(http.ResponseWriter)
	server := removalServer(t, func(w http.ResponseWriter, _ *http.Request) { answer(w) })
	for _, tc := range []struct {
		name   string
		answer func(http.ResponseWriter)
		state  State
		wait   time.Duration
	}{
		{"no answer", func(w http.ResponseWriter) { refuse(w, 503, "unavailable") }, StateSigningOut, unansweredRetry},
		{"refused", func(w http.ResponseWriter) { refuse(w, 403, "forbidden") }, StateSigningOut, refusedRetry},
		{"a proxy's 401", func(w http.ResponseWriter) { w.WriteHeader(401) }, StateSigningOut, refusedRetry},
		{"gone already", func(w http.ResponseWriter) { refuse(w, 401, "unauthorized") }, StateSignedOut, 0},
		{"removed", func(w http.ResponseWriter) { w.WriteHeader(204) }, StateSignedOut, 0},
	} {
		keep(t, home, grantName, signingOut, server)
		answer = tc.answer
		wait, _ := SettleSignOut(home)
		got := GrantStanding(home)
		if got.State != tc.state || wait != tc.wait {
			t.Fatalf("%s: %s, asked again in %s", tc.name, got.State, wait)
		}
		if tc.wait > 0 {
			if again, err := SettleSignOut(home); err != nil || again <= 0 || again > tc.wait {
				t.Fatalf("%s: asked before it was due: %s %v", tc.name, again, err)
			}
		}
		if _, usable := Load(home); usable {
			t.Fatalf("%s: the key of a sign-out is still used", tc.name)
		}
	}
}

func TestTheAppKeyIsRevokedUntilItIsGone(t *testing.T) {
	home := scratch(t)
	status := 503
	server := removalServer(t, func(w http.ResponseWriter, _ *http.Request) {
		if status == 204 {
			w.WriteHeader(204)
			return
		}
		refuse(w, status, "unavailable")
	})
	if err := SaveAppKey(home, AppKey{Server: server, Key: "app", Email: "o@x"}); err != nil {
		t.Fatal(err)
	}
	if err := SignOutApp(home); err != nil {
		t.Fatal(err)
	}
	if wait, err := SettleAppSignOut(home); err == nil || wait != unansweredRetry {
		t.Fatalf("%s %v", wait, err)
	}
	if got := AppStanding(home); got.State != StateSigningOut || got.Email != "o@x" {
		t.Fatalf("%+v", got)
	}
	keep(t, home, appKeyName, signingOut, server)
	status = 204
	if wait, err := SettleAppSignOut(home); err != nil || wait != 0 || AppStanding(home).State != StateSignedOut {
		t.Fatalf("%s %v %+v", wait, err, AppStanding(home))
	}
}

func TestALateRemovalLeavesTheNextSignInAlone(t *testing.T) {
	home := scratch(t)
	asked, release := make(chan struct{}, 2), make(chan struct{})
	first := make(chan struct{}, 1)
	first <- struct{}{}
	server := removalServer(t, func(w http.ResponseWriter, _ *http.Request) {
		asked <- struct{}{}
		select {
		case <-first: // the first to ask hangs until the other has finished and someone has signed in again
			<-release
		default:
		}
		w.WriteHeader(204)
	})
	keep(t, home, grantName, signingOut, server)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = SettleSignOut(home)
	}()
	<-asked
	if _, err := SettleSignOut(home); err != nil {
		t.Fatal(err)
	}
	next := Kept{Server: server, Device: "next", Key: "next"}
	if err := Save(home, next); err != nil {
		t.Fatal(err)
	}
	close(release)
	<-done
	if got, ok := Load(home); !ok || got != next {
		t.Fatalf("a late removal took the next sign-in: %+v %v", got, ok)
	}
}

func TestWhatTheServerSaysOfAStoredKeyMovesItsSignIn(t *testing.T) {
	home := scratch(t)
	status, code := 204, ""
	server := removalServer(t, func(w http.ResponseWriter, _ *http.Request) {
		if code == "" {
			w.WriteHeader(status)
			return
		}
		refuse(w, status, code)
	})
	if err := Save(home, Kept{Server: server, Device: "d", Key: "key"}); err != nil {
		t.Fatal(err)
	}
	moves := 0
	c := Stored(home, server, func() { moves++ })
	for _, tc := range []struct {
		status int
		code   string
		state  State
		reason Reason
		moves  int
	}{
		{204, "", StateSignedIn, "", 0},
		{401, "Unauthorized", StateSignedIn, "", 0}, // what a proxy's 401 reads as
		{403, "suspended", StateRefused, Suspended, 1},
		{503, "unavailable", StateRefused, Suspended, 1},
		{204, "", StateSignedIn, "", 2},
		{401, "unauthorized", StateRefused, Ended, 3},
		{204, "", StateRefused, Ended, 3},
	} {
		status, code = tc.status, tc.code
		_ = c.RemoveDevice("key", "other")
		got := GrantStanding(home)
		if got.State != tc.state || got.Reason != tc.reason || moves != tc.moves {
			t.Fatalf("after %d %s: %+v, %d moves", tc.status, tc.code, got, moves)
		}
		if _, ok := Load(home); !ok {
			t.Fatalf("after %d %s: a refused grant no longer loads", tc.status, tc.code)
		}
	}
	// A late answer about an old key says nothing of the new one.
	if err := Save(home, Kept{Server: server, Device: "d2", Key: "new"}); err != nil {
		t.Fatal(err)
	}
	status, code = 401, "unauthorized"
	_ = c.RemoveDevice("key", "other")
	if got := GrantStanding(home); got.State != StateSignedIn {
		t.Fatalf("an old key's refusal: %+v", got)
	}
}

func TestADeviceCodeIsKeptAndALateAnswerChangesNothing(t *testing.T) {
	home := scratch(t)
	soon := time.Now().Add(time.Hour).Unix()
	first := Attempt{DeviceCode: "first", UserCode: "A", ExpiresAt: soon}
	if got, err := Wait(home, first); err != nil || got != first {
		t.Fatalf("%+v %v", got, err)
	}
	if got, err := Wait(home, Attempt{DeviceCode: "second", ExpiresAt: soon}); err != nil || got != first {
		t.Fatalf("a second code replaced a good one: %+v %v", got, err)
	}
	if over, err := Abandon(home, "second"); err != nil || over {
		t.Fatalf("%v %v", over, err)
	}
	if over, err := Abandon(home, "first"); err != nil || !over {
		t.Fatalf("%v %v", over, err)
	}
	if ok, err := Approve(home, "first", Kept{Server: "https://acct.test", Key: "k"}); err != nil || ok {
		t.Fatalf("an abandoned code signed in: %v %v", ok, err)
	}
}

func TestLeavingAClusterKeepsTheOwnSignInAndASignOutStillOwed(t *testing.T) {
	home := scratch(t)
	for _, tc := range []struct {
		name string
		k    Kept
		out  bool
		left bool
	}{
		{"a place the cluster gave", Kept{Server: "https://acct.test", Key: "k"}, false, true},
		{"the home's own sign-in", Kept{Server: "https://acct.test", Key: "k", Own: true}, false, false},
		{"a sign-out still owed", Kept{Server: "https://acct.test", Key: "k"}, true, false},
	} {
		if err := Forget(home); err != nil {
			t.Fatal(err)
		}
		if err := Save(home, tc.k); err != nil {
			t.Fatal(err)
		}
		if tc.out {
			if _, err := SignOut(home); err != nil {
				t.Fatal(err)
			}
		}
		if err := Leave(home); err != nil {
			t.Fatal(err)
		}
		if left := GrantStanding(home).State == StateSignedOut; left != tc.left {
			t.Fatalf("%s: dropped %v", tc.name, left)
		}
	}
}
