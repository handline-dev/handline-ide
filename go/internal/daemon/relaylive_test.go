package daemon

import (
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/devices"
)

// A machine joins a master over a deployed relay (HANDLINE_LIVE=1, HANDLINE_ACCOUNT_SERVER the account server): the master signs in
// with a device code a person approves at the address it prints, the machine joins with a link whose door nobody answers at, says
// hello over the relay, and both leave the account server at the end.
func TestLiveAMachineJoinsOverTheRelay(t *testing.T) {
	server := os.Getenv("HANDLINE_ACCOUNT_SERVER")
	if os.Getenv("HANDLINE_LIVE") != "1" || server == "" {
		t.Skip("HANDLINE_LIVE=1 and HANDLINE_ACCOUNT_SERVER run it")
	}
	t.Setenv("HANDLINE_AGENT", "")
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"}
	cfg.AccountServer = server
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	liveSignIn(t, d)
	q, ok := d.relayLink()
	if !ok {
		t.Fatal("the pairing link carries no relay")
	}
	code, _, _ := d.dev.PairAt(time.Minute, devices.Door{}, "")
	link := "https://127.0.0.1:1/#pair=" + url.QueryEscape(code) + "&" + q.Encode()
	home := t.TempDir()
	t.Cleanup(func() { _ = joined.Forget(home); _ = joined.ForgetBoard(home); _ = accountsrv.Forget(home) })
	began := time.Now()
	m, err := hlclient.Join(home, link, "far", "server", "n-far", "hw-far")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { revokeAndWaitGone(t, d, m.Device) })
	fmt.Fprintf(os.Stderr, "joined over the relay in %s\n", time.Since(began).Round(time.Millisecond))
	ws, err := hlclient.DialRelayDoor(home, "/rpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	c := &wsClient{t: t, ws: ws}
	began = time.Now()
	if r := c.ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"live/1","protocol":1,"token":"` + m.Token + `"}}`); r["result"] == nil {
		t.Fatalf("hello over the relay: %v", r)
	}
	fmt.Fprintf(os.Stderr, "hello over the relay answered in %s\n", time.Since(began).Round(time.Millisecond))
}

// revokeAndWaitGone revokes device and waits until the account server no longer lists it, since the daemon removes it there in
// the background and the account must not keep it once the test ends.
func revokeAndWaitGone(t *testing.T, d *Daemon, device string) {
	acct := d.accountDevice(device)
	if acct == "" {
		t.Errorf("%s has no id at the account server", device)
	}
	if found, err := d.dev.Revoke(device); !found || err != nil {
		t.Errorf("revoke %s: found %v, %v", device, found, err)
		return
	}
	k, _ := accountsrv.Load(d.cfg.Home)
	c := accountsrv.New(k.Server)
	deadline := time.Now().Add(time.Minute)
	for {
		ds, err := c.Devices(k.Key)
		gone := err == nil
		for _, dv := range ds {
			gone = gone && dv.ID != acct
		}
		if gone {
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("the revoked device is still at the account server (%v)", err)
			return
		}
		time.Sleep(time.Second)
	}
}

// liveSignIn signs d in to its account server with a device code a person approves at the address it prints (HANDLINE_LIVE_OPEN=1
// opens it in the browser), and takes the device off the account server at the end.
func liveSignIn(t *testing.T, d *Daemon) {
	t.Helper()
	st, err := d.startSignIn("", "")
	if err != nil {
		t.Fatal(err)
	}
	pending, _ := st.(map[string]any)["pending"].(map[string]any)
	fmt.Fprintf(os.Stderr, "Open %v and press Sign in (code %v).\n", pending["verify_url"], pending["user_code"])
	if os.Getenv("HANDLINE_LIVE_OPEN") == "1" {
		_ = exec.Command("open", fmt.Sprint(pending["verify_url"])).Run()
	}
	deadline := time.Now().Add(15 * time.Minute) // a person approves it
	for {
		got, changed := d.signInStatus()
		if got["signed_in"] == true {
			break
		}
		if got["pending"] == nil || time.Now().After(deadline) {
			t.Fatalf("not signed in: %v", got)
		}
		select {
		case <-changed:
		case <-time.After(5 * time.Second):
		}
	}
	t.Cleanup(func() {
		k, _ := accountsrv.Load(d.cfg.Home)
		_ = accountsrv.New(k.Server).RemoveDevice(k.Key, k.Device)
	})
}
