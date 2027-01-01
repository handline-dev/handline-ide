package daemon

import (
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

type askApplicant struct {
	device accounttest.Device
	keys   relay.Keypair
	main   []byte
	dialer *relay.Dialer
}

const approveAsk, refuseAsk = true, false

func newAskApplicant(t *testing.T, daemon *Daemon, server *accounttest.Server, person string) askApplicant {
	t.Helper()
	key, err := relay.NewKeypair()
	if err != nil {
		t.Fatal(err)
	}
	main, err := accountsrv.StaticKey(daemon.cfg.Home)
	if err != nil {
		t.Fatal(err)
	}
	return registeredAskApplicant(t, server, person, key, main.Public)
}

func registeredAskApplicant(t *testing.T, server *accounttest.Server, person string, key relay.Keypair, main []byte) askApplicant {
	t.Helper()
	device, ok := server.AppDevice(person, relay.EncodeKey(key.Public))
	if !ok {
		t.Fatal("the account has no membership")
	}
	tokens := &accountsrv.Tokens{C: accountsrv.New(server.URL), Key: device.Key}
	dialer := &relay.Dialer{Base: server.URL, Token: tokens.Get, Key: key, Keys: func() [][]byte { return [][]byte{main} }}
	t.Cleanup(dialer.Close)
	return askApplicant{device: device, keys: key, main: main, dialer: dialer}
}

func (app askApplicant) dial(t *testing.T) *wsClient {
	t.Helper()
	dialer := websocket.Dialer{NetDialContext: app.dialer.DialContext, HandshakeTimeout: hangWait}
	ws, response, err := dialer.Dial("ws://master/rpc", nil)
	if response != nil {
		response.Body.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close() })
	return &wsClient{t: t, ws: ws}
}

func askWire(method string, params map[string]any) map[string]any {
	return map[string]any{"jsonrpc": "2.0", "id": 51, "method": method, "params": params}
}

func askCall(t *testing.T, client *wsClient, method string, params map[string]any) map[string]any {
	t.Helper()
	if err := client.ws.WriteJSON(askWire(method, params)); err != nil {
		t.Fatal(err)
	}
	return askedReply(t, client)
}

func askedReply(t *testing.T, client *wsClient) map[string]any {
	t.Helper()
	for until := time.Now().Add(hangWait); ; {
		got, ok := client.recv(time.Until(until))
		if !ok {
			t.Fatal("no approval RPC reply")
		}
		if got["id"] == float64(51) {
			return got
		}
		client.held = append(client.held, got)
	}
}

func startDeviceAsk(t *testing.T, connection *wsClient, name, node string, nonce [32]byte) map[string]any {
	t.Helper()
	digest := sha256.Sum256(nonce[:])
	reply := askCall(t, connection, "device.ask", map[string]any{
		"name": name, "node": node, "commitment": base64.RawURLEncoding.EncodeToString(digest[:]), "request_id": "ask",
	})
	result, ok := reply["result"].(map[string]any)
	if !ok {
		t.Fatalf("start device.ask: %v", reply)
	}
	return result
}

func revealDeviceAsk(t *testing.T, connection *wsClient, ask map[string]any, nonce [32]byte) map[string]any {
	t.Helper()
	return askCall(t, connection, "device.ask_reveal", map[string]any{
		"ask": ask["ask"], "challenge": ask["challenge"], "nonce": base64.RawURLEncoding.EncodeToString(nonce[:]), "request_id": "reveal",
	})
}

func decideAsk(t *testing.T, connection *wsClient, id any, approve bool) map[string]any {
	t.Helper()
	return askCall(t, connection, "device.ask_decide", map[string]any{"ask": id, "approve": approve, "request_id": "decide"})
}

func askRows(t *testing.T, connection *wsClient) []any {
	t.Helper()
	reply := askCall(t, connection, "device.asks", map[string]any{})
	return reply["result"].(map[string]any)["asks"].([]any)
}

