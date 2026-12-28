package accountsrv

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

func scratch(t *testing.T) string {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	return t.TempDir()
}

func TestTheGrantAndStaticKeyAreKeptWhereNoSessionReads(t *testing.T) {
	home := scratch(t)
	if _, ok := Load(home); ok {
		t.Fatal("a grant before any sign-in")
	}
	k := Kept{Server: "https://acct.test", Cluster: "c1", Device: "d1", Key: "hld_x", Owner: true}
	if err := Save(home, k); err != nil {
		t.Fatal(err)
	}
	if got, ok := Load(home); !ok || got != k {
		t.Fatalf("got %+v %v", got, ok)
	}
	a, err := StaticKey(home)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := StaticKey(home)
	if !bytes.Equal(a.Private, b.Private) || len(a.Public) != 32 {
		t.Fatal("the static key changed between reads")
	}
	if err := Forget(home); err != nil {
		t.Fatal(err)
	}
	if _, ok := Load(home); ok {
		t.Fatal("a grant after Forget")
	}
	if c, _ := StaticKey(home); !bytes.Equal(c.Public, a.Public) {
		t.Fatal("Forget dropped the static key the devices know")
	}
	dir := filepath.Join(protected.New(home).Root, NS)
	if !slices.Contains(sessiontoken.New(home).HiddenFolders(), dir) {
		t.Fatalf("%s is not hidden from sessions", dir)
	}
}

