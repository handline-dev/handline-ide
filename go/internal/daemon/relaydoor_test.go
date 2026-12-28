package daemon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/devices"
)

// startSignedIn is a master signed in at a test account server, its relay door open.
func startSignedIn(t *testing.T, set ...func(*Config)) (*Daemon, *accounttest.Server) {
	t.Helper()
	as := accounttest.Start()
	t.Cleanup(as.Close)
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"}
	cfg.AccountServer = as.URL
	for _, f := range set {
		f(&cfg)
	}
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d, as
}

func signedIn(t *testing.T, d *Daemon) map[string]any {
	t.Helper()
	deadline := time.Now().Add(hangWait)
	for {
		st, changed := d.signInStatus()
		if st["signed_in"] == true || time.Now().After(deadline) {
			return st
		}
		select {
		case <-changed:
		case <-time.After(time.Second):
		}
	}
}

// failCalls has the account server fail each call of method and path that starts with call, for which fails says so.
func failCalls(as *accounttest.Server, call string, fails func() bool) {
	f := func(r *http.Request) bool { return strings.HasPrefix(r.Method+" "+r.URL.Path, call) && fails() }
	as.Fail.Store(&f)
}

// once is true the first time it is called.
func once() func() bool {
	var called atomic.Bool
	return func() bool { return !called.Swap(true) }
}

// A poll the account server fails does not end the sign-in: the next one is approved.
func TestASignInOutlivesAPollThatFails(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t)
	failed := once()
	failCalls(as, "POST /v1/signin/token", failed)
	if _, err := d.startSignIn("", ""); err != nil {
		t.Fatal(err)
	}
	if st := signedIn(t, d); st["signed_in"] != true || st["error"] != nil || failed() {
		t.Fatalf("not signed in after a poll that failed: %v", st)
	}
}

// joinedDevice is a machine paired with d, a master signed in here.
func joinedDevice(t *testing.T, d *Daemon) (dv devices.Device, pub string) {
	t.Helper()
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	_, dv, err := redeem(d.dev, code, "far", "server", "n-far", "hw-far")
	if err != nil {
		t.Fatal(err)
	}
	kp, err := accountsrv.StaticKey(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dv, relay.EncodeKey(kp.Public)
}

// A machine revoked while it is registered at the account server is not left there.
func TestAMachineRevokedWhileItRegistersLeavesNoEntry(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t)
	dv, pub := joinedDevice(t, d)
	failCalls(as, "POST /v1/devices", func() bool {
		if found, err := d.dev.Revoke(dv.ID); !found || err != nil {
			t.Error(found, err)
		}
		return false
	})
	const keepKey = false
	if got, err := d.relayEnroll(dv, pub, keepKey); err == nil || len(as.Devices()) != 1 {
		t.Fatalf("registered %v %v, %d devices", got, err, len(as.Devices()))
	}
}

// A revoked machine whose removal fails at the account server is removed there on the next try.
func TestARevokedMachineIsRemovedOnceTheAccountServerAnswers(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t)
	dv, pub := joinedDevice(t, d)
	const keepKey = false
	if _, err := d.relayEnroll(dv, pub, keepKey); err != nil || len(as.Devices()) != 2 {
		t.Fatal(err, len(as.Devices()))
	}
	failed := once()
	failCalls(as, "DELETE /v1/devices/", failed)
	if found, err := d.dev.Revoke(dv.ID); !found || err != nil {
		t.Fatal(found, err)
	}
	waitTrue(t, "the revoked machine is still at the account server", hangWait, func() bool { return len(as.Devices()) == 1 })
	if failed() {
		t.Fatal("no removal failed")
	}
}