func checkAskRow(t *testing.T, raw any, id any, state string, at time.Time) {
	t.Helper()
	row := raw.(map[string]any)
	gotAt, err := time.Parse(time.RFC3339Nano, row["at"].(string))
	_, hasCode := row["code"]
	_, hasExpiry := row["expires_at"]
	if row["id"] != id || row["state"] != state || err != nil || !gotAt.Equal(at) || hasCode != (state == "waiting") || hasExpiry {
		t.Fatalf("ask row = %v, want %v %s at %v", row, id, state, at)
	}
}

func askOwner(t *testing.T, daemon *Daemon) *wsClient {
	t.Helper()
	if _, err := daemon.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(daemon.dev)
	token := joinAs(t, daemon, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string)
	return helloAs(t, daemon, token)
}

func TestDeviceAskKeepsAMembersRegistrationAndRoutesOnlyToTheirDevices(t *testing.T) {
	t.Parallel()
	daemon, server := startSignedIn(t)
	owner := askOwner(t, daemon)
	invite, err := hlclient.ReadInvite(inviteLink(t, daemon, owner))
	if err != nil {
		t.Fatal(err)
	}
	joined, _, err := hlclient.JoinInvite(t.TempDir(), invite, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"},
		hlclient.Joining{Name: "Mina", DeviceName: "Mina's phone", Kind: "ios"})
	if err != nil {
		t.Fatal(err)
	}
	member := helloAs(t, daemon, joined.Token)
	phoneKey, phoneHash := pairAskNoticePhones(t, daemon)
	if reply := rpcAs(member, "subscribe", `{"topics":["device_asks"]}`); reply["result"] == nil {
		t.Fatalf("subscribe: %v", reply)
	}
	app := newAskApplicant(t, daemon, server, "p2")
	connection := app.dial(t)
	var nonce [32]byte
	_, _ = rand.Read(nonce[:])
	started := startDeviceAsk(t, connection, "new laptop", "new-member-node", nonce)
	approvers, _ := started["approvers"].([]any)
	if len(approvers) != 1 || approvers[0].(map[string]any)["kind"] != "ios" {
		t.Fatalf("the response did not identify the approver's platform: %v", approvers)
	}
	if rows := askRows(t, member); len(rows) != 0 {
		t.Fatalf("request before reveal: %v", rows)
	}
	if reply := revealDeviceAsk(t, app.dial(t), started, nonce); gate(reply) != "device_ask" {
		t.Fatalf("different connection could reveal: %v", reply)
	}
	if reply := revealDeviceAsk(t, connection, started, nonce); reply["result"] == nil {
		t.Fatalf("reveal: %v", reply)
	}
	if reply := revealDeviceAsk(t, connection, started, nonce); gate(reply) != "device_ask" {
		t.Fatalf("duplicate reveal: %v", reply)
	}
	flushAskNotices(t, daemon)
	notices := server.Pushes()
	if len(notices) != 1 || notices[0]["token"] != "token-member" || notices[0]["silent"] != false ||
		notices[0]["badge"] != nil || notices[0]["sealed"] == nil {
		t.Fatalf("shown notices: %v", notices)
	}
	wantNotice := map[string]any{
		"title": "Is this your new Mac?", "body": "new laptop, signed in as " + app.device.Email,
		"kind": "device_ask", "id": started["ask"],
	}
	if got := openAskNotice(t, phoneKey, phoneHash, notices[0]); !reflect.DeepEqual(got, wantNotice) {
		t.Fatalf("shown content: %v", got)
	}
	checkMemberAskNumber(t, member, app, started, nonce)
	waiting := askRows(t, member)[0].(map[string]any)
	expires, err := time.Parse(time.RFC3339, started["expires_at"].(string))
	if err != nil {
		t.Fatal(err)
	}
	deadline, err := time.Parse(time.RFC3339Nano, waiting["at"].(string))
	if err != nil || !deadline.Truncate(time.Second).Equal(expires) {
		t.Fatalf("waiting deadline disagrees with device.ask: %v", waiting)
	}
	checkAskRow(t, waiting, started["ask"], "waiting", deadline)
	if len(askRows(t, owner)) != 0 || gate(decideAsk(t, owner, started["ask"], approveAsk)) != "device_ask" {
		t.Fatal("owner could see or approve someone else's request")
	}
	if reply := decideAsk(t, member, started["ask"], approveAsk); reply["result"] == nil {
		t.Fatalf("approve: %v", reply)
	}
	flushAskNotices(t, daemon)
	withdrawals := server.Pushes()
	if len(withdrawals) != 1 || withdrawals[0]["token"] != "token-member" ||
		withdrawals[0]["silent"] != true || withdrawals[0]["badge"] != nil || withdrawals[0]["sealed"] == nil {
		t.Fatalf("settled notices: %v", withdrawals)
	}
	if got := openAskNotice(t, phoneKey, phoneHash, withdrawals[0]); !reflect.DeepEqual(got, map[string]any{"withdraw": notices[0]["collapse"]}) {
		t.Fatalf("withdrawal content: %v", got)
	}
	approved := askRows(t, member)[0].(map[string]any)
	settledAt, err := time.Parse(time.RFC3339Nano, approved["at"].(string))
	if err != nil || settledAt.IsZero() || !settledAt.Before(expires) {
		t.Fatalf("expected approval time before %v: %v", expires, approved)
	}
	checkAskRow(t, approved, started["ask"], "approved", settledAt)
	decided := decideAsk(t, member, started["ask"], approveAsk)["error"].(map[string]any)["data"].(map[string]any)["settled"].(map[string]any)
	if decided["outcome"] != "approved" || decided["same"] != true || decided["device"] == nil || decided["by"] == nil {
		t.Fatalf("an ask approved on a phone says on which device and by whom: %v", decided)
	}
	if len(askRows(t, owner)) != 0 || gate(decideAsk(t, member, started["ask"], refuseAsk)) != "settled" ||
		gate(decideAsk(t, owner, started["ask"], refuseAsk)) != "device_ask" {
		t.Fatal("settled ask leaked to the owner, or could be decided again without saying it was settled")
	}
	if err := connection.ws.Close(); err != nil {
		t.Fatal(err)
	}
	connection, recoveredID := requestAndApproveMac(t, app, member, "new laptop", "new-member-node")
	grant := approvedAskGrant(t, connection, recoveredID)
	relayGrant := grant["relay"].(map[string]any)
	if relayGrant["device"] != app.device.ID || relayGrant["owner"] != false || relayGrant["key"] != nil ||
		daemon.accountDevice(grant["device"].(string)) != app.device.ID {
		t.Fatalf("member registration changed: %v", relayGrant)
	}
	helloAs(t, daemon, grant["token"].(string))
	if duplicate := askCall(t, connection, "device.ask_wait", map[string]any{"ask": recoveredID}); gate(duplicate) != "device_ask" {
		t.Fatalf("read pairing twice: %v", duplicate)
	}
}

