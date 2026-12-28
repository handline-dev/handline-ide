package push

import (
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/devices"
)

var b64 = base64.RawURLEncoding

// rig is a sender on a fake account server with the phones of keys.
type rig struct {
	*Sender
	srv    *accounttest.Server
	store  db.DeviceStore
	keys   map[string]*ecdh.PrivateKey // by device id
	logged []string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{srv: accounttest.Start(), store: db.DeviceStore{DB: storetest.Open(t)}, keys: map[string]*ecdh.PrivateKey{}}
	t.Cleanup(r.srv.Close)
	g, err := accountsrv.New(r.srv.URL).FinishSignIn("code", "verifier", "desktop", "", "")
	if err != nil {
		t.Fatal(err)
	}
	r.Sender = New(r.store, func() (accountsrv.Kept, bool) {
		return accountsrv.Kept{Server: r.srv.URL, Key: g.Device.Key, Owner: true}, true
	})
	r.Log = func(format string, args ...any) { r.logged = append(r.logged, fmt.Sprintf(format, args...)) }
	return r
}

// phone pairs a phone of person with a key of its own and its push token "token-<id>".
func (r *rig) phone(t *testing.T, id, person string) {
	t.Helper()
	key, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	r.keys[id] = key
	d := devices.Device{ID: id, Name: "phone " + id, Person: person, EncPub: b64.EncodeToString(key.PublicKey().Bytes())}
	if _, err := r.store.AddReplacing(d, "hash-"+id, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := r.store.SetPush(id, devices.Push{Platform: APNs, Token: "token-" + id, Sandbox: true}); err != nil {
		t.Fatal(err)
	}
}

// open is what phone a reads in a push, as CryptoKit would: the encapsulated key, then the ciphertext.
func (r *rig) open(t *testing.T, info string, push map[string]any) (map[string]any, error) {
	t.Helper()
	sealed, err := b64.DecodeString(push["sealed"].(string))
	if err != nil {
		t.Fatal(err)
	}
	key, err := hpke.NewDHKEMPrivateKey(r.keys["a"])
	if err != nil {
		t.Fatal(err)
	}
	to, err := hpke.NewRecipient(sealed[:32], key, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), []byte(info))
	if err != nil {
		t.Fatal(err)
	}
	text, err := to.Open(nil, sealed[32:])
	if err != nil {
		return nil, err
	}
	var out map[string]any
	return out, json.Unmarshal(text, &out)
}

func (r *rig) notify(t *testing.T, n Note) []map[string]any {
	t.Helper()
	if err := r.Notify(t.Context().Done(), n); err != nil {
		t.Fatal(err)
	}
	return r.srv.Pushes()
}

var open = Note{Title: "Decide · harbor", Body: "bob: Ship the build?", Data: map[string]string{"kind": "task", "id": "7", "ask": "decide"}, ID: "task:7", Badge: 3}

// What leaves for the account server names nothing of the notice: the address, the icon's number, an opaque id and the sealed rest, which
// the phone's own key opens, and only with the token hash the account server does not have. A later notice of the same id has the same
// opaque id, and its withdrawal names it.
func TestANoticeIsSealedForThePhoneAlone(t *testing.T) {
	r := newRig(t)
	r.phone(t, "a", "")
	got := r.notify(t, open)
	if len(got) != 1 {
		t.Fatalf("%v %q", got, r.logged)
	}
	p := got[0]
	raw, _ := json.Marshal(p)
	for _, word := range []string{"Decide", "harbor", "bob", "Ship", "task", "hash-a"} {
		if strings.Contains(string(raw), word) {
			t.Errorf("%q is in the clear: %s", word, raw)
		}
	}
	collapse, _ := p["collapse"].(string)
	if p["token"] != "token-a" || p["sandbox"] != true || p["badge"] != 3.0 || p["silent"] != false || len(collapse) != 43 {
		t.Fatalf("%s", raw)
	}
	in, err := r.open(t, "handline notice v1 hash-a", p)
	if want := (map[string]any{"title": "Decide · harbor", "body": "bob: Ship the build?", "kind": "task", "id": "7", "ask": "decide"}); err != nil || !reflect.DeepEqual(in, want) {
		t.Fatalf("%v %v", in, err)
	}
	if _, err := r.open(t, "handline notice v1 ", p); err == nil {
		t.Fatal("it opens without the token's hash")
	}

	quiet := open
	quiet.Quiet = true
	p = r.notify(t, quiet)[0]
	if in, err := r.open(t, "handline notice v1 hash-a", p); err != nil || in["quiet"] != true || p["collapse"] != collapse {
		t.Fatalf("%v %v %v", in, err, p)
	}
	p = r.notify(t, Note{Badge: 0, Silent: true, Withdraw: "task:7"})[0]
	if in, err := r.open(t, "handline notice v1 hash-a", p); err != nil || !reflect.DeepEqual(in, map[string]any{"withdraw": collapse}) ||
		p["silent"] != true || p["badge"] != 0.0 || p["collapse"] != nil {
		t.Fatalf("%v %v %v", in, err, p)
	}
	p = r.notify(t, Note{Badge: 2, Silent: true})[0]
	if want := (map[string]any{"token": "token-a", "sandbox": true, "badge": 2.0, "silent": true}); !reflect.DeepEqual(p, want) {
		t.Fatalf("a badge alone: %v", p)
	}
}

