package phone

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	nodes "github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/internal/daemon"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/protected"
)

// hangWait bounds a wait for what must come.
const hangWait = time.Minute

// keychain is a Keychain in memory; the masters of a test keep theirs in it too, under their homes.
type keychain struct {
	mu   sync.Mutex
	kept map[string]string
}

func (k *keychain) Get(root, space, name string) (string, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.kept[root+"|"+space+"|"+name], nil
}

func (k *keychain) Put(root, space, name, value string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.kept[root+"|"+space+"|"+name] = value
	return nil
}

func (k *keychain) Delete(root, space, name string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	delete(k.kept, root+"|"+space+"|"+name)
	return nil
}

// of is how many entries root has.
func (k *keychain) of(root string) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	n := 0
	for key := range k.kept {
		if strings.HasPrefix(key, root+"|") {
			n++
		}
	}
	return n
}

var keys = &keychain{kept: map[string]string{}}

func TestMain(m *testing.M) {
	protected.Keep(keys)
	os.Exit(m.Run())
}

type owner struct{}

func (owner) AgentOf(int) string         { return "" }
func (owner) SessionsReadable() error    { return nil }
func (owner) FounderKeyOK(k string) bool { return k == "k" }

// path carries bytes between an address and a master's door, as the network between the two does.
type path struct {
	t    *testing.T
	ln   net.Listener
	mu   sync.Mutex
	to   string
	hung bool
	slow time.Duration
}

func newPath(t *testing.T) *path {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	p := &path{t: t, ln: ln}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			p.mu.Lock()
			to := p.to
			p.mu.Unlock()
			up, err := net.Dial("tcp", to)
			if err != nil {
				c.Close()
				continue
			}
			go p.carry(up, c)
			go p.carry(c, up)
		}
	}()
	return p
}

func (p *path) carry(to, from net.Conn) {
	defer to.Close()
	b := make([]byte, 1<<16)
	for {
		n, err := from.Read(b)
		if err != nil {
			return
		}
		p.mu.Lock()
		hung, slow := p.hung, p.slow
		p.mu.Unlock()
		time.Sleep(slow)
		if !hung {
			if _, err := to.Write(b[:n]); err != nil {
				return
			}
		}
	}
}

// hang loses every byte while on, its connections left open, as a network that went away does.
func (p *path) hang(on bool) {
	p.mu.Lock()
	p.hung = on
	p.mu.Unlock()
}

// delay holds what each side sends for d.
func (p *path) delay(d time.Duration) {
	p.mu.Lock()
	p.slow = d
	p.mu.Unlock()
}

// master is a daemon signed in to an account server of its own, which a phone reaches at path and over the relay.
type master struct {
	t    *testing.T
	sock string
	path *path
	as   *accounttest.Server
}

func startMaster(t *testing.T) *master {
	t.Helper()
	t.Setenv("HANDLINE_AGENT", "")
	as := accounttest.Start()
	t.Cleanup(as.Close)
	home, err := os.MkdirTemp("", "hl") // short: a socket is in it
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	m := &master{t: t, sock: filepath.Join(home, "d.sock"), path: newPath(t), as: as}
	m.path.mu.Lock()
	m.path.to = freeAddr(t)
	m.path.mu.Unlock()
	d, err := daemon.Start(daemon.Config{Home: home, DBFile: filepath.Join(home, "db.sqlite"), SocketFile: m.sock,
		Listen: m.path.to, Advertise: m.path.ln.Addr().String(), AccountServer: as.URL, Auth: owner{}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	m.ask("signin.start", map[string]any{"code": "browser-code", "code_verifier": "verifier"})
	return m
}

// freeAddr is an address to listen on, its port below the range the system gives outgoing connections.
func freeAddr(t *testing.T) string {
	t.Helper()
	for range 1000 {
		if addr := fmt.Sprintf("127.0.0.1:%d", 20000+rand.IntN(12000)); nodes.PortFree(addr) {
			return addr
		}
	}
	t.Fatal("no free port")
	return ""
}

func (m *master) ask(method string, params map[string]any) map[string]any {
	m.t.Helper()
	nc, err := net.Dial("unix", m.sock)
	if err != nil {
		m.t.Fatal(err)
	}
	defer nc.Close()
	_ = nc.SetDeadline(time.Now().Add(hangWait))
	params["request_id"] = fmt.Sprint(time.Now().UnixNano())
	in, out := json.NewDecoder(nc), json.NewEncoder(nc)
	var r struct{ Result, Error map[string]any }
	for _, call := range []map[string]any{{"method": "hello", "params": map[string]any{"client": "test", "protocol": 1, "key": "k"}}, {"method": method, "params": params}} {
		call["jsonrpc"], call["id"] = "2.0", 1
		if err := out.Encode(call); err != nil {
			m.t.Fatal(err)
		}
		r.Result = nil
		if err := in.Decode(&r); err != nil || r.Error != nil {
			m.t.Fatalf("%s: %v %v", method, r.Error, err)
		}
	}
	return r.Result
}

// link is a pairing link of m, as its QR carries it.
func (m *master) link() string {
	m.t.Helper()
	res := m.ask("device.pair", map[string]any{})
	l, _ := res["web_link"].(string)
	if u, err := url.Parse(l); err != nil || u.Host != m.path.ln.Addr().String() || !strings.Contains(u.Fragment, "tk=") {
		m.t.Fatalf("the pairing link is not of the path and the relay: %v", res)
	}
	return l
}

// phones is the ids of the ios devices m lists.
func (m *master) phones() []string {
	m.t.Helper()
	var ids []string
	list, _ := m.ask("devices.list", map[string]any{})["devices"].([]any)
	for _, v := range list {
		if d, _ := v.(map[string]any); d["kind"] == "ios" {
			ids = append(ids, d["id"].(string))
		}
	}
	return ids
}

// native is the phone's native side in a test.
type native struct {
	messages chan string
	closed   chan int64
	removed  chan string
}

func newPhone() (*Client, *native) {
	n := &native{messages: make(chan string, 64), closed: make(chan int64, 8), removed: make(chan string, 8)}
	return newClient(keys, n), n
}

func (n *native) Message(_ int64, data string) { n.messages <- data }
func (n *native) Closed(conn int64, _ string)  { n.closed <- conn }
func (n *native) Removed(cluster, _ string)    { n.removed <- cluster }
func next[T any](t *testing.T, ch chan T, what string) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(hangWait):
		t.Fatal("never came: " + what)
		panic("")
	}
}