func pairAskNoticePhones(t *testing.T, daemon *Daemon) (hpke.PrivateKey, string) {
	t.Helper()
	paired, err := daemon.dev.Devices()
	if err != nil {
		t.Fatal(err)
	}
	key, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	relayKey, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	store := dbpkg.DeviceStore{DB: daemon.db}
	var memberHash string
	for _, device := range paired {
		token := "token-owner"
		if device.Person == "p2" {
			token = "token-member"
			memberHash = device.TokenHash
		}
		if err := store.SetEncPub(device.ID, relay.EncodeKey(relayKey.PublicKey().Bytes())); err != nil {
			t.Fatal(err)
		}
		if ok, err := daemon.dev.SetPush(device.ID, devices.Push{Platform: push.APNs, Token: token, SealPub: base64.RawURLEncoding.EncodeToString(key.PublicKey().Bytes())}); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	return key, memberHash
}

func openAskNotice(t *testing.T, phoneKey hpke.PrivateKey, tokenHash string, notice map[string]any) map[string]any {
	t.Helper()
	sealed, err := base64.RawURLEncoding.DecodeString(notice["sealed"].(string))
	if err != nil || len(sealed) <= 1120 {
		t.Fatalf("invalid sealed notice: %v", err)
	}
	body, err := hpke.Open(phoneKey, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), []byte("handline notice v1 "+tokenHash), sealed)
	if err != nil {
		t.Fatal(err)
	}
	var content map[string]any
	if err := json.Unmarshal(body, &content); err != nil {
		t.Fatal(err)
	}
	return content
}

