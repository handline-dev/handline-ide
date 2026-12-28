package daemon

import (
	"crypto/tls"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/protocol/devices"
)

// closesSoon says whether the door on ip closes within two seconds: a revoke relistens after its reply.
func closesSoon(t *testing.T, d *Daemon, ip string) bool {
	t.Helper()
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if boundAddr(t, d, ip) == "" {
			return true
		}
	}
	return false
}

// Wi-Fi in these tests is ::1, the one address beside 127.0.0.1 a test can bind.
var wifi = netAddress{Host: "::1", Kind: kindLAN, Iface: "en0", IPs: []net.IP{net.ParseIP("::1")}}

// tsName is the Tailscale name, served on loopback's door.
var tsName = netAddress{Host: "mac.ts.net", Kind: kindTailscaleName, Iface: "utun3", IPs: loop}

// redeemAt redeems code through the door the link names, as a phone given the link would.
func redeemAt(t *testing.T, link, code string) map[string]any {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil {
		t.Fatal(err)
	}
	scheme := map[string]string{"https": "wss", "http": "ws"}[u.Scheme]
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	ws, _, err := dialer.Dial(scheme+"://"+u.Host+"/rpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	return (&wsClient{t: t, ws: ws}).ask(`{"jsonrpc":"2.0","id":1,"method":"device.redeem","params":{"code":"` + code + `","name":"phone","request_id":"r1"}}`)
}

func TestAPairOnAnUnservedWiFiAddressOpensItsDoorWhichClosesWhenNothingNamesIt(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, false)
	serveOn(d, wifi, tsName)
	d.net.relisten()
	if boundAddr(t, d, "::1") != "" {
		t.Fatal("a Wi-Fi door is open before any pairing")
	}
	res := call(t, c, "device.pair", `{"host":"::1"}`)["result"].(map[string]any)
	link, code := res["web_link"].(string), res["code"].(string)
	if !strings.HasPrefix(link, "https://[::1]:") || !strings.Contains(link, "&fp="+res["fingerprint"].(string)+"&sg=") || boundAddr(t, d, "::1") == "" {
		t.Fatalf("the pair did not open the Wi-Fi door: %v", res)
	}
	d.net.relisten()
	if boundAddr(t, d, "::1") == "" {
		t.Fatal("the door closed while its code lives")
	}
	r := redeemAt(t, link, code)
	id, _ := r["result"].(map[string]any)["device"].(string)
	if id == "" {
		t.Fatalf("%v", r)
	}
	d.net.relisten()
	if boundAddr(t, d, "::1") == "" {
		t.Fatal("the door closed while a device paired through it exists")
	}
	if _, err := d.dev.Revoke(id); err != nil {
		t.Fatal(err)
	}
	if err := d.net.relisten(); err != nil {
		t.Fatal(err)
	}
	if boundAddr(t, d, "::1") == "" {
		t.Fatal("the door closed before the removed device could be told")
	}
	pastRemovedDoorWindow(t, d)
	_ = d.net.relisten() // the revoke's own relisten may have run before the window passed; the next tick is seconds away
	if !closesSoon(t, d, "::1") {
		t.Fatal("the door stays open with its last device revoked and no code")
	}

	// A code that expires unused closes its door too.
	call(t, c, "device.pair", `{"host":"::1","ttl_s":1}`)
	if boundAddr(t, d, "::1") == "" {
		t.Fatal("no door for the second code")
	}
	time.Sleep(1100 * time.Millisecond)
	d.net.relisten()
	if boundAddr(t, d, "::1") != "" {
		t.Fatal("the door stays open after its code expired")
	}
}