// hello connects c, says hello as the app does, and answers the connection and the master's reply.
func hello(t *testing.T, c *Client, n *native) (int64, string) {
	t.Helper()
	id, err := c.picked()
	if err != nil {
		t.Fatal(err)
	}
	conn, err := c.Connect(id)
	if err != nil {
		t.Fatal(err)
	}
	if want := c.way(conn.Number); want == "" || conn.Way != want {
		t.Fatalf("connection reports %q, want %q", conn.Way, want)
	}
	if err := c.Send(conn.Number, `{"jsonrpc":"2.0","id":7,"method":"hello","params":{"client":"phone","protocol":1}}`); err != nil {
		t.Fatal(err)
	}
	return conn.Number, next(t, n.messages, "the hello's reply")
}

func (c *Client) way(conn int64) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if l := c.links[conn]; l != nil {
		return l.way
	}
	return ""
}

func join(t *testing.T, c *Client, m *master) string {
	t.Helper()
	id, err := c.Join(m.link(), "Phone")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.forget(id); _ = keys.Delete(listRoot, listSpace, listName) })
	return id
}

func clusters(t *testing.T, c *Client) []cluster {
	t.Helper()
	raw, err := c.Clusters()
	var list []cluster
	if err != nil || json.Unmarshal([]byte(raw), &list) != nil {
		t.Fatalf("clusters: %q %v", raw, err)
	}
	return list
}

func TestAPhoneOfTwoClustersLeavesOneAndKeepsTheOther(t *testing.T) {
	one, two := startMaster(t), startMaster(t)
	c, n := newPhone()
	a, b := join(t, c, one), join(t, c, two)
	if list := clusters(t, c); len(list) != 2 || list[0].ID != a || list[1].ID != b || list[0].Picked || !list[1].Picked {
		t.Fatalf("after two joins: %+v", list)
	}
	if err := c.Pick(a); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Connect(b); err == nil {
		t.Fatal("a cluster that is not picked was connected")
	}
	conn, said := hello(t, c, n)
	ma, _ := joined.Of(a)
	mb, _ := joined.Of(b)
	if !strings.Contains(said, `"result"`) || strings.Contains(said, ma.Token) {
		t.Fatalf("hello: %s", said)
	}
	if ka, _ := hlclient.EncPub(a); ka == "" {
		t.Fatal("no key of the phone's own")
	} else if kb, _ := hlclient.EncPub(b); ka == kb || ma.Token == mb.Token {
		t.Fatal("the two clusters share a credential")
	}

	told, err := c.Leave(a)
	if err != nil || !told {
		t.Fatalf("leave: %v %v", told, err)
	}
	if got := next(t, n.closed, "the end of the connection"); got != conn {
		t.Fatalf("connection %d ended, want %d", got, conn)
	}
	if keys.of(a) != 0 || len(one.phones()) != 0 {
		t.Fatalf("left: %d entries here, phones there %v", keys.of(a), one.phones())
	}
	if list := clusters(t, c); len(list) != 1 || list[0].ID != b || !list[0].Picked || len(two.phones()) != 1 {
		t.Fatalf("the other cluster: %+v, phones %v", list, two.phones())
	}
	if _, said := hello(t, c, n); !strings.Contains(said, `"result"`) {
		t.Fatalf("hello at the other: %s", said)
	}
	select {
	case id := <-n.removed:
		t.Fatalf("a cluster left by the phone was said removed: %s", id)
	default:
	}
}