func TestPairingAgainRemovesTheOldRelayRegistration(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"registered", "unregistered"} {
		t.Run(name, func(t *testing.T) {
			daemon, accountServer := startSignedIn(t)
			if _, err := daemon.startSignIn("browser-code", "verifier"); err != nil {
				t.Fatal(err)
			}
			code, _ := pairCode(daemon.dev)
			_, phone, err := redeem(daemon.dev, code, "phone", "ios", "", "")
			if err != nil {
				t.Fatal(err)
			}
			var oldRegistration string
			if name == "registered" {
				key, err := accountsrv.StaticKey(t.TempDir())
				if err != nil {
					t.Fatal(err)
				}
				const keepKey = false
				registration, err := daemon.relayEnroll(phone, relay.EncodeKey(key.Public), keepKey)
				if err != nil {
					t.Fatal(err)
				}
				oldRegistration = registration["device"].(string)
			}

			deleted := make(chan struct{}, 1)
			failCalls(accountServer, "DELETE /v1/devices/", func() bool {
				// A removal call can be observed even if the account server rejects it.
				select {
				case deleted <- struct{}{}:
				default:
				}
				return false
			})
			code, _ = pairCode(daemon.dev)
			reply := askCall(t, dialNet(t, daemon), "device.redeem", map[string]any{
				"code": code, "name": "phone", "kind": "ios", "replaces": phone.ID, "request_id": "pair-again",
			})
			if result, ok := reply["result"].(map[string]any); !ok || result["accepted"] != true || result["device"] == phone.ID {
				t.Fatalf("pair again: %v", reply)
			}
			if paired, err := daemon.dev.Devices(); err != nil || slices.ContainsFunc(paired, func(device devices.Device) bool {
				return device.ID == phone.ID
			}) {
				t.Fatalf("old local pairing survived: %v %v", paired, err)
			}
			if oldRegistration != "" {
				waitTrue(t, "the old registration is still at the account server", hangWait, func() bool {
					return !slices.ContainsFunc(accountServer.Devices(), func(device accounttest.Device) bool {
						return device.ID == oldRegistration
					})
				})
				return
			}
			select {
			case <-deleted:
				t.Fatal("the account server received a removal for an unregistered pairing")
			case <-time.After(100 * time.Millisecond):
			}
		})
	}
}

func TestADeviceCodeSignInOpensTheRelayDoor(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t)
	st, err := d.startSignIn("", "")
	pending, _ := st.(map[string]any)["pending"].(map[string]any)
	if err != nil || pending["user_code"] != "TESTCODE" {
		t.Fatalf("%v %v", st, err)
	}
	if got := signedIn(t, d); got["signed_in"] != true || got["owner"] != true || got["email"] != "owner@example.com" {
		t.Fatalf("not signed in: %v", got)
	}
	d.net.mu.Lock()
	open := d.net.relay != nil
	d.net.mu.Unlock()
	key, _ := accountsrv.StaticKey(d.cfg.Home)
	if ds := as.Devices(); !open || len(ds) != 1 || !ds[0].Owner || ds[0].EncPub != relay.EncodeKey(key.Public) {
		t.Fatalf("relay door open %v, devices %+v", open, ds)
	}
}