func flushAskNotices(t *testing.T, daemon *Daemon) {
	t.Helper()
	done := make(chan struct{})
	daemon.push.Put(push.Note{Person: "no recipients", Sent: func() error { close(done); return nil }})
	select {
	case <-done:
	case <-time.After(hangWait):
		t.Fatal("push queue did not drain")
	}
}

func requestAndApproveMac(t *testing.T, app askApplicant, approver *wsClient, name, node string) (*wsClient, any) {
	t.Helper()
	connection := app.dial(t)
	var nonce [32]byte
	_, _ = rand.Read(nonce[:])
	retry := startDeviceAsk(t, connection, name, node, nonce)
	if reply := revealDeviceAsk(t, connection, retry, nonce); reply["result"] == nil {
		t.Fatalf("recovery reveal: %v", reply)
	}
	if reply := decideAsk(t, approver, retry["ask"], approveAsk); reply["result"] == nil {
		t.Fatalf("recovery approval: %v", reply)
	}
	return connection, retry["ask"]
}

func checkMemberAskNumber(t *testing.T, member *wsClient, app askApplicant, started map[string]any, nonce [32]byte) {
	t.Helper()
	event, delivered := member.next(hangWait)
	if !delivered || event["params"].(map[string]any)["type"] != "device.ask_changed" {
		t.Fatalf("no targeted approval notification: %v", event)
	}
	challenge, err := relay.DecodeKey(started["challenge"].(string))
	if err != nil {
		t.Fatal(err)
	}
	want := devices.ApprovalCode([32]byte(app.main), [32]byte(app.keys.Public), nonce, [32]byte(challenge))
	rows := askRows(t, member)
	if len(rows) != 1 || rows[0].(map[string]any)["code"] != want || rows[0].(map[string]any)["email"] != app.device.Email || app.device.Email == "" {
		t.Fatalf("approver saw %v, wanted code %s", rows, want)
	}
}

func approvedAskGrant(t *testing.T, client *wsClient, id any) map[string]any {
	t.Helper()
	reply := askCall(t, client, "device.ask_wait", map[string]any{"ask": id})
	result, _ := reply["result"].(map[string]any)
	if result["state"] != "approved" {
		t.Fatalf("approval result: %v", reply)
	}
	return result["grant"].(map[string]any)
}

func TestDeviceAskMintsAnOwnerGrantOnlyAfterApproval(t *testing.T) {
	t.Parallel()
	daemon, server := startSignedIn(t, func(cfg *Config) { cfg.Auth = fakeAuth{key: "k"} })
	askOwner(t, daemon)
	founder := pipeTo(t, daemon, "k")
	app := newAskApplicant(t, daemon, server, "")
	connection := app.dial(t)
	var nonce [32]byte
	_, _ = rand.Read(nonce[:])
	started := startDeviceAsk(t, connection, "Studio", "new-owner-node", nonce)
	if reply := revealDeviceAsk(t, connection, started, nonce); reply["result"] == nil {
		t.Fatalf("reveal: %v", reply)
	}
	if len(server.Devices()) != 2 || app.device.Owner {
		t.Fatal("opening an ask minted an owner grant")
	}
	id := started["ask"].(string)
	if err := connection.ws.WriteJSON(askWire("device.ask_wait", map[string]any{"ask": id})); err != nil {
		t.Fatal(err)
	}
	if reply := founder.ask(`{"jsonrpc":"2.0","id":4,"method":"device.ask_decide","params":{"ask":"` + id + `","approve":true,"request_id":"decide"}}`); reply["result"] == nil {
		t.Fatalf("approve on main: %v", reply)
	}
	got := askedReply(t, connection)["result"].(map[string]any)
	if got["state"] != "approved" {
		t.Fatalf("the applicant's waiting call: %v", got["state"])
	}
	grant := got["grant"].(map[string]any)
	relayGrant := grant["relay"].(map[string]any)
	if relayGrant["owner"] != true || relayGrant["device"] == app.device.ID || relayGrant["key"] == nil ||
		daemon.accountDevice(grant["device"].(string)) != relayGrant["device"] {
		t.Fatal("approval did not bind a new owner registration")
	}
}

