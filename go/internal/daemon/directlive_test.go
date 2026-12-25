package daemon

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/holepunch"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/scheduler/procload"
)

// One live run of the direct path between two networks, in two halves that meet in a mailbox: HANDLINE_LIVE_MAILBOX, a branch of a
// GitHub repository as owner/repo@branch, which each half reads and writes with gh. TestLiveDirectPathMain is the main computer,
// signed in to the account server HANDLINE_ACCOUNT_SERVER names; TestLiveDirectPathFar is a machine on another network that joins it
// by a pairing link sealed to a key only it holds, so the branch never carries the link in the clear. Both need HANDLINE_LIVE=1, and
// the far half the same HANDLINE_ACCOUNT_SERVER when it is not Handline's own: a link brings no account server in. Each
// run takes a fresh branch, since a file put there is never overwritten, and go test's -timeout 70m: the halves wait for each other.

// The mailbox's messages, in the order they are put.
const (
	boxFarKey   = "far-key"  // the far side's X25519 public key
	boxLink     = "link"     // the pairing link and where to fetch the big body, sealed to far-key
	boxMeasured = "measured" // the far side's numbers, or why it failed; it keeps its link up until bye
	boxBye      = "bye"      // the main computer has looked at its relay door
)

// liveCopy is how much of an agent's server's big body on the main computer the far side fetches over the direct path.
const liveCopy = 10 << 20

type liveLink struct {
	Link    string `json:"link"`
	Node    string `json:"node"`
	Port    int    `json:"port"`
	Version string `json:"version"`
}

type liveMeasured struct {
	Device    string `json:"device"`
	Joined    string `json:"joined"`
	Direct    string `json:"direct"`
	Kind      string `json:"kind"`
	RoundTrip string `json:"round_trip"`
	Copy      string `json:"copy"`
	Relayed   int    `json:"relayed"`
	Failed    bool   `json:"failed,omitempty"`
}

func liveMailbox(t *testing.T) mailbox {
	t.Helper()
	repo, branch, ok := strings.Cut(os.Getenv("HANDLINE_LIVE_MAILBOX"), "@")
	if os.Getenv("HANDLINE_LIVE") != "1" || !ok || repo == "" || branch == "" {
		t.Skip("HANDLINE_LIVE=1 and HANDLINE_LIVE_MAILBOX=owner/repo@branch run it")
	}
	return mailbox{repo: repo, branch: branch}
}

// The main computer's half: it signs in with a device code a person approves (HANDLINE_LIVE_OPEN=1 opens its page in the browser),
// gives the far side a pairing link whose door nobody answers at, and once the far side has measured its direct path, sees that no
// connection is left through its relay door; both machines leave the account server at the end.
func TestLiveDirectPathMain(t *testing.T) {
	t.Parallel()
	box := liveMailbox(t)
	server := os.Getenv("HANDLINE_ACCOUNT_SERVER")
	if server == "" {
		t.Skip("HANDLINE_ACCOUNT_SERVER names the account server")
	}
	d, m := startPort(t, func(c *Config) { c.Auth, c.AccountServer = fakeAuth{key: "k", agent: "a"}, server })
	liveSignIn(t, d)
	liveMain(t, d, m, box)
}

// liveMain is the main computer's half once d is signed in, its tracker reading m.
func liveMain(t *testing.T, d *Daemon, m *machine, box liveBox) {
	t.Helper()
	q, ok := d.relayLink()
	if !ok {
		t.Fatal("the pairing link carries no relay")
	}
	ln := listen(t)
	go func() { _ = http.Serve(ln, testServer()) }()
	port := m.serve(4242, procload.ProcEnv{Agent: "alice", Home: d.cfg.Home}, ln)

	farKey, err := box.get(boxFarKey, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	code, _, _ := d.dev.PairAt(10*time.Minute, devices.Door{}, "")
	msg, _ := json.Marshal(liveLink{Link: "https://127.0.0.1:1/#pair=" + url.QueryEscape(code) + "&" + q.Encode(), Node: d.nodes.Self,
		Port: port, Version: d.nodes.Version})
	sealed, err := seal(farKey, msg)
	if err != nil {
		t.Fatal(err)
	}
	if err := box.put(boxLink, sealed); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = box.put(boxBye, []byte("bye")) })
	b, err := box.get(boxMeasured, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	var got liveMeasured
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Device != "" {
		t.Cleanup(func() { revokeAndWaitGone(t, d, got.Device) })
	}
	if got.Failed {
		t.Fatal("the far side failed; its log says why")
	}
	fmt.Fprintf(os.Stderr, "the far side joined over the relay in %s, linked on a direct path in %s (%s), round trip %s, %d MB in %s, linked over the relay %d times\n",
		got.Joined, got.Direct, got.Kind, got.RoundTrip, liveCopy>>20, got.Copy, got.Relayed)
	began := time.Now()
	waitTrue(t, "a connection stayed open through the relay door, or the door closed", time.Minute, func() bool { return relayDoorConns(d) == 0 })
	fmt.Fprintf(os.Stderr, "no connection through the relay door %s after the far side measured\n", time.Since(began).Round(time.Millisecond))
}