func TestLeavingAMasterThatIsAwayStillDropsTheClusterHere(t *testing.T) {
	m := startMaster(t)
	c, _ := newPhone()
	id := join(t, c, m)
	mm, _ := joined.Of(id)
	mm.Addrs, mm.Keys = []string{"127.0.0.1:1"}, nil // no way to it
	if err := joined.Keep(id, mm); err != nil {
		t.Fatal(err)
	}
	if told, err := c.Leave(id); told || err != nil {
		t.Fatalf("leave: %v %v", told, err)
	}
	if list := clusters(t, c); len(list) != 0 || keys.of(id) != 0 {
		t.Fatalf("still here: %+v, %d entries", list, keys.of(id))
	}
}

// A cluster whose leaving the app's end cut short is gone after the next start.
func TestALeaveCutShortIsFinishedAtTheNextStart(t *testing.T) {
	m := startMaster(t)
	c, _ := newPhone()
	id := join(t, c, m)
	if err := c.edit(func(list []cluster) []cluster { list[0].Left, list[0].Picked = true, false; return list }); err != nil {
		t.Fatal(err)
	}
	c, _ = newPhone()
	if list := clusters(t, c); len(list) != 0 {
		t.Fatalf("a cluster being left is listed: %+v", list)
	}
	for end := time.Now().Add(hangWait); keys.of(id) != 0 || len(m.phones()) != 0; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("it was not finished")
		}
	}
}

func TestJoiningAClusterAgainTakesTheOldJoinsPlace(t *testing.T) {
	m := startMaster(t)
	c, _ := newPhone()
	old := join(t, c, m)
	id := join(t, c, m)
	if list := clusters(t, c); len(list) != 1 || list[0].ID != id || !list[0].Picked {
		t.Fatalf("%+v", list)
	}
	for end := time.Now().Add(hangWait); keys.of(old) != 0 || len(m.phones()) != 1; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("the old join stays: %d entries, phones %v", keys.of(old), m.phones())
		}
	}
}

func TestAJoinThatFailsKeepsNothing(t *testing.T) {
	m := startMaster(t)
	c, _ := newPhone()
	link := m.link()
	first, err := c.Join(link, "Phone")
	if err != nil {
		t.Fatal(err)
	}
	before := len(keys.kept)
	if _, err := c.Join(link, "Phone"); err == nil {
		t.Fatal("a spent link joined")
	}
	if list := clusters(t, c); len(keys.kept) != before || len(list) != 1 || list[0].ID != first {
		t.Fatalf("%d entries, were %d; %+v", len(keys.kept), before, list)
	}
	if _, err := c.Leave(first); err != nil {
		t.Fatal(err)
	}
}

func TestAPhoneTheComputerRemovedForgetsThatClusterAlone(t *testing.T) {
	one, two := startMaster(t), startMaster(t)
	c, n := newPhone()
	b, a := join(t, c, two), join(t, c, one)
	hello(t, c, n)
	one.ask("device.revoke", map[string]any{"device": one.phones()[0]})
	next(t, n.closed, "the end of the connection")
	if _, said := hello(t, c, n); !strings.Contains(said, `"unpaired"`) {
		t.Fatalf("hello of a removed phone: %s", said)
	}
	if got := next(t, n.removed, "the word that it was removed"); got != a || keys.of(a) != 0 {
		t.Fatalf("removed %s, want %s; %d entries left", got, a, keys.of(a))
	}
	if list := clusters(t, c); len(list) != 1 || list[0].ID != b || !list[0].Picked {
		t.Fatalf("%+v", list)
	}
}

func TestAPhoneRemovedOverTheRelayForgetsTheClusterOnReconnect(t *testing.T) {
	master := startMaster(t)
	phone, native := newPhone()
	id := join(t, phone, master)
	master.path.hang(true)
	conn, said := hello(t, phone, native)
	if phone.way(conn) != relayed || !strings.Contains(said, `"result"`) {
		t.Fatalf("the phone did not reach the master over the relay: %s", said)
	}
	master.ask("device.revoke", map[string]any{"device": master.phones()[0]})
	next(t, native.closed, "the relay connection to close")
	if _, err := phone.Connect(id); err == nil {
		t.Fatal("the phone reconnected after removal")
	}
	if got := next(t, native.removed, "the relay removal"); got != id {
		t.Fatalf("removed %s, want %s", got, id)
	}
	if list := clusters(t, phone); len(list) != 0 {
		t.Fatalf("the phone still shows the cluster: %+v", list)
	}
}