func TestDeviceAskRefusesADifferentChallengeOrNonce(t *testing.T) {
	t.Parallel()
	daemon, server := startSignedIn(t)
	owner := askOwner(t, daemon)
	app := newAskApplicant(t, daemon, server, "")
	for _, field := range []string{"challenge", "nonce"} {
		connection := app.dial(t)
		var nonce [32]byte
		_, _ = rand.Read(nonce[:])
		started := startDeviceAsk(t, connection, "new Mac", "new-node", nonce)
		params := map[string]any{"ask": started["ask"], "request_id": "reveal",
			"challenge": started["challenge"], "nonce": base64.RawURLEncoding.EncodeToString(nonce[:])}
		nonce[0] ^= 1
		params[field] = base64.RawURLEncoding.EncodeToString(nonce[:])
		if got := askCall(t, connection, "device.ask_reveal", params); gate(got) != "device_ask" {
			t.Fatalf("changed %s: %v", field, got)
		}
		if len(askRows(t, owner)) != 0 || gate(decideAsk(t, owner, started["ask"], approveAsk)) != "device_ask" {
			t.Fatalf("a wrong %s could still be approved", field)
		}
	}
}

func TestDeviceAskCanRecoverAnUnusedOwnerPairing(t *testing.T) {
	t.Parallel()
	daemon, server := startSignedIn(t)
	owner := askOwner(t, daemon)
	app := newAskApplicant(t, daemon, server, "")
	original, _ := requestAndApproveMac(t, app, owner, "Studio", "owner-recovery-node")
	if err := original.ws.Close(); err != nil {
		t.Fatal(err)
	}
	until(t, "the used provisional registration to go away", func() bool { return len(server.Devices()) == 2 })
	app = registeredAskApplicant(t, server, "", app.keys, app.main)
	replacement, approval := requestAndApproveMac(t, app, owner, "Studio", "owner-recovery-node")
	grant := approvedAskGrant(t, replacement, approval)
	if relayGrant := grant["relay"].(map[string]any); relayGrant["owner"] != true || relayGrant["key"] == nil {
		t.Fatal("the replacement did not have an owner relay grant")
	}
	helloAs(t, daemon, grant["token"].(string))
	if err := replacement.ws.Close(); err != nil {
		t.Fatal(err)
	}
	until(t, "superseded account registrations to go away", func() bool { return len(server.Devices()) == 2 })
}