// Each phone's switches are its own: with what waits off it still gets the icon's number and a withdrawal, and with chat replies off no
// reply. A reply carries no number.
func TestEachPhoneGetsWhatItsSwitchesSay(t *testing.T) {
	r := newRig(t)
	reply := Note{Title: "bob", Body: "Done.", Data: map[string]string{"kind": "chat", "id": "a7"}, ID: "chat:a7", Reply: true}
	for id, on := range map[string]devices.Notices{"both": {Level: devices.LevelNeedsMe, Replies: true}, "replies": {Level: devices.LevelNothing, Replies: true},
		"waiting": {Level: devices.LevelNeedsMe}} {
		r.phone(t, id, "")
		if ok, err := r.store.SetNotices(id, on); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	got := func(n Note) map[string]string {
		out := map[string]string{}
		for _, p := range r.notify(t, n) {
			what := map[any]string{true: "silent", false: "shown"}[p["silent"]]
			if b, has := p["badge"]; has {
				what += fmt.Sprint(" ", b)
			}
			out[strings.TrimPrefix(p["token"].(string), "token-")] = what
		}
		return out
	}
	for name, c := range map[string]struct {
		n    Note
		want map[string]string
	}{
		"waits":    {open, map[string]string{"both": "shown 3", "waiting": "shown 3", "replies": "silent 3"}},
		"answered": {Note{Badge: 2, Silent: true, Withdraw: "task:7"}, map[string]string{"both": "silent 2", "waiting": "silent 2", "replies": "silent 2"}},
		"reply":    {reply, map[string]string{"both": "shown", "replies": "shown"}},
		"read":     {Note{Silent: true, Reply: true, Withdraw: "chat:a7"}, map[string]string{"both": "silent", "waiting": "silent", "replies": "silent"}},
	} {
		if g := got(c.n); !reflect.DeepEqual(g, c.want) {
			t.Errorf("%s: %v, want %v", name, g, c.want)
		}
	}
}

func TestDeviceAskNoticePreservesBadgeAndWithdrawsOnlyFromRecipients(t *testing.T) {
	r := newRig(t)
	if _, err := r.store.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	r.phone(t, "a", "")
	r.phone(t, "waiting-off", "")
	r.phone(t, "ineligible", "")
	r.phone(t, "other-person", "p2")
	if ok, err := r.store.SetNotices("waiting-off", devices.Notices{Level: devices.LevelNothing}); !ok || err != nil {
		t.Fatal(ok, err)
	}
	delivery := NewDelivery([]string{"a", "waiting-off", "other-person"})
	shown := Note{
		Title: "Is this your new Mac?", Body: "Work Mac, signed in as user@example.com",
		ID: "device_ask:sample", Data: map[string]string{"kind": "device_ask", "id": "sample"},
		Person: "p1", KeepBadge: true, Delivery: delivery,
	}
	got := r.notify(t, shown)
	if len(got) != 1 || got[0]["token"] != "token-a" || got[0]["silent"] != false {
		t.Fatalf("shown: %v", got)
	}
	if _, present := got[0]["badge"]; present {
		t.Fatal("shown notice included a badge")
	}
	want := map[string]any{"title": shown.Title, "body": shown.Body, "kind": "device_ask", "id": "sample"}
	if content, err := r.open(t, sealInfo+"hash-a", got[0]); err != nil || !reflect.DeepEqual(content, want) {
		t.Fatalf("opened: %v, error: %v", content, err)
	}
	if ok, err := r.store.SetNotices("a", devices.Notices{Level: devices.LevelNothing}); !ok || err != nil {
		t.Fatal(ok, err)
	}
	withdraw := r.notify(t, Note{Withdraw: shown.ID, Person: shown.Person, Silent: true, KeepBadge: true, Delivery: delivery})
	if len(withdraw) != 1 || withdraw[0]["token"] != "token-a" || withdraw[0]["silent"] != true {
		t.Fatalf("withdraw: %v", withdraw)
	}
	if _, present := withdraw[0]["badge"]; present {
		t.Fatal("withdraw included a badge")
	}
	if content, err := r.open(t, sealInfo+"hash-a", withdraw[0]); err != nil || !reflect.DeepEqual(content, map[string]any{"withdraw": got[0]["collapse"]}) {
		t.Fatalf("opened withdrawal: %v, error: %v", content, err)
	}
}

// A token Apple calls dead is dropped; another refusal is logged with no token in it and keeps the token, and the other phones are
// still sent to. A phone that gave no key, or a bad one, is sent nothing.
func TestADeadTokenIsDroppedAndTheRestAreSent(t *testing.T) {
	r := newRig(t)
	for _, id := range []string{"a", "b", "c", "d", "e"} {
		r.phone(t, id, "")
	}
	for id, key := range map[string]string{"d": "", "e": "not a key"} {
		if err := r.store.SetEncPub(id, key); err != nil {
			t.Fatal(err)
		}
	}
	refuse := func(p map[string]any) (int, string) {
		switch p["token"] {
		case "token-a":
			return 410, "gone"
		case "token-b":
			return 502, "push_failed"
		}
		return 0, ""
	}
	r.srv.RefusePush.Store(&refuse)
	if got := r.notify(t, open); len(got) != 3 {
		t.Fatalf("%v", got)
	}
	left := map[string]bool{}
	ds, err := r.store.List()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		left[d.ID] = d.Push != nil
	}
	if want := (map[string]bool{"a": false, "b": true, "c": true, "d": true, "e": true}); !reflect.DeepEqual(left, want) {
		t.Fatalf("%v", left)
	}
	said := strings.Join(r.logged, "\n")
	if len(r.logged) != 3 || !strings.Contains(said, "phone a's token is no longer valid") || !strings.Contains(said, "push_failed") || strings.Contains(said, "token-") {
		t.Errorf("logged: %q", r.logged)
	}
}