func TestSignInPollsUntilApprovedAndTheDeviceCallsCarryTheKey(t *testing.T) {
	polls, tokens := 0, 0
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("POST /v1/signin/device", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]any{"device_code": "dc", "user_code": "ABCD", "verification_uri_complete": "https://x/device?c=ABCD", "interval": 5})
	})
	mux.HandleFunc("POST /v1/signin/token", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			DeviceCode string `json:"device_code"`
			Device     struct {
				EncPub string `json:"enc_pub"`
			} `json:"device"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		if polls++; polls == 1 {
			reply(w, 400, map[string]any{"error": "authorization_pending"})
			return
		}
		if b.DeviceCode != "dc" || b.Device.EncPub != "PUB" {
			reply(w, 400, map[string]any{"error": "invalid_grant"})
			return
		}
		reply(w, 200, map[string]any{"account": map[string]any{"id": "a1", "email": "o@x"}, "cluster": "c1",
			"device": map[string]any{"id": "d1", "key": "hld_k", "owner": true}})
	})
	mux.HandleFunc("POST /v1/relay-token", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer hld_k" {
			reply(w, 401, map[string]any{"error": "unauthorized"})
			return
		}
		tokens++
		reply(w, 200, map[string]any{"token": "v1.p.s", "expires_at": time.Now().Add(24 * time.Hour).Unix()})
	})
	mux.HandleFunc("DELETE /v1/devices/{id}", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 404, map[string]any{"error": "not_found"})
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := New(srv.URL)
	d, err := c.StartSignIn("desktop")
	if err != nil || d.UserCode != "ABCD" {
		t.Fatalf("%+v %v", d, err)
	}
	if _, err := c.PollSignIn(d.DeviceCode, "desktop", "PUB", ""); !Is(err, "authorization_pending") {
		t.Fatalf("first poll: %v", err)
	}
	g, err := c.PollSignIn(d.DeviceCode, "desktop", "PUB", "")
	if err != nil || g.Device.Key != "hld_k" || !g.Device.Owner || g.Cluster != "c1" {
		t.Fatalf("%+v %v", g, err)
	}
	ts := &Tokens{C: c, Key: g.Device.Key}
	for range 2 {
		if tok, err := ts.Get(); err != nil || tok != "v1.p.s" {
			t.Fatalf("%q %v", tok, err)
		}
	}
	if tokens != 1 {
		t.Fatalf("asked for %d tokens, want one kept", tokens)
	}
	if err := c.RemoveDevice("hld_k", "gone"); err != nil {
		t.Fatalf("removing a device already gone: %v", err)
	}
	if _, err := (&Tokens{C: c, Key: "wrong"}).Get(); !Is(err, "unauthorized") {
		t.Fatalf("a wrong key: %v", err)
	}
}

func TestALoopbackCodeGoesWithItsVerifierAndALeaveTakenOrGoneIsDone(t *testing.T) {
	verifier, challenge := PKCE()
	sum := sha256.Sum256([]byte(verifier))
	if len(verifier) != 43 || challenge != base64.RawURLEncoding.EncodeToString(sum[:]) {
		t.Fatalf("verifier %q challenge %q", verifier, challenge)
	}
	if again, _ := PKCE(); again == verifier {
		t.Fatal("two sign-ins got one verifier")
	}
	mux := http.NewServeMux()
	reply := func(w http.ResponseWriter, status int, v any) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("POST /v1/signin/token", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Code     string `json:"code"`
			Verifier string `json:"code_verifier"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b)
		if b.Code != "c" || b.Verifier != verifier {
			reply(w, 400, map[string]any{"error": "invalid_grant"})
			return
		}
		reply(w, 200, map[string]any{"cluster": "c1", "device": map[string]any{"id": "d1", "key": "hld_k"}})
	})
	mux.HandleFunc("DELETE /v1/membership", func(w http.ResponseWriter, r *http.Request) {
		switch r.Header.Get("Authorization") {
		case "Bearer member":
			w.WriteHeader(204)
		case "Bearer owner":
			reply(w, 403, map[string]any{"error": "forbidden"})
		default:
			reply(w, 401, map[string]any{"error": "unauthorized"})
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := New(srv.URL)
	if g, err := c.FinishSignIn("c", verifier, "desktop", "PUB", ""); err != nil || g.Device.Key != "hld_k" {
		t.Fatalf("%+v %v", g, err)
	}
	if _, err := c.FinishSignIn("c", "other", "desktop", "PUB", ""); !Is(err, "invalid_grant") {
		t.Fatalf("another verifier: %v", err)
	}
	for key, refused := range map[string]bool{"member": false, "gone": false, "owner": true} {
		if err := c.Leave(key); (err != nil) != refused || (refused && !Refused(err)) {
			t.Fatalf("leave with %s: %v", key, err)
		}
	}
}

// A link's account server is one this install uses already, in this install's own spelling of it: Handline's, the one it is set to,
// one it is signed in at, or http on loopback, a test's. Any other, however it is written to look like one of those, is refused.
func TestALinkBringsNoAccountServerIn(t *testing.T) {
	t.Setenv("HANDLINE_ACCOUNT_SERVER", "https://staging.test/")
	for as, want := range map[string]string{
		"":                             Production,
		Production:                     Production,
		"https://API.handline.dev/":    Production,
		"https://u:p@api.handline.dev": Production, // local-ref-ok: a host after userinfo
		"https://staging.test":         "https://staging.test/",
		"https://kept.test":            "https://kept.test",
		"http://127.0.0.1:8787":        "http://127.0.0.1:8787",
		"http://u@localhost:8787/#x":   "http://localhost:8787",
		"http://[::1]:8787":            "http://[::1]:8787",
	} {
		if got, err := LinkServer(as, "", "https://kept.test"); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", as, got, err, want)
		}
	}
	for _, as := range []string{
		"https://evil.example",
		"https://api.handline.dev.evil.example",
		"https://api.handline.dev@evil.example", // local-ref-ok: a host after userinfo
		"https://evil.example#@api.handline.dev",
		"https://evil.example/?https://api.handline.dev",
		"https://api.handline.dev:8443",
		"https://127.0.0.1:8787",
		"https://kept.test.evil.example",
		"http://evil.example",
		"http://127.0.0.1.evil.example",
		"http://127.0.0.1:80@evil.example", // local-ref-ok: a host after userinfo
		"//evil.example",
		"evil.example",
	} {
		if got, err := LinkServer(as, "", "https://kept.test"); err == nil {
			t.Errorf("%q was taken as %q", as, got)
		}
	}
	t.Setenv("HANDLINE_ACCOUNT_SERVER", "")
	if got, err := LinkServer("https://staging.test"); err == nil {
		t.Errorf("an account server no longer set was taken as %q", got)
	}
}

// The ML-KEM key stays the same between reads, and a key made before it keeps its X25519 key and gets one that then stays.
func TestAStaticKeyMadeBeforeTheMLKEMKeyKeepsItsX25519KeyAndGetsOne(t *testing.T) {
	home := scratch(t)
	first, err := StaticKey(home)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := StaticKey(home)
	if !bytes.Equal(first.Kem.Bytes(), again.Kem.Bytes()) {
		t.Fatal("the ML-KEM key changed between reads")
	}
	old, _ := json.Marshal(map[string]string{"Private": base64.RawURLEncoding.EncodeToString(first.Private),
		"Public": base64.RawURLEncoding.EncodeToString(first.Public)})
	if err := protected.New(home).Put(NS, staticName, string(old)); err != nil {
		t.Fatal(err)
	}
	upgraded, err := StaticKey(home)
	if err != nil || !bytes.Equal(upgraded.Public, first.Public) || upgraded.Kem == nil {
		t.Fatalf("upgraded %v, %v", upgraded, err)
	}
	if after, _ := StaticKey(home); !bytes.Equal(after.Kem.Bytes(), upgraded.Kem.Bytes()) {
		t.Fatal("the ML-KEM key made for an older key did not stay")
	}
}

// Callers that ask for the first key together (a daemon and an hl command, each its own handle on the store) all get the one key the
// entry's lock lets the first of them make.
func TestEveryAskerOfAFirstKeyGetsTheSameOne(t *testing.T) {
	home := scratch(t)
	const askers = 8
	doors, statics := make([][]byte, askers), make([][]byte, askers)
	var wg sync.WaitGroup
	for i := range askers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if key, err := DoorSigner(home); err == nil {
				doors[i] = key.Bytes()
			}
			if key, err := StaticKey(home); err == nil {
				statics[i] = key.Private
			}
		}()
	}
	wg.Wait()
	for i := range askers {
		if len(doors[i]) == 0 || !bytes.Equal(doors[i], doors[0]) {
			t.Fatalf("asker %d got a different identity key", i)
		}
		if len(statics[i]) == 0 || !bytes.Equal(statics[i], statics[0]) {
			t.Fatalf("asker %d got a different static key", i)
		}
	}
}
