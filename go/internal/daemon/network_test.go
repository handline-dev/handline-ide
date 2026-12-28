package daemon

import (
	"bufio"
	"crypto/tls"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/contracttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// startNet is a daemon with only the network door: no unix socket, so this runs where a sandbox will not bind one.
func startNet(t *testing.T) *Daemon {
	t.Helper()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"}
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

type wsClient struct {
	t  *testing.T
	ws *websocket.Conn
	// held are the notices ask and askFor read past on their way to an answer, which next gives first: a notice the call itself caused
	// (the output of typed keys) can come before the call's own answer.
	held []map[string]any
}

func dialNet(t *testing.T, d *Daemon) *wsClient {
	t.Helper()
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}} // the fingerprint is checked below
	ws, resp, err := dialer.Dial("wss://"+networkAddr(d)+"/rpc", nil)
	if err != nil {
		t.Fatalf("%v %v", err, resp)
	}
	resp.Body.Close()
	t.Cleanup(func() { ws.Close() })
	if fp := sha256hex(ws.UnderlyingConn().(*tls.Conn).ConnectionState().PeerCertificates[0].Raw); fp != networkFingerprint(d) {
		t.Fatalf("fingerprint %s != %s", fp, networkFingerprint(d))
	}
	return &wsClient{t: t, ws: ws}
}

// ask sends msg and is the next message that is no notice: its answer, or the daemon's own call on a runner's link. A notice (a method
// with no id) that comes before it, as a subscribed topic's event may at any time, is held for next.
func (c *wsClient) ask(msg string) map[string]any {
	c.t.Helper()
	c.ws.WriteMessage(websocket.TextMessage, []byte(msg))
	c.ws.SetReadDeadline(time.Now().Add(hangWait))
	for {
		_, b, err := c.ws.ReadMessage()
		if err != nil {
			c.t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			c.t.Fatalf("%s: %v", b, err)
		}
		if m["method"] == nil || m["id"] != nil {
			return m
		}
		c.held = append(c.held, m)
	}
}

// askFor sends msg and is the answer with id; the notices that come before it are held for next.
func (c *wsClient) askFor(msg string, id float64) map[string]any {
	c.t.Helper()
	c.ws.WriteMessage(websocket.TextMessage, []byte(msg))
	for end := time.Now().Add(hangWait); time.Now().Before(end); {
		m, ok := c.recv(time.Until(end))
		if ok && m["id"] == id {
			return m
		}
		if ok && m["method"] != nil {
			c.held = append(c.held, m)
		}
	}
	c.t.Fatalf("no answer to %s", msg)
	return nil
}

func (c *wsClient) closed() bool {
	c.ws.SetReadDeadline(time.Now().Add(hangWait))
	_, _, err := c.ws.ReadMessage()
	return err != nil && !os.IsTimeout(err)
}

var unpaired = map[string]any{"code": float64(-32002), "message": "refused",
	"data": map[string]any{"code": "refused", "gate": "unpaired", "reason": "not paired"}}

