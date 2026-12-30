package daemon

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/protocol/devices"
)

func TestTheAddressListKeepsLANAndTailscaleAndLeavesLoopbackAndPublicOut(t *testing.T) {
	wasTS, wasLocal := tailscaleName, localName
	t.Cleanup(func() { tailscaleName, localName = wasTS, wasLocal })
	ifaces := func() ([]ifaceAddr, error) {
		return []ifaceAddr{{"lo0", net.ParseIP("127.0.0.1")}, {"en0", net.ParseIP("192.168.0.5")}, {"en0", net.ParseIP("8.8.8.8")},
			{"en5", net.ParseIP("100.70.0.1")}, {"utun3", net.ParseIP("100.101.1.2")}, {"en7", net.ParseIP("10.0.0.3")},
			{"en8", net.ParseIP("172.20.1.1")}, {"en9", net.ParseIP("172.32.0.1")}}, nil
	}
	tailscaleName = func() string { return "mac.tail1.ts.net" }
	localName = func() string { return "mac.local" }
	var got []string
	for _, a := range machineAddresses(ifaces) {
		got = append(got, fmt.Sprintf("%s %s %s %v", a.Host, a.Kind, a.Iface, a.IPs))
	}
	want := []string{"192.168.0.5 lan en0 [192.168.0.5]", "10.0.0.3 lan en7 [10.0.0.3]", "172.20.1.1 lan en8 [172.20.1.1]",
		"100.101.1.2 tailscale utun3 [100.101.1.2]", "mac.tail1.ts.net tailscale_name utun3 [100.101.1.2]",
		"mac.local mdns  [192.168.0.5 10.0.0.3 172.20.1.1]"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	tailscaleName, localName = func() string { return "" }, func() string { return "" }
	loopOnly := func() ([]ifaceAddr, error) { return []ifaceAddr{{"lo0", net.ParseIP("127.0.0.1")}}, nil }
	if a := machineAddresses(loopOnly); len(a) != 0 {
		t.Fatalf("loopback alone listed %v", a)
	}
}

// serveOn makes d's address list these hosts, all on loopback so the test can bind them.
func serveOn(d *Daemon, hosts ...netAddress) { d.cfg.machine.setHosts(hosts) }

// hostsOf is a machine of these hosts for a daemon not started yet (Config.machine).
func hostsOf(hosts ...netAddress) *machineView {
	m := &machineView{}
	m.setHosts(hosts)
	return m
}

var loop = []net.IP{net.ParseIP("127.0.0.1")}

func TestOwnDoorUsesTheMachineDoor(t *testing.T) {
	wifi := netAddress{Host: "192.168.1.8", Kind: kindLAN, IPs: []net.IP{net.ParseIP("192.168.1.8")}}
	tailnet := netAddress{Host: "100.101.102.103", Kind: kindTailscale, IPs: []net.IP{net.ParseIP("100.101.102.103")}}
	name := netAddress{Host: "mac.example.ts.net", Kind: kindTailscaleName, IPs: tailnet.IPs}
	for _, tc := range []struct {
		name, advertise, want string
		hosts                 []netAddress
		tls                   bool
	}{
		{name: "Wi-Fi", hosts: []netAddress{wifi}, want: "192.168.1.8:7443", tls: true},
		{name: "Tailscale name", hosts: []netAddress{wifi, tailnet, name}, want: "mac.example.ts.net:7443"},
		{name: "explicit loopback", advertise: "127.0.0.1:7444", want: "127.0.0.1:7444"},
		{name: "only the app door"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := Config{Home: t.TempDir(), Listen: "127.0.0.1:7443", Advertise: tc.advertise,
				machine: hostsOf(tc.hosts...), interfaces: fakeInterfaces(ia("lo0", "127.0.0.1"))}
			door, err := OwnDoor(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if tc.want == "" {
				if door != nil {
					t.Fatalf("got door %+v, want none", door)
				}
				return
			}
			if door == nil || door.Addr != tc.want || (door.FP != "") != tc.tls {
				t.Fatalf("got door %+v, want %s (TLS %v)", door, tc.want, tc.tls)
			}
		})
	}
}

func TestOwnDoorFollowsEachRelisten(t *testing.T) {
	const noWeb = false
	d, client := startDoors(t, noWeb, func(cfg *Config) { cfg.BoardCopy = true })
	if _, err := d.db.Exec("UPDATE nodes SET door = ?, door_fp = ? WHERE id = ?", "old:1", "old", d.nodes.Self); err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		var addr, fingerprint string
		if err := d.db.QueryRow("SELECT COALESCE(door, ''), COALESCE(door_fp, '') FROM nodes WHERE id = ?", d.nodes.Self).Scan(&addr, &fingerprint); err != nil {
			t.Fatal(err)
		}
		if addr != want || want == "" && fingerprint != "" {
			t.Fatalf("stored door %q %q, want %q", addr, fingerprint, want)
		}
	}
	if err := d.net.relisten(); err != nil {
		t.Fatal(err)
	}
	check("")
	lan := netAddress{Host: "127.0.0.1", Kind: kindLAN, IPs: loop}
	serveOn(d, lan)
	setAddresses(t, client, `["127.0.0.1"]`)
	check(boundAddr(t, d, "127.0.0.1"))
	serveOn(d)
	if err := d.net.relisten(); err != nil {
		t.Fatal(err)
	}
	check("")
	serveOn(d, lan)
	if err := d.net.relisten(); err != nil {
		t.Fatal(err)
	}
	check(boundAddr(t, d, "127.0.0.1"))
}