func TestTheWayFollowsTheNetwork(t *testing.T) {
	m := startMaster(t)
	c, n := newPhone()
	join(t, c, m)
	conn, _ := hello(t, c, n)
	if way := c.way(conn); way != direct {
		t.Fatalf("at home the way is %q", way)
	}

	m.path.hang(true)
	t0 := time.Now()
	c.NetworkChanged()
	next(t, n.closed, "the end of the direct connection")
	conn, said := hello(t, c, n)
	if way := c.way(conn); way != relayed || !strings.Contains(said, `"result"`) {
		t.Fatalf("away the way is %q: %s", way, said)
	}
	t.Logf("to the relay in %v", time.Since(t0))

	m.path.hang(false)
	c.NetworkChanged()
	if got := next(t, n.closed, "the end of the relayed connection"); got != conn {
		t.Fatalf("connection %d ended, want %d", got, conn)
	}
	conn, _ = hello(t, c, n)
	if way := c.way(conn); way != direct {
		t.Fatalf("home again the way is %q", way)
	}

	// A change the connection lives through ends nothing.
	c.NetworkChanged()
	time.Sleep(changeWait + 500*time.Millisecond)
	if c.way(conn) != direct {
		t.Fatal("a connection that answers was ended")
	}
}

// A direct door slower than the relay's start beside it is still the one settled on once it answers again.
func TestASlowDirectDoorIsReturnedToAndKept(t *testing.T) {
	m := startMaster(t)
	c, n := newPhone()
	join(t, c, m)
	m.path.hang(true)
	conn, _ := hello(t, c, n)
	if way := c.way(conn); way != relayed {
		t.Fatalf("away the way is %q", way)
	}
	m.path.hang(false)
	m.path.delay(directHead)
	c.NetworkChanged()
	next(t, n.closed, "the end of the relayed connection")
	conn, _ = hello(t, c, n)
	if way := c.way(conn); way != direct {
		t.Fatalf("home again the way is %q", way)
	}
}

// A connected phone keeps the doors its computer says it serves now, in place of the ones it had.
func TestAConnectedPhoneKeepsTheDoorsItsComputerSays(t *testing.T) {
	m := startMaster(t)
	c, n := newPhone()
	id := join(t, c, m)
	was, _ := joined.Of(id)
	if _, err := joined.Update(id, was.Token, func(kept *joined.Master) { kept.Addrs = append([]string{"127.0.0.1:1"}, kept.Addrs...) }); err != nil {
		t.Fatal(err)
	}
	hello(t, c, n)
	want := []string{m.path.ln.Addr().String()}
	for deadline := time.Now().Add(hangWait); ; time.Sleep(100 * time.Millisecond) {
		now, ok := joined.Of(id)
		if ok && slices.Equal(now.Addrs, want) && now.Fingerprint == was.Fingerprint {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the phone keeps %v, want %v", now.Addrs, want)
		}
	}
	select {
	case got := <-n.messages:
		if strings.Contains(got, doorNotice) {
			t.Fatalf("the notice reached the app: %s", got)
		}
	default:
	}
}

func TestOnlyADialNothingAnsweredWithNoRelayIsNoWay(t *testing.T) {
	silent := errors.New("direct: i/o timeout")
	refused := fmt.Errorf("direct: %w", &hlclient.DoorRefused{Status: 401, Said: "no"})
	noRelay := fmt.Errorf("relay: %w", hlclient.ErrNoRelay)
	for name, c := range map[string]struct {
		err  error
		want bool
	}{
		"nothing answered, no relay":   {errors.Join(silent, noRelay), true},
		"nothing answered, a relay":    {errors.Join(silent, errors.New("relay: i/o timeout")), false},
		"a door refused the phone":     {errors.Join(refused, noRelay), false},
		"the dial was stopped":         {errStopped, false},
		"the network changed under it": {errChanged, false},
	} {
		if got := noWay(c.err); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestAConnectWithNoAddressAnsweringAndNoRelaySaysSo(t *testing.T) {
	m := startMaster(t)
	c, _ := newPhone()
	id := join(t, c, m)
	kept, _ := joined.Of(id)
	away := kept
	away.Addrs = []string{"127.0.0.1:1"}
	if err := joined.Keep(id, away); err != nil {
		t.Fatal(err)
	}
	if err := accountsrv.Forget(id); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Connect(id); !errors.Is(err, errNoWay) {
		t.Fatalf("connect: %v", err)
	}
}