func TestRemovedDeviceHelloCarriesTheRemoval(t *testing.T) {
	t.Parallel()
	for _, method := range []string{"device.revoke", "person.remove"} {
		t.Run(method, func(t *testing.T) {
			d := startNet(t)
			owner := helloAs(t, d, mustPair(t, d))
			if r := rpcAs(owner, "person.rename", `{"name":"Alex","request_id":"name"}`); r["result"] == nil {
				t.Fatal(r)
			}
			person, code := member(t, d, "Casey")
			device := joinAs(t, d, code, "box", "mac", "n-box")["result"].(map[string]any)
			token := device["token"].(string)
			params := `{"device":"` + device["device"].(string) + `","request_id":"remove"}`
			if method == "person.remove" {
				params = `{"person":"` + person + `","request_id":"remove"}`
			}
			before := time.Now().Unix()
			if reply := rpcAs(owner, method, params); reply["result"] == nil {
				t.Fatal(reply)
			}
			after := time.Now().Unix()
			if r := rpcAs(owner, "person.rename", `{"name":"Jordan","request_id":"rename"}`); r["result"] == nil {
				t.Fatal(r)
			}
			hello := func(token string) any {
				return dialNet(t, d).ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"token":"` + token + `"}}`)["error"]
			}
			refusal := hello(token).(map[string]any)
			data := refusal["data"].(map[string]any)
			at, ok := data["at"].(float64)
			if refusal["code"] != float64(-32002) || data["gate"] != "unpaired" || data["removed"] != true ||
				data["by"] != "Alex" || !ok || int64(at) < before || int64(at) > after {
				t.Fatalf("removed token: %v", refusal)
			}
			if got := hello("unknown"); !reflect.DeepEqual(got, unpaired) {
				t.Fatalf("unknown token: %v", got)
			}
			code, _ = pairCode(d.dev)
			paired := joinAs(t, d, code, "box-again", "mac", "n-box")["result"].(map[string]any)
			if got := hello(token); !reflect.DeepEqual(got, unpaired) {
				t.Fatalf("removed token after pairing again: %v", got)
			}
			code, _ = pairCode(d.dev)
			replacement := joinAs(t, d, code, "box-replacement", "mac", "n-box")["result"].(map[string]any)
			if got := hello(paired["token"].(string)); !reflect.DeepEqual(got, unpaired) {
				t.Fatalf("replaced token: %v", got)
			}
			if r := rpcAs(owner, "device.revoke", `{"device":"`+replacement["device"].(string)+`","request_id":"revoke-own"}`); r["result"] == nil {
				t.Fatal(r)
			}
			if got := hello(replacement["token"].(string)); !reflect.DeepEqual(got, unpaired) {
				t.Fatalf("self-revoked token: %v", got)
			}
		})
	}
}

// pair makes a code as the founder would and trades it for a token on a connection of its own.
func pair(t *testing.T, d *Daemon, name string) (token, id string) {
	t.Helper()
	code, _ := pairCode(d.dev)
	r := dialNet(t, d).ask(`{"jsonrpc":"2.0","id":1,"method":"device.redeem","params":{"code":"` + code + `","name":"` + name + `","request_id":"r-` + name + `"}}`)
	res, ok := r["result"].(map[string]any)
	if !ok {
		t.Fatalf("redeem: %v", r)
	}
	return res["token"].(string), res["device"].(string)
}

func TestAnUnpairedConnectionReadsNothingForAnyMethodOfTheSpec(t *testing.T) {
	t.Parallel()
	raw := contracttest.Spec(t)
	var spec struct {
		Methods []struct{ Name string } `json:"methods"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil || len(spec.Methods) < 50 {
		t.Fatalf("%v: %d methods", err, len(spec.Methods))
	}
	d := startNet(t)
	c := dialNet(t, d)
	names := []string{"hello", "no.such.method", ""}
	for _, m := range spec.Methods {
		if m.Name != "device.redeem" && m.Name != "device.redeem_failed" {
			names = append(names, m.Name)
		}
	}
	for i, name := range names {
		for _, params := range []string{`{}`, `{"client":"t","protocol":1,"key":"k","token":"nope","agent":"a"}`,
			`{"token":"nope"}`, `{"client":"t","protocol":0,"token":"nope"}`} {
			r := c.ask(`{"jsonrpc":"2.0","id":` + string(rune('1'+i%9)) + `,"method":"` + name + `","params":` + params + `}`)
			if !reflect.DeepEqual(r["error"], unpaired) || r["result"] != nil {
				t.Fatalf("%q with %s: %v", name, params, r)
			}
		}
	}
	for _, junk := range []string{`not json`, `[]`, `[{"jsonrpc":"2.0","id":1,"method":"hello"}]`, `{"verb":"status"}`, `{"id":1}`, `{"jsonrpc":"2.0","method":5}`} {
		if r := c.ask(junk); !reflect.DeepEqual(r["error"], unpaired) {
			t.Fatalf("%s: %v", junk, r)
		}
	}
}

// A device that cannot use its code says so before it has a token: the code is dropped, and one that is none is refused as a wrong one.
func TestAnUnpairedDeviceGivesUpItsCodeAndNoOtherIsLetThrough(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	code, _ := pairCode(d.dev)
	c := dialNet(t, d)
	if r := c.ask(`{"jsonrpc":"2.0","id":1,"method":"device.redeem_failed","params":{"code":"WRONG-CODE","reason":"too old","request_id":"f1"}}`); r["error"] == nil {
		t.Fatalf("a wrong code: %v", r)
	}
	if r := c.ask(`{"jsonrpc":"2.0","id":2,"method":"device.redeem_failed","params":{"code":"` + code + `","reason":"too old","request_id":"f2"}}`); r["result"] == nil {
		t.Fatalf("its own code: %v", r)
	}
	if r := c.ask(`{"jsonrpc":"2.0","id":3,"method":"device.redeem","params":{"code":"` + code + `","name":"phone","request_id":"r1"}}`); r["error"] == nil {
		t.Fatalf("the code lived on: %v", r)
	}
}

func TestPairingMakesAFounderDeviceWhoseRevocationClosesTheConnection(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	token, id := pair(t, d, "phone")
	c := dialNet(t, d)
	r := c.ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"token":"` + token + `","key":"k"}}`)["result"].(map[string]any)
	if r["role"] != "owner" || r["transport"] != "network" || r["caller"].(map[string]any)["device"] != id {
		t.Fatalf("%v", r)
	}
	// a paired device is the founder: what is the founder's is its own. Not signed in at an account server: no notice can be sent.
	if r, _ := c.ask(`{"jsonrpc":"2.0","id":2,"method":"devices.list"}`)["result"].(map[string]any); r == nil || !reflect.DeepEqual(r["push_platforms"], []any{}) {
		t.Fatalf("%v", r)
	}
	if c.ask(`{"jsonrpc":"2.0","id":3,"method":"whoami"}`)["result"] == nil {
		t.Fatal("a member cannot call whoami")
	}
	if ds, _ := d.dev.List("", "", nil); len(ds) != 1 || ds[0]["connected"] != true {
		t.Fatalf("%v", ds)
	}
	if found, err := d.dev.Revoke(id); !found || err != nil {
		t.Fatal(found, err)
	}
	if !c.closed() {
		t.Fatal("the connection of a revoked device stayed open")
	}
	// the token is now what a never issued one is
	if r := dialNet(t, d).ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"token":"` + token + `"}}`); !reflect.DeepEqual(r["error"], unpaired) {
		t.Fatalf("%v", r)
	}
}