// relayDoorConns is how many connections are open through d's relay door; -1 while it has none.
func relayDoorConns(d *Daemon) int {
	d.net.mu.Lock()
	r := d.net.relay
	d.net.mu.Unlock()
	if r == nil {
		return -1
	}
	r.l.mu.Lock()
	defer r.l.mu.Unlock()
	return len(r.l.conns)
}

// The far side's half, on a machine of another network with the default ways of finding a path: it joins by the sealed link over
// the relay, runs a runner until it links on a direct path, and through the runner's door asks the main computer's /rpc for a round
// trip and fetches liveCopy bytes from an agent's server there.
func TestLiveDirectPathFar(t *testing.T) {
	t.Parallel()
	box := liveMailbox(t)
	liveFar(t, box, holepunch.Settings{})
}

// liveFar is the far side's half, finding its path as punch says.
func liveFar(t *testing.T, box liveBox, punch holepunch.Settings) {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if err := box.put(boxFarKey, key.PublicKey().Bytes()); err != nil {
		t.Fatal(err)
	}
	sealed, err := box.get(boxLink, 45*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	b, err := open(key, sealed)
	if err != nil {
		t.Fatal(err)
	}
	var l liveLink
	if err := json.Unmarshal(b, &l); err != nil {
		t.Fatal(err)
	}
	home, err := os.MkdirTemp("", "hlf") // short: a socket path holds 104 bytes
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = joined.Forget(home)
		_ = joined.ForgetBoard(home)
		_ = accountsrv.Forget(home)
		os.RemoveAll(home)
	})
	node, err := joined.NodeID(home, nil)
	if err != nil {
		t.Fatal(err)
	}
	var got liveMeasured
	began := time.Now()
	jm, err := hlclient.Join(home, l.Link, "far", "server", node, "")
	if err != nil {
		t.Fatal(err)
	}
	got.Device, got.Joined = jm.Device, time.Since(began).Round(time.Millisecond).String()
	t.Cleanup(func() { // the main computer removes the device from the account server once it hears
		if t.Failed() {
			out, _ := json.Marshal(liveMeasured{Device: jm.Device, Failed: true})
			_ = box.put(boxMeasured, out)
		}
	})

	free, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	door := free.Addr().String()
	free.Close()
	_, doorPort, _ := net.SplitHostPort(door)
	var mu sync.Mutex
	var lines []string
	find := func(s string) []string {
		mu.Lock()
		defer mu.Unlock()
		var out []string
		for _, line := range lines {
			if strings.Contains(line, s) {
				out = append(out, line)
			}
		}
		return out
	}
	began = time.Now()
	r, err := runner.Start(runner.Config{Home: home, Sha: l.Version, Master: jm, Listen: ":" + doorPort, Auth: fakeAuth{}, Punch: punch,
		Log: func(f string, a ...any) {
			s := fmt.Sprintf(f, a...)
			if strings.Contains(s, "linked to the main computer") || strings.Contains(s, "a direct path to the main computer (") {
				fmt.Fprintln(os.Stderr, s) // the log is public: no line that may name an address
			}
			mu.Lock()
			defer mu.Unlock()
			lines = append(lines, s)
		}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(r.Close)
	waitTrue(t, "the runner never linked on a direct path", 3*time.Minute, func() bool { return len(find(overPath)) > 0 })
	got.Direct = time.Since(began).Round(time.Millisecond).String()
	const pathLine = "a direct path to the main computer ("
	if k := find(pathLine); len(k) > 0 {
		got.Kind = strings.TrimSuffix(k[0][strings.Index(k[0], pathLine)+len(pathLine):], ")")
	}
	got.Relayed = len(find(overRelay))

	got.RoundTrip, got.Copy = measurePath(t, door, l, jm.Token)

	out, _ := json.Marshal(got)
	fmt.Fprintf(os.Stderr, "measured: %s\n", out)
	if err := box.put(boxMeasured, out); err != nil {
		t.Fatal(err)
	}
	if _, err := box.get(boxBye, 10*time.Minute); err != nil {
		t.Fatal(err)
	}
}

// measurePath is, through the runner's door at door, the median round trip of a hello to the main computer and how long liveCopy
// bytes from the agent's server l names took.
func measurePath(t *testing.T, door string, l liveLink, token string) (trip, took string) {
	t.Helper()
	ws, resp, err := websocket.DefaultDialer.Dial("ws://"+door+"/rpc", http.Header{"Origin": {"http://" + door}})
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	defer ws.Close()
	c := &wsClient{t: t, ws: ws}
	var trips []time.Duration
	for i := range 11 {
		began := time.Now()
		if r := c.ask(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"hello","params":{"client":"app/1","protocol":1,"token":"%s"}}`, i+1, token)); r["result"] == nil {
			t.Fatalf("hello on the direct path: %v", r)
		}
		trips = append(trips, time.Since(began))
	}
	slices.Sort(trips)
	trip = trips[len(trips)/2].Round(100 * time.Microsecond).String()

	pws, resp, err := websocket.DefaultDialer.Dial(fmt.Sprintf("ws://%s/port?node=%s&port=%d", door, url.QueryEscape(l.Node), l.Port),
		http.Header{"Authorization": {"Bearer " + token}})
	if err != nil {
		t.Fatalf("the agent's server on the main computer: %v", err)
	}
	resp.Body.Close()
	pc := &wsConn{Conn: pws}
	defer pc.Close()
	began := time.Now()
	if _, err := fmt.Fprintf(pc, "GET /big HTTP/1.1\r\nHost: localhost\r\n\r\n"); err != nil {
		t.Fatal(err)
	}
	res, err := http.ReadResponse(bufio.NewReader(pc), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if n, err := io.CopyN(io.Discard, res.Body, liveCopy); n != liveCopy || err != nil {
		t.Fatalf("%d bytes, %v", n, err)
	}
	took = time.Since(began).Round(time.Millisecond).String()
	return trip, took
}

// seal encrypts msg to the X25519 public key to: a fresh key's public half, then AES-GCM under a key derived from the two.
func seal(to, msg []byte) ([]byte, error) {
	pub, err := ecdh.X25519().NewPublicKey(to)
	if err != nil {
		return nil, err
	}
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	aead, err := sealKey(eph, pub)
	if err != nil {
		return nil, err
	}
	return aead.Seal(eph.PublicKey().Bytes(), make([]byte, aead.NonceSize()), msg, nil), nil // the key is used once
}

// open is seal undone with the private key it was sealed to.
func open(key *ecdh.PrivateKey, sealed []byte) ([]byte, error) {
	if len(sealed) < 32 {
		return nil, errors.New("sealed: too short")
	}
	pub, err := ecdh.X25519().NewPublicKey(sealed[:32])
	if err != nil {
		return nil, err
	}
	aead, err := sealKey(key, pub)
	if err != nil {
		return nil, err
	}
	return aead.Open(nil, make([]byte, aead.NonceSize()), sealed[32:], nil)
}

func sealKey(mine *ecdh.PrivateKey, theirs *ecdh.PublicKey) (cipher.AEAD, error) {
	shared, err := mine.ECDH(theirs)
	if err != nil {
		return nil, err
	}
	k, err := hkdf.Key(sha256.New, shared, nil, "handline live mailbox", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// liveBox is where the two halves leave each other messages.
type liveBox interface {
	put(name string, msg []byte) error
	get(name string, within time.Duration) ([]byte, error)
}

// mailbox is files on a branch of a GitHub repository, read and written with gh.
type mailbox struct{ repo, branch string }

func (b mailbox) put(name string, msg []byte) error {
	args := []string{"api", "-X", "PUT", "repos/" + b.repo + "/contents/" + name, "-f", "branch=" + b.branch, "-f", "message=live run",
		"-f", "content=" + base64.StdEncoding.EncodeToString([]byte(base64.StdEncoding.EncodeToString(msg)))}
	var err error
	for range 12 { // two writes to the branch at once refuse one of them
		var out []byte
		if out, err = exec.Command("gh", args...).CombinedOutput(); err == nil {
			return nil
		}
		err = fmt.Errorf("gh api put %s: %w: %s", name, err, out)
		time.Sleep(time.Second)
	}
	return err
}

// get waits up to within for the file name and is its message.
func (b mailbox) get(name string, within time.Duration) ([]byte, error) {
	deadline := time.Now().Add(within)
	for {
		out, err := exec.Command("gh", "api", "-H", "Accept: application/vnd.github.raw", "repos/"+b.repo+"/contents/"+name+"?ref="+url.QueryEscape(b.branch)).Output()
		if err == nil {
			return base64.StdEncoding.DecodeString(strings.TrimSpace(string(out)))
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("no %s in the mailbox after %s: %w", name, within, err)
		}
		time.Sleep(3 * time.Second)
	}
}