func TestDeviceAskEndsWhenRefusedOrDisconnected(t *testing.T) {
	t.Parallel()
	begin := time.Now()
	daemon, server := startSignedIn(t)
	owner := askOwner(t, daemon)
	app := newAskApplicant(t, daemon, server, "")
	connection := app.dial(t)
	var nonce [32]byte
	_, _ = rand.Read(nonce[:])
	started := startDeviceAsk(t, connection, "Studio", "new-node", nonce)
	if reply := revealDeviceAsk(t, connection, started, nonce); reply["result"] == nil {
		t.Fatalf("reveal: %v", reply)
	}
	if reply := decideAsk(t, owner, started["ask"], refuseAsk); reply["result"] == nil {
		t.Fatalf("refuse: %v", reply)
	}
	result := askCall(t, connection, "device.ask_wait", map[string]any{"ask": started["ask"]})
	if result["result"].(map[string]any)["state"] != "refused" {
		t.Fatalf("refusal result: %v", result)
	}
	refusedID := started["ask"]
	retry := app.dial(t)
	started = startDeviceAsk(t, retry, "Studio", "new-node", nonce)
	if reply := revealDeviceAsk(t, retry, started, nonce); reply["result"] == nil {
		t.Fatalf("retry reveal: %v", reply)
	}
	if err := retry.ws.Close(); err != nil {
		t.Fatal(err)
	}
	until(t, "the disconnected ask to settle", func() bool {
		rows := askRows(t, owner)
		return len(rows) == 2 && rows[0].(map[string]any)["state"] == "ended"
	})
	rows := askRows(t, owner)
	for index, expected := range []struct {
		id    any
		state string
	}{{started["ask"], "ended"}, {refusedID, "refused"}} {
		row := rows[index].(map[string]any)
		at, err := time.Parse(time.RFC3339Nano, row["at"].(string))
		if err != nil || at.Before(begin) || at.After(time.Now()) {
			t.Fatalf("settlement time outside test: %v", row)
		}
		checkAskRow(t, row, expected.id, expected.state, at)
	}
	if gate(decideAsk(t, owner, started["ask"], approveAsk)) != "settled" || len(server.Devices()) != 2 {
		t.Fatal("a disconnected ask registered an owner grant")
	}
	// An ask already refused is settled: refusing it again is the end asked for, approving it is not.
	for _, again := range []struct {
		approve bool
		same    bool
	}{{refuseAsk, true}, {approveAsk, false}} {
		end := decideAsk(t, owner, refusedID, again.approve)["error"].(map[string]any)["data"].(map[string]any)
		settled, _ := end["settled"].(map[string]any)
		if end["gate"] != "settled" || settled["outcome"] != "refused" || settled["same"] != again.same || settled["at"] == nil {
			t.Fatalf("a decision on a refused ask (approve %v): %v", again.approve, end)
		}
	}
}

func TestDeviceAskStateLimitsStartsAndExpires(t *testing.T) {
	t.Parallel()
	kept := protected.New(t.TempDir())
	if err := kept.Ensure(accountsrv.NS); err != nil {
		t.Fatal(err)
	}
	asks := newDeviceAsks(kept, func(string) {})
	now := time.Now()
	asks.now = func() time.Time { return now }
	first := &deviceAsk{person: "p1", connection: &rpc.Conn{}}
	if err := asks.start(first); err != nil {
		t.Fatal(err)
	}
	if err := asks.start(&deviceAsk{person: first.person, connection: &rpc.Conn{}}); err == nil {
		t.Fatal("a second ask started for the same person")
	}
	asks.disconnect(first)
	for count := 1; count < deviceAskLimit; count++ {
		ask := &deviceAsk{person: first.person, connection: &rpc.Conn{}}
		if err := asks.start(ask); err != nil {
			t.Fatal(err)
		}
		asks.disconnect(ask)
	}
	last := &deviceAsk{person: first.person, connection: &rpc.Conn{}}
	asks = newDeviceAsks(kept, func(string) {})
	asks.now = func() time.Time { return now }
	if err := asks.start(last); err == nil {
		t.Fatal("allowed a sixth start in ten minutes")
	}
	now = now.Add(deviceAskTTL)
	if err := asks.start(last); err != nil {
		t.Fatal(err)
	}
	last.code, last.state = "123456", askStateWaiting
	now = now.Add(deviceAskTTL)
	if _, err := asks.claim(last.person, last.id, approveAsk, "", ""); err == nil || last.result["state"] != "expired" {
		t.Fatalf("expired approval: %v, %v", last.result, err)
	}
	asks.disconnect(last)
}