func TestARevokedConnectionThatStaysOpenIsRefusedAndEnds(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	token, id := pair(t, d, "phone")
	srvEnd, cli := net.Pipe()
	defer cli.Close()
	ended := make(chan struct{})
	go func() {
		d.net.rs.ServeNet(rpc.NewLineTransport(srvEnd), "10.0.0.9", "127.0.0.1", func() {}) // a closer that closes nothing
		close(ended)
	}()
	r := bufio.NewReader(cli)
	say := func(line string) map[string]any {
		cli.SetDeadline(time.Now().Add(hangWait))
		cli.Write([]byte(line + "\n"))
		b, err := r.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		json.Unmarshal(b, &m)
		return m
	}
	if say(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"token":"` + token + `"}}`)["result"] == nil {
		t.Fatal("hello")
	}
	d.dev.Revoke(id)
	if got := say(`{"jsonrpc":"2.0","id":2,"method":"whoami"}`); !reflect.DeepEqual(got["error"], unpaired) {
		t.Fatalf("%v", got)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the connection of a revoked device kept being served")
	}
}

func TestWrongCodesFromOneHostLockItOutWhateverPortItComesFrom(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	for i := 0; i < 5; i++ {
		c := dialNet(t, d) // a connection of its own each time: its source port differs
		if e := c.ask(`{"jsonrpc":"2.0","id":1,"method":"device.redeem","params":{"code":"WRONG","name":"p","request_id":"w` + string(rune('a'+i)) + `"}}`)["error"].(map[string]any); e["data"].(map[string]any)["gate"] != "pairing_code" {
			t.Fatalf("%v", e)
		}
	}
	code, _ := pairCode(d.dev)
	e := dialNet(t, d).ask(`{"jsonrpc":"2.0","id":1,"method":"device.redeem","params":{"code":"` + code + `","name":"p","request_id":"late"}}`)["error"].(map[string]any)
	if e["data"].(map[string]any)["gate"] != "attempt_limit" {
		t.Fatalf("%v", e)
	}
}

func TestTheTokenIsNotKeptInAReply(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	token, _ := pair(t, d, "phone")
	var rows int
	d.db.QueryRow("SELECT count(*) FROM rpc_replies WHERE reply LIKE ?", "%"+token+"%").Scan(&rows)
	if rows != 0 {
		t.Fatal("the token was kept in a reply")
	}
}

func TestOnlyALanOrTailscaleAddressIsBound(t *testing.T) {
	t.Parallel()
	for addr, ok := range map[string]bool{
		"127.0.0.1:0": true, "[::1]:0": true, "192.168.1.5:7000": true, "10.0.0.2:1": true, "172.16.3.4:1": true,
		"100.101.102.103:1": true, "[fd7a:115c:a1e0::1]:1": true, "[fe80::1]:1": true,
		"0.0.0.0:7000": false, ":7000": false, "[::]:7000": false, "8.8.8.8:7000": false, "100.128.0.1:1": false,
		"example.com:7000": false, "localhost:7000": false, "192.168.1.5": false,
	} {
		if err := checkBind(addr); (err == nil) != ok {
			t.Errorf("%s: %v", addr, err)
		}
	}
	if _, err := Start(Config{Home: t.TempDir(), DBFile: filepath.Join(t.TempDir(), "db"), Listen: "0.0.0.0:0"}); err == nil {
		t.Fatal("a daemon bound every interface")
	}
}

func TestNothingListensByDefaultAndACertificateNeedsItsKey(t *testing.T) {
	t.Parallel()
	other := homeDir(t) // one daemon to a home
	off, err := Start(Config{Home: other, DBFile: filepath.Join(other, "db.sqlite")})
	if err != nil {
		t.Fatal(err)
	}
	defer off.Close()
	if networkAddr(off) != "" || off.dev != nil {
		t.Fatal("a daemon with no listen address listens")
	}
	cfg := tlsConfig(t, t.TempDir())
	cfg.KeyFile = ""
	if d, err := Start(cfg); err == nil || !strings.Contains(err.Error(), "-cert and -key together") {
		if d != nil {
			d.Close()
		}
		t.Fatalf("a certificate without its key: %v", err)
	}
}

func TestTheLockoutHostIsTheAddressWithoutThePort(t *testing.T) {
	t.Parallel()
	// over loopback the host is always 127.0.0.1, so the split is shown on addresses a LAN would give
	for addr, want := range map[string]string{"192.168.1.5:5555": "192.168.1.5", "[fd7a:115c:a1e0::2]:443": "fd7a:115c:a1e0::2", "100.101.102.103:1": "100.101.102.103"} {
		if got := remoteHost(addr); got != want || got == "" {
			t.Errorf("%s: %q", addr, got)
		}
	}
}

func TestWrongCodesOverTheRelayLockOutOnlyTheRelayPeerThatSentThem(t *testing.T) {
	t.Parallel()
	m := startNet(t).dev
	guesser, other := remoteHost(relay.Addr{Device: "dev_guesser"}.String()), remoteHost(relay.Addr{Device: "dev_other"}.String())
	gateOf := func(err error) any {
		var e *rpc.Error
		if !errors.As(err, &e) {
			return err
		}
		return e.Data["gate"]
	}
	for i := 0; i < 5; i++ {
		if _, _, err := redeem(m, "WRONG", "p", "", "", guesser); gateOf(err) != "pairing_code" {
			t.Fatalf("wrong code %d: %v", i, err)
		}
	}
	gate := func(remote string) any {
		code, _ := pairCode(m)
		_, _, err := redeem(m, code, "p", "", "", remote)
		return gateOf(err)
	}
	if g := gate(other); g != nil {
		t.Fatalf("another relay peer was refused: %v", g)
	}
	if g := gate(guesser); g != "attempt_limit" {
		t.Fatalf("the relay peer that sent the wrong codes was not locked out: %v", g)
	}
}

func TestPairedDevicesSurviveARestartAndARevokedOneStaysRefused(t *testing.T) {
	t.Parallel()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = nil
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	keep, _ := pair(t, d, "keep")
	gone, goneID := pair(t, d, "gone")
	d.Close()
	hello := func(d *Daemon, token string) map[string]any {
		return dialNet(t, d).ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"token":"` + token + `"}}`)
	}
	if d, err = Start(cfg); err != nil {
		t.Fatal(err)
	}
	if r, _ := hello(d, keep)["result"].(map[string]any); r["role"] != "owner" {
		t.Fatalf("a paired device was forgotten by a restart: %v", r)
	}
	if ds, _ := d.dev.List("", "", nil); len(ds) != 2 {
		t.Fatal(ds)
	}
	if found, _ := d.dev.Revoke(goneID); !found {
		t.Fatal("not found")
	}
	d.Close()
	if d, err = Start(cfg); err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if !reflect.DeepEqual(hello(d, gone)["error"], unpaired) {
		t.Fatal("a revoked device was paired again by a restart")
	}
	if r, _ := hello(d, keep)["result"].(map[string]any); r["role"] != "owner" {
		t.Fatalf("%v", r)
	}
	var stored int
	d.db.QueryRow("SELECT count(*) FROM devices WHERE token_hash = ? OR token_hash = ?", keep, gone).Scan(&stored)
	if stored != 0 {
		t.Fatal("a token is stored as it is")
	}
}