// A master that is not signed in as an owner machine sends nothing, and says so.
func TestASignedOutMasterSendsNothing(t *testing.T) {
	r := newRig(t)
	r.phone(t, "a", "")
	if got := r.Platforms(); !reflect.DeepEqual(got, []string{"apns"}) {
		t.Fatalf("%v", got)
	}
	r.account = func() (accountsrv.Kept, bool) { return accountsrv.Kept{}, false }
	if got := r.notify(t, open); len(got) != 0 || len(r.logged) != 0 || len(r.Platforms()) != 0 {
		t.Fatalf("%v %v", got, r.logged)
	}
}

// Run sends the notes in the order they were put, each to its person's phones only: Kim's turn to her phone, the owner's to theirs.
func TestRunSendsInOrderToEachNotesPerson(t *testing.T) {
	r := newRig(t)
	if _, err := r.store.DB.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	r.phone(t, "mine", "")
	r.phone(t, "kims", "p2")
	stop, done := make(chan struct{}), make(chan struct{})
	for i, person := range []string{"p2", "p1", "p2"} {
		n := open
		n.Person, n.Badge = person, i
		r.Put(n)
	}
	go func() { r.Run(stop); close(done) }()
	var got []string
	for until := time.Now().Add(10 * time.Second); len(got) < 3 && time.Now().Before(until); time.Sleep(5 * time.Millisecond) {
		for _, p := range r.srv.Pushes() {
			got = append(got, fmt.Sprint(p["token"], p["badge"]))
		}
	}
	close(stop)
	<-done
	if want := []string{"token-kims0", "token-mine1", "token-kims2"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}

// A note the account server does not answer is tried again until it does, and only then is it sent; one stopped before that is not.
func TestANoteWaitsForTheAccountServer(t *testing.T) {
	r := newRig(t)
	r.phone(t, "a", "")
	r.retry = time.Millisecond
	asked, sent := 0, 0
	up := r.account
	r.account = func() (accountsrv.Kept, bool) {
		k, ok := up()
		k.Server = "http://127.0.0.1:1" // nothing listens there
		return k, ok
	}
	n := open
	n.Sent = func() error { sent++; return nil }
	stop := make(chan struct{})
	r.Log = func(string, ...any) {
		if asked++; asked == 1 {
			close(stop)
		}
	}
	if err := r.Notify(stop, n); err != nil || sent != 0 || asked != 1 {
		t.Fatal(err, sent, asked)
	}
	r.account = up
	busy := 0
	refuse := func(map[string]any) (int, string) {
		if busy++; busy < 3 {
			return 429, "rate_limited"
		}
		return 0, ""
	}
	r.srv.RefusePush.Store(&refuse)
	if got := r.notify(t, n); len(got) != 3 || sent != 1 {
		t.Fatalf("%d tries, sent %d", len(got), sent)
	}
}

// A phone gets a shown notice only when its level lets the kind through and its schedule does not hold it; else the icon's number
// follows alone. A batch goes as it is, and a number of 0 takes the batch notice down with the notice it withdraws.
func TestAPhoneHoldsAndFiltersByItsSchedule(t *testing.T) {
	r := newRig(t)
	noon := time.Date(2026, 12, 26, 12, 20, 0, 0, time.UTC).Unix()
	for id, on := range map[string]devices.Notices{
		"needs":   {Level: devices.LevelNeedsMe, TZ: "UTC"},
		"custom":  {Level: devices.LevelCustom, Kinds: []string{"done"}, TZ: "UTC"},
		"hourly":  {Level: devices.LevelEverything, Every: 60, TZ: "UTC"},
		"quiet":   {Level: devices.LevelEverything, TZ: "UTC", QuietHours: devices.QuietHours{On: true, From: "12:00", To: "13:00"}},
		"nothing": {Level: devices.LevelNothing},
	} {
		r.phone(t, id, "")
		if ok, err := r.store.SetNotices(id, on); !ok || err != nil {
			t.Fatal(ok, err)
		}
	}
	got := func(n Note) map[string]string {
		out := map[string]string{}
		for _, p := range r.notify(t, n) {
			what := "silent"
			if p["silent"] == false {
				what = "shown"
			}
			id := strings.TrimPrefix(p["token"].(string), "token-")
			out[id] = strings.TrimSpace(out[id] + " " + what)
		}
		return out
	}
	decide := open
	decide.At = noon
	done := open
	done.Data = map[string]string{"kind": "task", "id": "7", "ask": "done"}
	done.At = noon
	want := map[string]map[string]string{
		"decide": {"needs": "shown", "custom": "silent", "hourly": "silent", "quiet": "silent", "nothing": "silent"},
		"done":   {"needs": "silent", "custom": "shown", "hourly": "silent", "quiet": "silent", "nothing": "silent"},
	}
	for name, n := range map[string]Note{"decide": decide, "done": done} {
		if g := got(n); !reflect.DeepEqual(g, want[name]) {
			t.Errorf("%s: %v, want %v", name, g, want[name])
		}
	}
	batch := Note{Title: "2 waiting", Body: "2 Decide", ID: devices.BatchID, Data: map[string]string{"kind": "requests"}, Batch: true, Badge: 2,
		Delivery: NewDelivery([]string{"hourly"}), At: noon}
	if g := got(batch); !reflect.DeepEqual(g, map[string]string{"hourly": "shown"}) {
		t.Errorf("a batch goes to its phone: %v", g)
	}
	// nothing waits any more: the batch notice is withdrawn from every phone that may have it, after the number
	count := map[string]int{}
	var withBadge int
	for _, p := range r.notify(t, Note{Badge: 0, Silent: true, Withdraw: "task:7"}) {
		count[p["token"].(string)]++
		if p["badge"] != nil {
			withBadge++
		}
	}
	if want := map[string]int{"token-needs": 2, "token-custom": 2, "token-hourly": 2, "token-quiet": 2, "token-nothing": 1}; !reflect.DeepEqual(count, want) || withBadge != 5 {
		t.Fatalf("%v with a number %d", count, withBadge)
	}
}

// A batch that reached no phone is not marked as told, so what it held goes out again; one that was pushed is.
func TestABatchIsToldOnlyOnceItWasPushed(t *testing.T) {
	r := newRig(t)
	r.phone(t, "a", "")
	signedIn := r.account
	calls := 0
	batch := Note{Title: "1 waiting", Body: "1 Decide", ID: devices.BatchID, Batch: true, Delivery: NewDelivery([]string{"a"}), Sent: func() error { calls++; return nil }}
	r.account = func() (accountsrv.Kept, bool) { return accountsrv.Kept{}, false }
	r.notify(t, batch)
	if calls != 0 {
		t.Fatal("told while signed out")
	}
	r.account = signedIn
	r.notify(t, batch)
	if calls != 1 {
		t.Fatalf("told %d times", calls)
	}
}

// A phone that gave a hybrid key (X-Wing) has its notices sealed for it, and a phone that gave none still has the X25519 seal.
func TestAPhoneWithAHybridKeyGetsTheHybridSeal(t *testing.T) {
	kem := hpke.MLKEM768X25519()
	priv, err := kem.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	d := devices.Device{TokenHash: "hash", EncPub: b64.EncodeToString(make([]byte, 32)),
		Push: &devices.Push{Platform: APNs, Token: "t", SealPub: b64.EncodeToString(priv.PublicKey().Bytes())}}
	sealed, err := seal([]byte("hello"), d)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := b64.DecodeString(sealed)
	if got, err := hpke.Open(priv, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), []byte(sealInfo+"hash"), raw); err != nil || string(got) != "hello" {
		t.Fatalf("opened %q, %v", got, err)
	}
	if _, err := hpke.Open(priv, hpke.HKDFSHA256(), hpke.ChaCha20Poly1305(), []byte(sealInfo+"other"), raw); err == nil {
		t.Fatal("opened with another token hash")
	}
	d.Push.SealPub = "not a key"
	if _, err := seal([]byte("x"), d); err == nil {
		t.Fatal("sealed for a bad hybrid key")
	}
}