// A machine on another network joins with the link: its door does not answer, so it reaches the master over the relay, sealed to the
// master's key, and keeps its own key there; only text crosses, and revoking it removes it at the account server.
func TestAMachineElsewhereJoinsOverTheRelayAndOnlyTextCrossesIt(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t)
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	q, ok := d.relayLink()
	if !ok || q.Get("nk") == "" || q.Get("tk") == "" || q.Get("as") != as.URL {
		t.Fatalf("link: %v %v", q, ok)
	}
	code, _, _ := d.dev.PairAt(time.Minute, devices.Door{}, "")
	link := "https://127.0.0.1:1/#pair=" + url.QueryEscape(code) + "&" + q.Encode() // a door nobody answers at

	home := t.TempDir()
	t.Cleanup(func() { _ = joined.Forget(home); _ = joined.ForgetBoard(home); _ = accountsrv.Forget(home) })
	m, err := hlclient.Join(home, link, "far", "server", "n-far", "hw-far")
	if err != nil {
		t.Fatal(err)
	}
	mk, _ := accountsrv.StaticKey(d.cfg.Home)
	k, ok := accountsrv.Load(home)
	if !ok || !k.Owner || k.Server != as.URL || !slices.Contains(m.Keys, relay.EncodeKey(mk.MasterKey())) || len(m.Keys) != 2 { // its own too
		t.Fatalf("kept %+v %v, keys %v", k, ok, m.Keys)
	}
	if d.accountDevice(m.Device) != k.Device {
		t.Fatalf("the master keeps %q for the device, the account server %q", d.accountDevice(m.Device), k.Device)
	}

	ws, err := hlclient.DialRelayDoor(home, "/rpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	c := &wsClient{t: t, ws: ws}
	if r := c.ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"test/1","protocol":1,"token":"` + m.Token + `"}}`); r["result"] == nil {
		t.Fatalf("hello over the relay: %v", r)
	}
	r := c.ask(`{"jsonrpc":"2.0","id":2,"method":"screen.attach","params":{"agent":"a"}}`)
	if b, _ := json.Marshal(r); !strings.Contains(string(b), "same network only") {
		t.Fatalf("a live screen over the relay: %v", r)
	}
	if r := c.ask(`{"jsonrpc":"2.0","id":3,"method":"devices.list","params":{}}`); r["result"] == nil {
		t.Fatalf("text over the relay: %v", r)
	}
	if _, err := hlclient.DialRelayDoor(home, "/port?node=n&port=1", nil); err == nil || err.Error() != "cannot reach the main computer over the relay: same network only" {
		t.Fatalf("an agent's web page over the relay: %v", err)
	}
	for _, p := range as.Relay.Seen() {
		if bytes.Contains(p, []byte(m.Token)) || bytes.Contains(p, []byte("hello")) {
			t.Fatal("the relay saw plaintext")
		}
	}

	if found, err := d.dev.Revoke(m.Device); !found || err != nil {
		t.Fatal(found, err)
	}
	deadline := time.Now().Add(hangWait)
	for gone := false; !gone; {
		gone = true
		for _, dv := range as.Devices() {
			gone = gone && dv.ID != k.Device
		}
		if time.Now().After(deadline) {
			t.Fatal("the revoked device is still at the account server")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// A device the account server no longer lists is registered there anew; one it lists keeps its place, and a list that cannot be read
// registers nothing.
func TestADeviceGoneAtTheAccountServerIsRegisteredAnew(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t)
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	_, dv, err := redeem(d.dev, code, "far", "server", "n-far", "hw-far")
	if err != nil {
		t.Fatal(err)
	}
	kp, err := accountsrv.StaticKey(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	pub := relay.EncodeKey(kp.Public)
	const keepKey = false
	enroll := func() map[string]any {
		t.Helper()
		got, err := d.relayEnroll(dv, pub, keepKey)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	first := enroll()
	if again := enroll(); again["device"] != first["device"] || again["key"] != nil {
		t.Fatalf("a listed device was registered again: %v, first %v", again, first)
	}
	mk, _ := accountsrv.Load(d.cfg.Home)
	if err := accountsrv.New(as.URL).RemoveDevice(mk.Key, first["device"].(string)); err != nil {
		t.Fatal(err)
	}
	failCalls(as, "GET /v1/devices", func() bool { return true })
	if got, err := d.relayEnroll(dv, pub, keepKey); err == nil || len(as.Devices()) != 1 || d.accountDevice(dv.ID) != first["device"] {
		t.Fatalf("with no list: %v %v, %d devices", got, err, len(as.Devices()))
	}
	as.Fail.Store(nil)
	anew := enroll()
	keys, _ := anew["keys"].([]string)
	if anew["key"] == nil || anew["device"] == first["device"] || d.accountDevice(dv.ID) != anew["device"] || len(keys) != 2 || !slices.Contains(keys, pub) {
		t.Fatalf("registered anew: %v, first %v", anew, first)
	}
}

// Two registrations of one machine at once leave one entry of it at the account server, the one the master keeps.
func TestRegistrationsOfOneMachineAtOnceLeaveOneEntry(t *testing.T) {
	t.Parallel()
	for name, renew := range map[string]bool{"first": false, "renew": true} {
		t.Run(name, func(t *testing.T) {
			d, as := startSignedIn(t)
			if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
				t.Fatal(err)
			}
			code, _ := pairCode(d.dev)
			_, dv, err := redeem(d.dev, code, "far", "server", "n-far", "hw-far")
			if err != nil {
				t.Fatal(err)
			}
			kp, err := accountsrv.StaticKey(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			pub := relay.EncodeKey(kp.Public)
			var wg sync.WaitGroup
			for range 8 {
				wg.Go(func() {
					if _, err := d.relayEnroll(dv, pub, renew); err != nil {
						t.Error(err)
					}
				})
			}
			wg.Wait()
			var ids []string
			for _, a := range as.Devices() {
				if a.EncPub == pub {
					ids = append(ids, a.ID)
				}
			}
			if kept := d.accountDevice(dv.ID); len(ids) != 1 || ids[0] != kept {
				t.Fatalf("entries %v, kept %q", ids, kept)
			}
		})
	}
}

// A join over the relay that was answered no place there fails, even in a home that keeps another master's key.
func TestAJoinOverTheRelayWithNoPlaceThereFails(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t)
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	q, _ := d.relayLink()
	code, _, _ := d.dev.PairAt(time.Minute, devices.Door{}, "")
	home := t.TempDir()
	t.Cleanup(func() { _ = joined.Forget(home); _ = joined.ForgetBoard(home); _ = accountsrv.Forget(home) })
	if err := accountsrv.Save(home, accountsrv.Kept{Server: as.URL, Device: "other", Key: "other"}); err != nil {
		t.Fatal(err)
	}
	failCalls(as, "GET /v1/devices", func() bool { return true })
	_, err := hlclient.Join(home, "https://127.0.0.1:1/#pair="+url.QueryEscape(code)+"&"+q.Encode(), "far", "server", "n-far", "hw-far")
	if err == nil || !strings.Contains(err.Error(), "no place on the relay") {
		t.Fatalf("joined: %v", err)
	}
}

// A master that steps down keeps the owner machines' keys with the master it joins, so it reaches that one over the relay at once.
func TestAMasterThatStepsDownKeepsTheOwnerMachinesKeys(t *testing.T) {
	t.Parallel()
	d, _ := startSignedIn(t)
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	own, _ := accountsrv.StaticKey(d.cfg.Home)
	if got := d.cachedRelayKeys(); !slices.Equal(got, []string{relay.EncodeKey(own.MasterKey())}) {
		t.Fatalf("the started relay did not cache its owner machine: %v", got)
	}
	t.Cleanup(func() { _ = joined.Forget(d.cfg.Home) })
	d.becomeRunner(joined.Master{Addrs: []string{"next:1"}, Token: "hld_x", Device: "dev_1", At: 7})
	m, ok := joined.Of(d.cfg.Home)
	mk, _ := accountsrv.StaticKey(d.cfg.Home)
	if !ok || !slices.Equal(m.Keys, []string{relay.EncodeKey(mk.MasterKey())}) {
		t.Fatalf("kept %+v %v", m, ok)
	}
}

// strangerOwner is an owner registration made at the account server with no word from the master: a sign-in to the account from a
// desktop, as anyone who can sign in to it makes one. It answers the registration's id, its device key and its public key.
func strangerOwner(t *testing.T, as *accounttest.Server) (id, deviceKey, pub string) {
	t.Helper()
	kp, err := relay.NewKeypair()
	if err != nil {
		t.Fatal(err)
	}
	pub = relay.EncodeKey(kp.Public)
	g, err := accountsrv.New(as.URL).FinishSignIn("browser-code", "verifier", "desktop", pub, "")
	if err != nil || !g.Device.Owner {
		t.Fatalf("the stranger's sign-in: %+v %v", g, err)
	}
	return g.Device.ID, g.Device.Key, pub
}

// The keys a master gives its devices as a main computer to take are its own and those of the owner's machines it paired: an owner
// registration made at the account server without it (a sign-in elsewhere, or a call with that sign-in's owner key) is in none of the
// answers that carry them, and is logged once, by its id alone. A registration is not made the owner's by a member's machine or a phone
// that names it.
func TestOnlyTheOwnerMachinesAMasterPairedAreGivenAsMasters(t *testing.T) {
	t.Parallel()
	var mu sync.Mutex
	var logged []string
	d, as := startSignedIn(t, func(cfg *Config) {
		cfg.Log = func(format string, args ...any) {
			mu.Lock()
			defer mu.Unlock()
			logged = append(logged, fmt.Sprintf(format, args...))
		}
	})
	dv, pub := joinedDevice(t, d) // the owner's server
	const keepKey = false
	own, _ := accountsrv.StaticKey(d.cfg.Home)
	want := []string{relay.EncodeKey(own.MasterKey()), pub}
	if got, err := d.relayEnroll(dv, pub, keepKey); err != nil || !slices.Equal(got["keys"].([]string), want) {
		t.Fatalf("before any stranger: %v %v, want %v", got, err, want)
	}
	if got := d.cachedRelayKeys(); !slices.Equal(got, want) {
		t.Fatalf("heartbeat cache after enrollment: %v, want %v", got, want)
	}

	first, ownerKey, firstPub := strangerOwner(t, as)
	secondPub := "c2Vjb25kLXN0cmFuZ2VyLWtleS0zMi1ieXRlcy1sb25nISE"
	const asOwner = true
	second, _, err := accountsrv.New(as.URL).AddDevice(ownerKey, "desktop", asOwner, secondPub)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 { // the second pass says nothing again
		got, err := d.relayEnroll(dv, pub, keepKey)
		if err != nil || !slices.Equal(got["keys"].([]string), want) {
			t.Fatalf("device.relay's keys with strangers listed: %v %v, want %v", got, err, want)
		}
		if got := d.relayKeys(); !slices.Equal(got, want) {
			t.Fatalf("a join's and a step down's keys with strangers listed: %v, want %v", got, want)
		}
		if got := d.cachedRelayKeys(); !slices.Equal(got, want) {
			t.Fatalf("heartbeat cache with strangers listed: %v, want %v", got, want)
		}
	}
	registrations, err := accountsrv.New(as.URL).Devices(ownerKey)
	if err != nil || len(registrations) != 4 {
		t.Fatalf("the account server's list: %v %v", registrations, err)
	}

	// A member's machine and the owner's phone that name the stranger's registration prove nothing of it.
	_, code := member(t, d, "Kim")
	_, kims, err := redeem(d.dev, code, "kim-mac", "mac", "n-kim", "hw-kim")
	if err != nil {
		t.Fatal(err)
	}
	code, _ = pairCode(d.dev)
	_, phone, err := redeem(d.dev, code, "phone", "ios", "", "")
	if err != nil {
		t.Fatal(err)
	}
	for device, registration := range map[string]string{kims.ID: first, phone.ID: second} {
		if err := dbpkg.SetAccountDevice(d.db, device, registration); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := d.masterKeys(registrations); err != nil || !slices.Equal(got, want) {
		t.Fatalf("with a member's machine and a phone naming the strangers: %v %v, want %v", got, err, want)
	}

	mu.Lock()
	said := slices.DeleteFunc(slices.Clone(logged), func(line string) bool { return !strings.Contains(line, "did not pair") })
	mu.Unlock()
	if len(said) != 2 || !strings.Contains(said[0]+said[1], "owner machine "+first+",") || !strings.Contains(said[0]+said[1], "owner machine "+second+",") {
		t.Fatalf("each stranger said once: %q", said)
	}
	for _, line := range said {
		if strings.Contains(line, firstPub) || strings.Contains(line, secondPub) || strings.Contains(line, ownerKey) {
			t.Fatalf("the log carries a key: %q", line)
		}
	}

	// A row of the board with no pairing record to prove it is no machine of the owner's, whatever it names.
	if _, err := d.db.Exec("UPDATE devices SET token_hash = 'written-by-an-agent' WHERE id = ?", dv.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := d.masterKeys(registrations); err != nil || !slices.Equal(got, want[:1]) {
		t.Fatalf("with the server's row unproved: %v %v, want %v", got, err, want[:1])
	}
}

func TestRelayKeysDropARevokedMachineWithoutTheAccountServer(t *testing.T) {
	d, server := startSignedIn(t)
	first, firstKey := joinedDevice(t, d)
	const keepKey = false
	if _, err := d.relayEnroll(first, firstKey, keepKey); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	_, second, err := redeem(d.dev, code, "other", "server", "n-other", "hw-other")
	if err != nil {
		t.Fatal(err)
	}
	key, err := relay.NewKeypair()
	if err != nil {
		t.Fatal(err)
	}
	secondKey := relay.EncodeKey(key.Public)
	if _, err := d.relayEnroll(second, secondKey, keepKey); err != nil {
		t.Fatal(err)
	}
	if keys := d.cachedRelayKeys(); !slices.Contains(keys, firstKey) || !slices.Contains(keys, secondKey) {
		t.Fatalf("both paired machines are not in the cache: %v", keys)
	}
	failCalls(server, "GET /v1/devices", func() bool { return true })
	if found, err := d.dev.Revoke(first.ID); !found || err != nil {
		t.Fatalf("revoke: %v %v", found, err)
	}
	own, _ := accountsrv.StaticKey(d.cfg.Home)
	if keys := d.cachedRelayKeys(); slices.Contains(keys, firstKey) || !slices.Contains(keys, secondKey) || !slices.Contains(keys, relay.EncodeKey(own.MasterKey())) {
		t.Fatalf("revoked machine remains or another owner is missing: %v", keys)
	}
}

func TestRelayKeysFollowThePersonsRole(t *testing.T) {
	d, _ := startSignedIn(t)
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	ownerDevice := joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)
	owner := helloAs(t, d, ownerDevice["token"].(string))
	person, code := member(t, d, "Kim")
	if got := rpcAs(owner, "person.set_role", `{"person":"`+person+`","role":"owner","request_id":"promote"}`); got["result"] == nil {
		t.Fatalf("promote: %v", got)
	}
	_, machine, err := redeem(d.dev, code, "kim-mac", "mac", "n-kim", "hw-kim")
	if err != nil {
		t.Fatal(err)
	}
	listed, err := d.dev.Devices()
	if err != nil {
		t.Fatal(err)
	}
	for _, device := range listed {
		if device.ID == machine.ID {
			machine = device
		}
	}
	key, err := relay.NewKeypair()
	if err != nil {
		t.Fatal(err)
	}
	public := relay.EncodeKey(key.Public)
	const keepKey = false
	if _, err := d.relayEnroll(machine, public, keepKey); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(d.cachedRelayKeys(), public) {
		t.Fatal("the owner machine is missing")
	}
	if got := rpcAs(owner, "person.set_role", `{"person":"`+person+`","role":"member","request_id":"demote"}`); got["result"] == nil {
		t.Fatalf("demote: %v", got)
	}
	if slices.Contains(d.cachedRelayKeys(), public) {
		t.Fatal("the former owner's machine is still offered as a main computer")
	}
	if got := rpcAs(owner, "person.set_role", `{"person":"`+person+`","role":"owner","request_id":"promote-again"}`); got["result"] == nil {
		t.Fatalf("promote again: %v", got)
	}
	if !slices.Contains(d.cachedRelayKeys(), public) {
		t.Fatal("the owner machine was not restored to the list")
	}
}

// A master keeps its own registration with its own device, so the board's copy carries it: the master that takes over finds this
// machine among the owner's as it finds any it paired.
func TestAMasterKeepsItsRegistrationWithItsOwnDevice(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t, func(cfg *Config) { cfg.BoardCopy = true })
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	own, ok := joined.OwnOf(d.cfg.Home)
	k, signed := accountsrv.Load(d.cfg.Home)
	if !ok || !signed || k.Device == "" || d.accountDevice(own.Device) != k.Device {
		t.Fatalf("own device %+v %v, signed in as %q %v, kept %q", own.Device, ok, k.Device, signed, d.accountDevice(own.Device))
	}
	// Read as the next master reads it: the registration alone, with no key of this home.
	registrations, err := accountsrv.New(as.URL).Devices(k.Key)
	if err != nil || len(registrations) != 1 {
		t.Fatalf("%v %v", registrations, err)
	}
	paired, err := d.dev.Devices()
	if err != nil || len(paired) != 1 || paired[0].ID != own.Device || paired[0].Node == "" {
		t.Fatalf("the master's own device: %+v %v", paired, err)
	}
	if person, proved, err := d.dev.PairedPerson(paired[0]); err != nil || !proved || !d.dev.Owner(person) {
		t.Fatalf("its pairing: %q %v %v", person, proved, err)
	}
}