func TestACodeRedeemsOnlyThroughTheDoorItWasMadeFor(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, false)
	serveOn(d, wifi, tsName)
	d.net.relisten()
	ts := call(t, c, "device.pair", `{"host":"mac.ts.net"}`)["result"].(map[string]any)
	wf := call(t, c, "device.pair", `{"host":"::1"}`)["result"].(map[string]any)
	onWiFi := strings.Replace(wf["web_link"].(string), wf["code"].(string), ts["code"].(string), 1)
	if r := redeemAt(t, onWiFi, ts["code"].(string)); gate(r) != "pairing_code" {
		t.Fatalf("a Tailscale code redeemed on the Wi-Fi door: %v", r)
	}
	wrong := redeemAt(t, onWiFi, "AAAA-AAAA-AAAA")
	if r := redeemAt(t, onWiFi, ts["code"].(string)); r["error"].(map[string]any)["message"] != wrong["error"].(map[string]any)["message"] {
		t.Fatalf("the refusal is not a wrong code's: %v / %v", r, wrong)
	}
	if r := redeemAt(t, wf["web_link"].(string), wf["code"].(string)); r["result"] == nil {
		t.Fatalf("a Wi-Fi code on its own door: %v", r)
	}
}

func TestAFreshHomeListensOnLoopbackAloneUntilAPairAndReopensAPairedDoorAtStart(t *testing.T) {
	t.Parallel()
	dir, err := os.MkdirTemp("", "hl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	// the -listen door is Tailscale's, as the app gives it
	cfg := Config{Home: dir, DBFile: filepath.Join(dir, "db.sqlite"), SocketFile: filepath.Join(dir, "d.sock"), Listen: "[::1]:0",
		Auth: fakeAuth{key: "k"}, machine: hostsOf(netAddress{Host: "::1", Kind: kindTailscale, Iface: "utun3", IPs: []net.IP{net.ParseIP("::1")}})}
	start := func() (*Daemon, *client) {
		d, err := Start(cfg)
		if err != nil {
			t.Fatal(err)
		}
		c := dial(t, d)
		c.raw(t, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"key":"k"}}`)
		return d, c
	}
	d, c := start()
	defer func() { d.Close() }()
	if boundAddr(t, d, "::1") != "" || boundAddr(t, d, loopback) == "" {
		t.Fatal("a fresh home serves more than loopback")
	}
	// A joined machine keeps the -listen door open, wherever it paired: its heartbeat names that door to the others for after a move.
	code, _, _ := d.dev.PairAt(time.Minute, devices.Door{Addr: "10.1.1.1:7443"}, "")
	_, box, _, _, err := d.dev.RedeemReplacing(devices.Redeeming{Code: code, Name: "box", Kind: "server", Node: "n-box"})
	if err != nil {
		t.Fatal(err)
	}
	d.net.relisten()
	if boundAddr(t, d, "::1") == "" {
		t.Fatal("a joined machine leaves the -listen door closed")
	}
	d.dev.Revoke(box.ID)
	pastRemovedDoorWindow(t, d)
	_ = d.net.relisten() // the revoke's own relisten may have run before the window passed; the next tick is seconds away
	if !closesSoon(t, d, "::1") {
		t.Fatal("the -listen door stays open with no machine joined")
	}
	res := call(t, c, "device.pair", `{}`)["result"].(map[string]any)
	if boundAddr(t, d, "::1") == "" || !strings.HasPrefix(res["web_link"].(string), "http://[::1]:") {
		t.Fatalf("Connect a device did not open the Tailscale door: %v", res)
	}
	if r := redeemAt(t, res["web_link"].(string), res["code"].(string)); r["result"] == nil {
		t.Fatalf("%v", r)
	}
	d.Close()
	d, _ = start()
	if boundAddr(t, d, "::1") == "" {
		t.Fatal("the door of a paired device is not open at start")
	}
}

// pastRemovedDoorWindow makes the devices removed so far be removed longer ago than the time their doors are kept.
func pastRemovedDoorWindow(t *testing.T, d *Daemon) {
	t.Helper()
	if _, err := d.db.Exec("UPDATE removed_doors SET removed_at = removed_at - ?", int64(removedDoorWindow/time.Second)+1); err != nil {
		t.Fatal(err)
	}
}