// The hybrid key a phone gave goes with its push token; a later call without one selects the X25519 seal.
func TestTheHybridKeyIsReplacedByEachPushTokenCall(t *testing.T) {
	r := newRig(t)
	r.phone(t, "a", "")
	if _, err := r.store.SetPush("a", devices.Push{Platform: APNs, Token: "token-a", SealPub: "key"}); err != nil {
		t.Fatal(err)
	}
	if d, _, _ := r.store.ByTokenHash("hash-a"); d.Push == nil || d.Push.SealPub != "key" {
		t.Fatalf("device %+v", d.Push)
	}
	if _, err := r.store.SetPush("a", devices.Push{Platform: APNs, Token: "token-a"}); err != nil { // the same token again, no key
		t.Fatal(err)
	}
	if d, _, _ := r.store.ByTokenHash("hash-a"); d.Push == nil || d.Push.SealPub != "" {
		t.Fatalf("the key outlived a call without one: %+v", d.Push)
	}
	if err := r.store.DropPush("a", "token-a"); err != nil {
		t.Fatal(err)
	}
	if d, _, _ := r.store.ByTokenHash("hash-a"); d.Push != nil {
		t.Fatalf("device %+v", d.Push)
	}
}

// BenchmarkSeal is what sealing one notice costs, for a phone with a hybrid key and for one with only its X25519 key.
func BenchmarkSeal(b *testing.B) {
	priv, _ := hpke.MLKEM768X25519().GenerateKey()
	x, _ := ecdh.X25519().GenerateKey(rand.Reader)
	old := devices.Device{TokenHash: "h", EncPub: b64.EncodeToString(x.PublicKey().Bytes())}
	hybrid := old
	hybrid.Push = &devices.Push{SealPub: b64.EncodeToString(priv.PublicKey().Bytes())}
	for name, d := range map[string]devices.Device{"x25519": old, "hybrid": hybrid} {
		b.Run(name, func(b *testing.B) {
			for b.Loop() {
				if _, err := seal([]byte("a notice"), d); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