func TestDeviceAskPublishesExpiryWithoutADecision(t *testing.T) {
	t.Parallel()
	kept := protected.New(t.TempDir())
	if err := kept.Ensure(accountsrv.NS); err != nil {
		t.Fatal(err)
	}
	changed := make(chan string, 1)
	asks := newDeviceAsks(kept, func(person string) { changed <- person })
	ask := &deviceAsk{person: "p1", connection: &rpc.Conn{}}
	if err := asks.start(ask); err != nil {
		t.Fatal(err)
	}
	asks.mu.Lock()
	ask.code, ask.state = "123456", askStateWaiting
	ask.expires = time.Now().Add(time.Millisecond)
	ask.timer.Reset(time.Millisecond)
	asks.mu.Unlock()
	select {
	case person := <-changed:
		if person != ask.person {
			t.Fatalf("expiry event routed to %q", person)
		}
	case <-time.After(hangWait):
		t.Fatal("no expiry event before a snapshot or a decision")
	}
	rows := asks.rows(ask.person)
	if len(rows) != 1 || rows[0].State != "ended" || !rows[0].At.Equal(ask.expires) || rows[0].Code != "" {
		t.Fatalf("expiry snapshot: %v", rows)
	}
}

func TestDeviceAskHistoryBounds(t *testing.T) {
	t.Parallel()
	kept := protected.New(t.TempDir())
	if err := kept.Ensure(accountsrv.NS); err != nil {
		t.Fatal(err)
	}
	asks := newDeviceAsks(kept, func(string) {})
	now := time.Now()
	asks.now = func() time.Time { return now }
	var settled []string
	for range 6 {
		ask := &deviceAsk{person: "p1", connection: &rpc.Conn{}}
		if err := asks.start(ask); err != nil {
			t.Fatal(err)
		}
		ask.code, ask.state = "123456", askStateWaiting
		asks.disconnect(ask)
		settled = append(settled, ask.id)
		now = now.Add(time.Hour)
	}
	open := &deviceAsk{person: "p1", connection: &rpc.Conn{}}
	if err := asks.start(open); err != nil {
		t.Fatal(err)
	}
	open.code, open.state = "123456", askStateWaiting
	rows := asks.rows("p1")
	if len(rows) != 6 || rows[0].ID != open.id || rows[0].State != "waiting" {
		t.Fatalf("wrong snapshot with a waiting ask: %v", rows)
	}
	for index, row := range rows[1:] {
		if row.ID != settled[len(settled)-1-index] {
			t.Fatalf("history not newest first: %v", rows)
		}
	}
	// The oldest retained request settled exactly 24 hours ago.
	now = now.Add(24*time.Hour - 5*time.Hour)
	rows = asks.rows("p1")
	if len(rows) != 5 || rows[0].ID != open.id || rows[len(rows)-1].ID != settled[2] {
		t.Fatalf("24 hour retention: %v", rows)
	}
}

// A new Mac's request names only the apps that can answer it: the member's Mac that is running and their phone, not a Mac that is off.
func TestDeviceAskNamesOnlyApproversThatCanAnswer(t *testing.T) {
	t.Parallel()
	daemon, server := startSignedIn(t)
	owner := askOwner(t, daemon)
	invite, err := hlclient.ReadInvite(inviteLink(t, daemon, owner))
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := hlclient.JoinInvite(t.TempDir(), invite, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"},
		hlclient.Joining{Name: "Mina", DeviceName: "Mina's phone", Kind: "ios"}); err != nil {
		t.Fatal(err)
	}

	for _, mac := range []struct{ name, node string }{{"Mina's old Mac", "n-old"}, {"Mina's Mac", "n-live"}} {
		token, _, _, err := daemon.dev.JoinAs("p2", devices.Redeeming{Name: mac.name, Kind: "mac", Node: mac.node})
		if err != nil {
			t.Fatal(err)
		}
		if mac.node == "n-live" {
			_ = helloAs(t, daemon, token) // stays connected until the daemon closes
		}
	}
	app := newAskApplicant(t, daemon, server, "p2")
	var nonce [32]byte
	_, _ = rand.Read(nonce[:])
	started := startDeviceAsk(t, app.dial(t), "new laptop", "new-member-node", nonce)
	var names []string
	for _, approver := range started["approvers"].([]any) {
		names = append(names, approver.(map[string]any)["name"].(string))
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"Mina's Mac", "Mina's phone"}) {
		t.Fatalf("approvers named: %v", names)
	}
}