// A browser page reaches /rpc from this door's own origin, or from an owner's machine's door (the master it opened, which moved here);
// another origin, a non-owner's machine's door included, is refused before the upgrade.
func TestAPageOfAnOwnersMachineIsLetIn(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	for _, q := range []sqltext.SQL{
		"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)",
		"INSERT INTO nodes(id, person, joined_at, working, door) VALUES('n-air', 1, 50, 1, 'air.tail.ts.net:7443')",
		"INSERT INTO nodes(id, person, joined_at, working, door) VALUES('n-kim', 2, 60, 1, 'kim.tail.ts.net:7443')",
	} {
		if _, err := d.db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	for origin, ok := range map[string]bool{
		"":                              true,
		"https://" + networkAddr(d):     true,
		"https://air.tail.ts.net:7443":  true,
		"https://air.tail.ts.net:7444":  false,
		"https://kim.tail.ts.net:7443":  false,
		"https://evil.example.com:7443": false,
	} {
		h := http.Header{}
		if origin != "" {
			h.Set("Origin", origin)
		}
		ws, resp, err := dialer.Dial("wss://"+networkAddr(d)+"/rpc", h)
		if (err == nil) != ok {
			t.Errorf("origin %q: let in %v, want %v (%v)", origin, err == nil, ok, resp)
		}
		if ws != nil {
			ws.Close()
		}
		if resp != nil {
			resp.Body.Close()
		}
	}
	for origin, want := range map[string]int{"https://Air.tail.ts.net:7443": http.StatusUnauthorized, "https://kim.tail.ts.net:7443": http.StatusForbidden} {
		h := http.Header{"Origin": {origin}}
		_, resp, _ := dialer.Dial("wss://"+networkAddr(d)+"/port?node=n-air&port=3000", h) // no token: past the origin, 401
		if resp == nil || resp.StatusCode != want {
			t.Errorf("/port from %q: %v, want %d", origin, resp, want)
		}
		if resp != nil {
			resp.Body.Close()
		}
	}
}

// A browser is taken only at a host of this machine. A page that reached a door under a name of its own, whose DNS answered this
// machine's address, is refused though its Origin is that same name, on the plain loopback door and on a TLS one, at /rpc and /port. A
// native client, which sends no Origin, is taken under any name.
func TestAPageUnderANameThatIsNotThisMachinesIsRefused(t *testing.T) {
	t.Parallel()
	const asBrowser, asNative = true, false
	dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
	for _, door := range []struct{ ws, page, addr string }{{"ws", "http", networkAddr(startPlain(t, ""))}, {"wss", "https", networkAddr(startNet(t))}} {
		_, port, _ := net.SplitHostPort(door.addr)
		dial := func(path, host string, browser bool) (bool, int) {
			h := http.Header{"Host": {host}}
			if browser {
				h.Set("Origin", door.page+"://"+host)
			}
			ws, resp, err := dialer.Dial(door.ws+"://"+door.addr+path, h)
			if ws != nil {
				ws.Close()
			}
			status := 0
			if resp != nil {
				status = resp.StatusCode
				resp.Body.Close()
			}
			return err == nil, status
		}
		for host, want := range map[string]bool{door.addr: true, "localhost:" + port: true, "rebind.example.com:" + port: false, "rebind.example.com": false} {
			if ok, status := dial("/rpc", host, asBrowser); ok != want {
				t.Errorf("%s: a page at %q let in %v (%d), want %v", door.page, host, ok, status, want)
			}
			wantPort := map[bool]int{true: http.StatusUnauthorized, false: http.StatusForbidden}[want] // no token: past the origin, 401
			if _, status := dial("/port?node=n&port=3000", host, asBrowser); status != wantPort {
				t.Errorf("%s: /port for a page at %q answered %d, want %d", door.page, host, status, wantPort)
			}
		}
		if ok, status := dial("/rpc", "rebind.example.com:"+port, asNative); !ok {
			t.Errorf("%s: a native client under another name was refused (%d)", door.page, status)
		}
	}
}

// The names a door takes a browser at: an IP or localhost, a host served, the MagicDNS name and its first label, -advertise, and what the
// doors' certificate names; none that only contains or ends in one of them.
func TestTheHostsOfThisMachineABrowserIsTakenAt(t *testing.T) {
	t.Parallel()
	crt, key, err := ensureLANCert(t.TempDir(), []netAddress{{Host: "box.example.net"}})
	if err != nil {
		t.Fatal(err)
	}
	n := &netDoors{cfg: Config{Advertise: "door.example.org:7443"}, src: &certSource{certFile: crt, keyFile: key},
		served:   []netAddress{{Host: "100.64.0.1", Kind: kindTailscale}, {Host: "mac.local", Kind: kindMDNS}},
		magicDNS: map[string]string{"100.64.0.1": "mac.tail1234.ts.net"}}
	for host, want := range map[string]bool{
		"127.0.0.1:7443": true, "[::1]:7443": true, "192.168.1.7": true, "localhost:7443": true, "LOCALHOST": true,
		"mac.tail1234.ts.net:7443": true, "Mac.Tail1234.ts.net.:7443": true, "mac:7443": true, "mac.local:7443": true,
		"door.example.org:8443": true, "box.example.net:7443": true,
		"": false, ":7443": false, "rebind.example.com:7443": false, "mac.tail1234.ts.net.example.com:7443": false,
		"other.tail1234.ts.net:7443": false, "tail1234.ts.net": false, "example.org": false, "localhost.example.com": false,
	} {
		if got := n.servesHost(host); got != want {
			t.Errorf("host %q: %v, want %v", host, got, want)
		}
	}
	if bare := (&netDoors{}); bare.servesHost("box.example.net:7443") || bare.servesHost("") || !bare.servesHost("127.0.0.1:7443") {
		t.Error("doors with no name of their own take only an IP or localhost")
	}
}

// networkAddr is where the door a pairing names by default is bound; "" with no door open.
func networkAddr(d *Daemon) string {
	if l := defaultDoor(d); l != nil {
		return l.ln.Addr().String()
	}
	return ""
}

func networkFingerprint(d *Daemon) string {
	if l := defaultDoor(d); l != nil {
		return l.Fingerprint()
	}
	return ""
}

func defaultDoor(d *Daemon) *networkListener {
	if d.net == nil {
		return nil
	}
	d.net.mu.Lock()
	defer d.net.mu.Unlock()
	if len(d.net.served) == 0 {
		return nil
	}
	return d.net.open[d.net.served[0].IPs[0].String()]
}

func TestTheLastRemovedDeviceKeepsItsDoorForAShortWhileToBeToldSo(t *testing.T) {
	d := startNet(t)
	token, id := pair(t, d, "box")
	if ok, err := d.dev.Revoke(id); err != nil || !ok {
		t.Fatal(ok, err)
	}
	demand := func() []string { // the doors' own relisten reads it too: one at a time
		d.net.relistening.Lock()
		defer d.net.relistening.Unlock()
		return d.net.demand()
	}
	if len(demand()) == 0 {
		t.Fatal("no door is kept for the device just removed")
	}
	if err := d.net.relisten(); err != nil {
		t.Fatal(err)
	}
	hello := func(token string) map[string]any {
		return dialNet(t, d).ask(`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"token":"` + token + `"}}`)
	}
	if r := hello(token); r["result"] != nil || !reflect.DeepEqual(r["error"], unpaired) {
		t.Fatalf("removed token: %v", r)
	}
	if r := dialNet(t, d).ask(`{"jsonrpc":"2.0","id":2,"method":"agent.list","params":{}}`); r["result"] != nil {
		t.Fatalf("a removed device reads: %v", r)
	}
	pastRemovedDoorWindow(t, d)
	if hosts := demand(); len(hosts) != 0 {
		t.Fatalf("the door stays after the window: %v", hosts)
	}
}

// A client dials the door with the hybrid post-quantum key exchange, so a recording of the connection stays unreadable if X25519 is
// broken later.
func TestTheDoorAndTheClientNegotiateTheHybridKeyExchange(t *testing.T) {
	d := startNet(t)
	ws, err := hlclient.DialDoor(networkAddr(d), networkFingerprint(d), d.net.signerFingerprint(defaultDoor(d)), "/rpc", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	cs := ws.UnderlyingConn().(*tls.Conn).ConnectionState()
	if cs.CurveID != tls.X25519MLKEM768 || cs.Version != tls.VersionTLS13 {
		t.Fatalf("key exchange %v over version %x, want X25519MLKEM768 over TLS 1.3", cs.CurveID, cs.Version)
	}
}

// A machine paired with the fingerprint of the door's ML-DSA-65 key reaches the door only when the door proves that key on the connection,
// and the pairing link names it beside the certificate's fingerprint.
func TestADoorProvesItsIdentityKeyToAMachinePairedWithIt(t *testing.T) {
	d := startNet(t)
	l := defaultDoor(d)
	signer := d.net.signerFingerprint(l)
	if len(signer) != 64 {
		t.Fatalf("signer %q", signer)
	}
	ws, err := hlclient.DialDoorSigned(10*time.Second, networkAddr(d), networkFingerprint(d), signer, "/rpc", nil)
	if err != nil {
		t.Fatalf("the door's own key was refused: %v", err)
	}
	ws.Close()
	if ws, err := hlclient.DialDoorSigned(10*time.Second, networkAddr(d), networkFingerprint(d), strings.Repeat("0", 64), "/rpc", nil); err == nil {
		ws.Close()
		t.Fatal("a key the pairing did not name was taken")
	}
	door, _ := d.net.door("")
	link := devices.WebLink(door, "code")
	if !strings.Contains(link, "&fp="+networkFingerprint(d)+"&sg="+signer) {
		t.Fatalf("link %s", link)
	}
	read, err := hlclient.ReadLink(link)
	if err != nil || read.Signer != signer {
		t.Fatalf("read %+v %v", read, err)
	}
}