// startDoors is a daemon on loopback (plain, as with no -cert) with the founder's local socket and, when web is set, the web page;
// `more` changes its config before it starts.
func startDoors(t *testing.T, web bool, more ...func(*Config)) (*Daemon, *client) {
	t.Helper()
	dir, err := os.MkdirTemp("", "hl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	cfg := Config{Home: dir, DBFile: filepath.Join(dir, "db.sqlite"), SocketFile: filepath.Join(dir, "d.sock"), Listen: "127.0.0.1:0",
		Auth: fakeAuth{key: "k"}}
	if web {
		cfg.WebDir = filepath.Join(dir, "web")
		os.MkdirAll(cfg.WebDir, 0o755)
		os.WriteFile(filepath.Join(cfg.WebDir, "index.html"), []byte("<html>handline</html>"), 0o644)
	}
	for _, f := range more {
		f(&cfg)
	}
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	c := dial(t, d)
	c.raw(t, `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"key":"k"}}`)
	return d, c
}

var reqN atomic.Int64

func call(t *testing.T, c *client, method, params string) map[string]any {
	t.Helper()
	n := reqN.Add(1)
	params = strings.Replace(params, "{", fmt.Sprintf(`{"request_id":"r%d",`, n), 1)
	params = strings.Replace(params, ",}", "}", 1)
	return c.raw(t, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"%s","params":%s}`, n, method, params))
}

func setAddresses(t *testing.T, c *client, list string) map[string]any {
	t.Helper()
	params := `{"key":"network_addresses","value":` + list + `}`
	if list == "null" {
		params = `{"key":"network_addresses","reset":true}`
	}
	r := call(t, c, "setting.set", params)
	res, ok := r["result"].(map[string]any)
	if !ok {
		t.Fatalf("setting.set %s: %v", list, r)
	}
	return res
}

// listeners is the door open for each chosen host.
func listeners(d *Daemon) []devices.Door {
	var doors []devices.Door
	for _, h := range d.net.hosts() {
		if door, ok := d.net.door(h); ok {
			doors = append(doors, door)
		}
	}
	return doors
}

// fetch reads the page at the door: over TLS (returning the certificate's fingerprint) or plain.
func fetch(addr string, isTLS bool) (body, fp string, err error) {
	if !isTLS {
		r, err := http.Get("http://" + addr + "/")
		if err != nil {
			return "", "", err
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return string(b), "", nil
	}
	conn, err := tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true})
	if err != nil {
		return "", "", err
	}
	defer conn.Close()
	sum := sha256.Sum256(conn.ConnectionState().PeerCertificates[0].Raw)
	fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", addr)
	conn.SetReadDeadline(time.Now().Add(hangWait))
	b, _ := io.ReadAll(conn)
	return string(b), hex.EncodeToString(sum[:]), nil
}

func boundAddr(t *testing.T, d *Daemon, ip string) string {
	t.Helper()
	d.net.mu.Lock()
	defer d.net.mu.Unlock()
	l := d.net.open[ip]
	if l == nil {
		return ""
	}
	return l.ln.Addr().String()
}

// A cluster engine serves the hosts its Mac's own daemon was told to (AddressesHome), over TLS with a certificate of its own home, and
// follows a change there at its next relisten.
func TestAnEngineServesTheAddressesChosenInItsMacsOwnHome(t *testing.T) {
	t.Parallel()
	own, c := startDoors(t, false)
	engine, _ := startDoors(t, false, func(cfg *Config) { cfg.AddressesHome = own.cfg.Home })
	serveOn(own, netAddress{Host: "127.0.0.1", Kind: kindLAN, Iface: "en0", IPs: loop})
	serveOn(engine, netAddress{Host: "127.0.0.1", Kind: kindLAN, Iface: "en0", IPs: loop})
	setAddresses(t, c, `["127.0.0.1"]`)
	engine.net.relisten()
	ls := listeners(engine)
	if len(ls) != 1 || !ls[0].TLS || ls[0].Addr != boundAddr(t, engine, "127.0.0.1") {
		t.Fatalf("the engine does not serve the host chosen in its Mac's own home over TLS: %v", ls)
	}
	if _, err := os.Stat(filepath.Join(engine.cfg.Home, "network", "lan.crt")); err != nil {
		t.Fatalf("the engine's LAN door has no certificate of its own home: %v", err)
	}
	if _, err := os.Stat(filepath.Join(engine.cfg.Home, "config.yaml")); err == nil {
		if b, _ := os.ReadFile(filepath.Join(engine.cfg.Home, "config.yaml")); strings.Contains(string(b), "network_addresses") {
			t.Fatalf("the choice was copied into the engine's home: %s", b)
		}
	}
	setAddresses(t, c, `[]`)
	engine.net.relisten()
	if l := listeners(engine); len(l) != 0 {
		t.Fatalf("the engine still serves %v after the choice was emptied", l)
	}
}

func TestChosenHostsAreServedLiveTLSOnTheLANPlainOnTailscaleAndDroppedWhenGone(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, true)
	before := boundAddr(t, d, "127.0.0.1")
	if before == "" || len(listeners(d)) != 1 {
		t.Fatalf("unset network_addresses is not the -listen door: %v", listeners(d))
	}
	serveOn(d, netAddress{Host: "127.0.0.1", Kind: kindLAN, Iface: "en0", IPs: loop})
	if r := setAddresses(t, c, `["127.0.0.1"]`); !reflect.DeepEqual(r["unreachable_devices"], []any{}) {
		t.Fatalf("%v", r)
	}
	read := call(t, c, "connection.addresses", `{}`)["result"].(map[string]any)
	want := map[string]any{"host": "127.0.0.1", "kind": "lan", "interface": "en0", "medium": nil, "listening": true, "encryption": "tls"}
	if !reflect.DeepEqual(read["addresses"], []any{want}) || !reflect.DeepEqual(read["network_addresses"], []any{"127.0.0.1"}) {
		t.Fatalf("connection.addresses: %v", read)
	}
	ls := listeners(d)
	addr := boundAddr(t, d, "127.0.0.1")
	if len(ls) != 1 || !ls[0].TLS || ls[0].Web || ls[0].Addr != addr {
		t.Fatalf("a LAN host is not served over TLS, without the web page: %v", ls)
	}
	body, fp, err := fetch(addr, true)
	if err != nil || strings.Contains(body, "<html>handline</html>") || fp != ls[0].Fingerprint {
		t.Fatalf("a Wi-Fi door serves the web page: %v %q fp %s", err, body, fp)
	}
	crt, _ := os.ReadFile(filepath.Join(d.cfg.Home, "network", "lan.crt"))
	if b, _ := pem.Decode(crt); b == nil || hex.EncodeToString(sha256Of(b.Bytes)) != fp {
		t.Fatalf("the LAN door does not present the certificate made in the home")
	}
	if _, _, err := fetch(before, false); err == nil && before != addr {
		t.Fatalf("the -listen door is still served after the choice")
	}
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	ws, _, err := dialer.Dial("wss://"+addr+"/rpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()

	// The address goes away (Wi-Fi off): the LAN door closes with the connection open through it, and only the desktop app's
	// loopback door is left, plain and listed nowhere.
	serveOn(d)
	d.net.relisten()
	ws.SetReadDeadline(time.Now().Add(hangWait))
	if _, _, err := ws.ReadMessage(); err == nil || isTimeout(err) {
		t.Fatalf("a connection through a dropped door stays open: %v", err)
	}
	if _, _, err := fetch(addr, true); err == nil || len(listeners(d)) != 0 {
		t.Fatalf("a host the machine no longer has is still served: %v", listeners(d))
	}
	if _, _, err := fetch(boundAddr(t, d, loopback), false); err != nil {
		t.Fatalf("no loopback door for the app: %v", err)
	}

	// It comes back as Tailscale's (the address list is read again on each round): served plain.
	serveOn(d, netAddress{Host: "127.0.0.1", Kind: kindTailscale, Iface: "utun3", IPs: loop})
	d.net.relisten()
	if l := listeners(d); len(l) != 1 || l[0].TLS || l[0].Fingerprint != "" {
		t.Fatalf("a Tailscale host is not served plain: %v", l)
	}

	setAddresses(t, c, `[]`)
	if len(listeners(d)) != 0 {
		t.Fatalf("an empty choice still serves %v", listeners(d))
	}
	if r := call(t, c, "device.pair", `{}`); gate(r) != "network" {
		t.Fatalf("a pairing with no door open: %v", r)
	}
	setAddresses(t, c, `null`)
	if l := listeners(d); len(l) != 1 || l[0].Addr != boundAddr(t, d, loopback) {
		t.Fatalf("clearing the choice does not bring back the -listen door: %v", l)
	}
}

func isTimeout(err error) bool { ne, ok := err.(net.Error); return ok && ne.Timeout() }

func sha256Of(b []byte) []byte { s := sha256.Sum256(b); return s[:] }

func TestASettingNamingAHostThisMachineDoesNotHaveIsRefused(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, false)
	serveOn(d, netAddress{Host: "192.168.0.5", Kind: kindLAN, IPs: []net.IP{net.ParseIP("192.168.0.5")}})
	r := call(t, c, "setting.set", `{"key":"network_addresses","value":["10.9.9.9"]}`)
	if gate(r) != "address" || !strings.Contains(fmt.Sprint(r), "192.168.0.5") {
		t.Fatalf("%v", r)
	}
	for _, bad := range []string{`"10.9.9.9"`, `["a","a"]`, `[""]`, `[1]`} {
		if r := call(t, c, "setting.set", `{"key":"network_addresses","value":`+bad+`}`); r["error"] == nil {
			t.Fatalf("%s was taken: %v", bad, r)
		}
	}
}

// With no Tailscale or Wi-Fi address to pick, a pairing names the host the setting chose.
func TestDevicePairNamesTheChosenHostInItsLink(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, true)
	serveOn(d, netAddress{Host: "127.0.0.1", IPs: loop}, netAddress{Host: "mac.local", Kind: kindMDNS, IPs: loop})
	setAddresses(t, c, `["mac.local"]`)
	_, port, _ := net.SplitHostPort(boundAddr(t, d, "127.0.0.1"))
	res := call(t, c, "device.pair", `{}`)["result"].(map[string]any)
	if res["fingerprint"] == "" || !strings.HasPrefix(res["web_link"].(string), "https://mac.local:"+port+"/#pair="+res["code"].(string)+"&fp="+res["fingerprint"].(string)+"&sg=") {
		t.Fatalf("%v", res)
	}
	if _, has := res["uri"]; has {
		t.Fatalf("the reply still has a handline:// uri: %v", res)
	}
	if res["expires_in_s"] != float64(300) {
		t.Fatalf("the code's life: %v", res["expires_in_s"])
	}
	if r := call(t, c, "device.pair", `{"ttl_s":120}`)["result"].(map[string]any); r["expires_in_s"] != float64(120) {
		t.Fatalf("a code asked to live 120 s: %v", r["expires_in_s"])
	}
	if _, dev, err := redeem(d.dev, res["code"].(string), "phone", "", "", "10.0.0.9"); err != nil || dev.Address != "mac.local" {
		t.Fatalf("%v %v", dev, err)
	}
	// Choosing another host answers with the device that was paired on the one dropped.
	if r := setAddresses(t, c, `["127.0.0.1"]`); !reflect.DeepEqual(r["unreachable_devices"], []any{"phone"}) {
		t.Fatalf("%v", r)
	}
}

// With no address Handline picks one: the Tailscale name while Tailscale is up, else the first Wi-Fi address, whatever the setting lists
// first, and serves it when the setting does not list it.
func TestAPairingPicksTheTailscaleNameElseTheFirstWiFiAddressAndServesIt(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, false)
	ts := []netAddress{{Host: "127.0.0.1", Kind: kindTailscale, Iface: "utun3", IPs: loop}, {Host: "mac.ts.net", Kind: kindTailscaleName, Iface: "utun3", IPs: loop}}
	away := netAddress{Host: "10.9.9.9", Kind: kindLAN, Iface: "en0", IPs: []net.IP{net.ParseIP("10.9.9.9")}} // listed, never bound
	pair := func() map[string]any { return call(t, c, "device.pair", `{}`)["result"].(map[string]any) }

	// Unset: the name is picked and served beside the -listen door, and the setting stays unset.
	serveOn(d, ts...)
	d.net.relisten()
	if l, _ := pair()["web_link"].(string); !strings.HasPrefix(l, "http://mac.ts.net:") {
		t.Fatalf("with Tailscale up the pairing does not name its name: %v", l)
	}
	if h := chosenHosts(d.cfg.Home); h != nil {
		t.Fatalf("a pairing wrote the setting: %v", h)
	}

	// The setting lists only a Wi-Fi address: the name is still picked, and served.
	serveOn(d, away, ts[0], ts[1])
	setAddresses(t, c, `["10.9.9.9"]`)
	if l, _ := pair()["web_link"].(string); !strings.HasPrefix(l, "http://mac.ts.net:") {
		t.Fatalf("%v", l)
	}
	if !reflect.DeepEqual(d.net.hosts(), []string{"mac.ts.net"}) {
		t.Fatalf("the name picked is not served: %v", d.net.hosts())
	}

	// Tailscale down: the first Wi-Fi address, over TLS with its fingerprint.
	serveOn(d, netAddress{Host: "mac.local", Kind: kindMDNS, IPs: loop}, netAddress{Host: "127.0.0.1", Kind: kindLAN, Iface: "en0", IPs: loop}, away)
	d.net.relisten()
	res := pair()
	if l, _ := res["web_link"].(string); !strings.HasPrefix(l, "https://127.0.0.1:") || res["fingerprint"] == "" || !strings.Contains(l, "&fp="+res["fingerprint"].(string)+"&sg=") {
		t.Fatalf("without Tailscale the pairing does not name the first Wi-Fi address: %v", res)
	}
}

// -advertise names the address with the setting unset: a pairing names it, not a pick.
func TestAnAdvertisedAddressIsNamedInsteadOfAPick(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, false, func(c *Config) { c.Advertise = "pub.example:443" })
	serveOn(d, netAddress{Host: "mac.ts.net", Kind: kindTailscaleName, Iface: "utun3", IPs: loop})
	d.net.relisten()
	if res := call(t, c, "device.pair", `{}`)["result"].(map[string]any); res["web_link"] != "http://pub.example:443/#pair="+res["code"].(string) {
		t.Fatalf("%v", res)
	}
}

// A machine with neither Tailscale nor Wi-Fi pairs on its -listen door, and the link is given with or without the web page.
func TestWithNothingToPickThePairingNamesTheListenDoor(t *testing.T) {
	t.Parallel()
	for _, web := range []bool{false, true} {
		d, c := startDoors(t, web)
		res := call(t, c, "device.pair", `{}`)["result"].(map[string]any)
		if res["web_link"] != "http://"+boundAddr(t, d, loopback)+"/#pair="+res["code"].(string) {
			t.Fatalf("web %v: %v", web, res)
		}
	}
}

func TestUnsetAddressesKeepADoorForTheDesktopAppThatIsListedNowhere(t *testing.T) {
	t.Parallel()
	n := &netDoors{cfg: Config{Home: t.TempDir(), Listen: "100.64.0.1:7443", interfaces: fakeInterfaces(ia("utun3", "100.64.0.1"))}}
	hosts, doors, _, _, chosen := n.want()
	if chosen || len(hosts) != 1 || hosts[0].Host != "100.64.0.1" {
		t.Fatalf("only the -listen host is listed: %v %v", hosts, chosen)
	}
	if spec, ok := doors[loopback]; !ok || spec.tls || spec.ts != nil {
		t.Fatalf("no plain loopback door: %v", doors)
	}
}

func TestWithChosenAddressesALoopbackDoorThatCannotBeBoundFailsTheStartAndAnotherHostIsOnlyLogged(t *testing.T) {
	t.Parallel()
	held, err := net.Listen("tcp", "127.0.0.1:0") // another program on the daemon's port
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	// 10.9.9.9 is listed as this machine's, so its door is wanted, but no interface has it: its bind fails
	hosts := hostsOf(netAddress{Host: "10.9.9.9", Kind: kindLAN, Iface: "en0", IPs: []net.IP{net.ParseIP("10.9.9.9")}})
	var mu sync.Mutex
	var logged []string
	start := func(port int) (*Daemon, error) {
		dir, err := os.MkdirTemp("", "hl") // short: the socket path has a length limit
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("network_addresses:\n  - 10.9.9.9\n"), 0o644)
		return Start(Config{Home: dir, DBFile: filepath.Join(dir, "db.sqlite"), SocketFile: filepath.Join(dir, "d.sock"),
			Listen: fmt.Sprintf("127.0.0.1:%d", port), Auth: fakeAuth{key: "k"}, machine: hosts, Log: func(f string, a ...any) {
				mu.Lock()
				logged = append(logged, fmt.Sprintf(f, a...))
				mu.Unlock()
			}})
	}
	if d, err := start(held.Addr().(*net.TCPAddr).Port); err == nil || !strings.Contains(err.Error(), "127.0.0.1") {
		if d != nil {
			d.Close()
		}
		t.Fatalf("the start went on without the desktop app's door: %v", err)
	}
	d, err := start(0)
	if err != nil {
		t.Fatalf("with an available port: %v", err)
	}
	defer d.Close()
	if boundAddr(t, d, loopback) == "" || boundAddr(t, d, "10.9.9.9") != "" {
		t.Fatalf("want the loopback door alone: loopback %q", boundAddr(t, d, loopback))
	}
	mu.Lock()
	defer mu.Unlock()
	if !strings.Contains(strings.Join(logged, "\n"), "network listener on 10.9.9.9") {
		t.Fatalf("a chosen host that cannot be bound is logged and the start goes on: %q", logged)
	}
}

// The pairing names the MagicDNS name, which Handline picks while Tailscale is up, though the setting lists only the plain IP.
func TestAPairingForThePlainTailscaleIPNamesTheMagicDNSNameEvenWhenOnlyTheIPIsChosen(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, true)
	serveOn(d, netAddress{Host: "127.0.0.1", Kind: kindTailscale, Iface: "utun3", IPs: loop},
		netAddress{Host: "mac.tail1.ts.net", Kind: kindTailscaleName, Iface: "utun3", IPs: loop})
	setAddresses(t, c, `["127.0.0.1"]`)
	_, port, _ := net.SplitHostPort(boundAddr(t, d, "127.0.0.1"))
	res := call(t, c, "device.pair", `{}`)["result"].(map[string]any)
	if res["fingerprint"] != "" || res["web_link"] != "http://mac.tail1.ts.net:"+port+"/#pair="+res["code"].(string) {
		t.Fatalf("web link %v", res["web_link"])
	}
	if _, dev, err := redeem(d.dev, res["code"].(string), "phone", "", "", "100.64.0.9"); err != nil || dev.Address != "mac.tail1.ts.net" {
		t.Fatalf("%v %v", dev, err)
	}
	if h := d.net.hosts(); !reflect.DeepEqual(h, []string{"127.0.0.1", "mac.tail1.ts.net"}) {
		t.Fatalf("hosts %v", h)
	}
	// A relisten keeps the device paired by the name, though the setting lists only the IP.
	if r := setAddresses(t, c, `["127.0.0.1"]`); !reflect.DeepEqual(r["unreachable_devices"], []any{}) {
		t.Fatalf("%v", r)
	}
	// Both rows chosen share the one door and pair by the name.
	setAddresses(t, c, `["127.0.0.1","mac.tail1.ts.net"]`)
	if h := d.net.hosts(); !reflect.DeepEqual(h, []string{"127.0.0.1", "mac.tail1.ts.net"}) {
		t.Fatalf("hosts %v", h)
	}
	if res := call(t, c, "device.pair", `{}`)["result"].(map[string]any); !strings.Contains(res["web_link"].(string), "//mac.tail1.ts.net:") {
		t.Fatalf("%v", res)
	}

	// Without a MagicDNS name the IP is named as before.
	serveOn(d, netAddress{Host: "127.0.0.1", Kind: kindTailscale, Iface: "utun3", IPs: loop})
	d.net.relisten()
	if res := call(t, c, "device.pair", `{}`)["result"].(map[string]any); !strings.Contains(res["web_link"].(string), "//127.0.0.1:") {
		t.Fatalf("%v", res)
	}
}

// A pairing names the Tailscale name, else the Tailscale IP when the name was not read, else the first Wi-Fi address.
func TestAPairingNamesTailscaleBeforeWiFi(t *testing.T) {
	t.Parallel()
	lan := netAddress{Host: "192.168.0.40", Kind: kindLAN}
	ip := netAddress{Host: "100.64.233.87", Kind: kindTailscale}
	name := netAddress{Host: "mac.tail1.ts.net", Kind: kindTailscaleName}
	for _, c := range []struct {
		all  []netAddress
		want string
	}{
		{[]netAddress{lan, ip, name}, "mac.tail1.ts.net"},
		{[]netAddress{lan, ip}, "100.64.233.87"},
		{[]netAddress{lan}, "192.168.0.40"},
		{nil, ""},
	} {
		if got := pickHost(c.all); got != c.want {
			t.Errorf("%v: %q, want %q", c.all, got, c.want)
		}
	}
}

// A Tailscale read that found no name (Tailscale not ready at start) is made again at the next look; one that found it is kept a
// minute, and through reads that find none for an hour.
func TestAFailedTailscaleReadIsNotKeptAndAFoundNameOutlivesOne(t *testing.T) {
	was := tailscaleRead
	t.Cleanup(func() {
		tailscaleRead = was
		tsSelf.mu.Lock()
		tsSelf.self, tsSelf.at, tsSelf.good = tailscaleSelf{}, time.Time{}, time.Time{}
		tsSelf.mu.Unlock()
	})
	tsSelf.mu.Lock()
	tsSelf.self, tsSelf.at, tsSelf.good = tailscaleSelf{}, time.Time{}, time.Time{}
	tsSelf.mu.Unlock()
	reads, up := 0, false
	tailscaleRead = func() tailscaleSelf {
		reads++
		if !up {
			return tailscaleSelf{}
		}
		return tailscaleSelf{name: "mac.tail1.ts.net", https: true}
	}
	if got := tailscaleNow().name; got != "" {
		t.Fatal(got)
	}
	up = true
	if got := tailscaleNow().name; got != "mac.tail1.ts.net" {
		t.Fatalf("a failed read was kept: %q", got)
	}
	tailscaleNow()
	if reads != 2 {
		t.Fatalf("a read that found the name was made again: %d reads", reads)
	}
	up = false
	tsSelf.mu.Lock()
	tsSelf.at = time.Time{} // the minute is over
	tsSelf.mu.Unlock()
	if got := tailscaleNow(); got.name != "mac.tail1.ts.net" || !got.https || reads != 3 {
		t.Fatalf("a read that found none dropped the name: %+v after %d reads", got, reads)
	}
	tsSelf.mu.Lock()
	tsSelf.at, tsSelf.good = time.Time{}, time.Now().Add(-tsKeep) // an hour of reads that found none
	tsSelf.mu.Unlock()
	if got := tailscaleNow().name; got != "" {
		t.Fatalf("a name kept past an hour of failed reads: %q", got)
	}
}

// The Tailscale command runs with a TERM, as the Mac app's command line answers only then (status and cert alike), also for a daemon
// started with none.
func TestTheTailscaleCommandHasATerm(t *testing.T) {
	t.Setenv("TERM", "xterm-256color") // restored after the test
	os.Unsetenv("TERM")                // as a daemon the app starts has it
	cmd := tailscaleCommand(t.Context(), "tailscale", "status", "--json")
	if !slices.Contains(cmd.Env, "TERM=dumb") || !slices.Equal(cmd.Args[1:], []string{"status", "--json"}) {
		t.Fatalf("%v %v", cmd.Env, cmd.Args)
	}
	t.Setenv("TERM", "xterm-256color")
	if cmd := tailscaleCommand(t.Context(), "tailscale", "cert"); cmd.Env != nil {
		t.Fatalf("a TERM was set over the one there: %v", cmd.Env)
	}
}

// device.pair names the address it is given in place of the pick, with that door's own link; an address no open door serves is refused
// (gate network), and an empty one is bad_request.
func TestDevicePairNamesTheHostItIsGiven(t *testing.T) {
	t.Parallel()
	d, c := startDoors(t, true)
	serveOn(d, netAddress{Host: "127.0.0.1", IPs: loop}, netAddress{Host: "mac.local", Kind: kindMDNS, IPs: loop})
	setAddresses(t, c, `["127.0.0.1", "mac.local"]`)
	res := call(t, c, "device.pair", `{"host":"mac.local"}`)["result"].(map[string]any)
	if l, _ := res["web_link"].(string); !strings.HasPrefix(l, "https://mac.local:") || !strings.Contains(l, "&fp="+res["fingerprint"].(string)+"&sg=") {
		t.Fatalf("%v", res)
	}
	if r := call(t, c, "device.pair", `{"host":"10.9.9.9"}`); gate(r) != "network" {
		t.Fatalf("a host no door serves: %v", r)
	}
	if r := call(t, c, "device.pair", `{"host":""}`); r["error"] == nil || gate(r) == "network" {
		t.Fatalf("an empty host: %v", r)
	}
}

func (m *machineView) setHosts(hosts []netAddress)                  { m.hosts.Store(&hosts) }
func (m *machineView) setHTTPS(f func() bool)                       { m.https.Store(&f) }
func (m *machineView) setFetch(f func(name, crt, key string) error) { m.fetch.Store(&f) }

// A pairing names every address this machine has beside the one it picks, each served as that one is, and the doors list the heartbeat
// carries is the same: a machine that joined finds this one at whichever answers, and is told the list again when it changes.
func TestAPairingAndTheDoorListNameEveryAddressOfThisMachine(t *testing.T) {
	t.Parallel()
	const noWeb = false
	d, c := startDoors(t, noWeb, func(cfg *Config) { cfg.CertFile, cfg.KeyFile = writeCert(t, cfg.Home) })
	wifi := netAddress{Host: "192.168.0.5", Kind: kindLAN, Iface: "en0", IPs: loop}
	wired := netAddress{Host: "10.0.0.9", Kind: kindLAN, Iface: "en5", IPs: loop}
	name := netAddress{Host: "mac.local", Kind: kindMDNS, IPs: loop}
	serveOn(d, wifi, wired, name)
	if err := d.net.relisten(); err != nil {
		t.Fatal(err)
	}
	res := call(t, c, "device.pair", `{}`)["result"].(map[string]any)
	link, _ := res["web_link"].(string)
	port := boundAddr(t, d, loopback)[strings.LastIndex(boundAddr(t, d, loopback), ":")+1:]
	want := []any{"192.168.0.5:" + port, "10.0.0.9:" + port, "mac.local:" + port}
	if got, _ := res["candidates"].([]any); !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates %v, want %v", got, want)
	}
	if !strings.Contains(link, "&a=10.0.0.9%3A"+port) || !strings.Contains(link, "&a=mac.local%3A"+port) || !strings.HasPrefix(link, "https://192.168.0.5:"+port) {
		t.Fatalf("link %s", link)
	}
	addrs, fp := d.doorList()
	if fp == "" || fp != res["fingerprint"] || !reflect.DeepEqual(addrs, []string{"192.168.0.5:" + port, "10.0.0.9:" + port, "mac.local:" + port}) {
		t.Fatalf("doors %v fp %q", addrs, fp)
	}

	// The wired address goes away: the list follows the machine.
	serveOn(d, wifi, name)
	if err := d.net.relisten(); err != nil {
		t.Fatal(err)
	}
	if addrs, _ = d.doorList(); !reflect.DeepEqual(addrs, []string{"192.168.0.5:" + port, "mac.local:" + port}) {
		t.Fatalf("doors after the wired address left: %v", addrs)
	}
}
