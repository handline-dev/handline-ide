package daemon

import (
	"crypto/hpke"
	"encoding/base64"
	"reflect"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/devices"
)

// A master says it sends notices only while it is signed in, and then an agent's unread chat message reaches the owner's phone through
// the account server, sealed.
func TestASignedInMasterSendsAPhoneItsNotices(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t, func(c *Config) { c.Watch = true })
	if got := d.dev.PushPlatforms(); len(got) != 0 {
		t.Fatalf("signed out: %v", got)
	}
	_, pub := joinedDevice(t, d)
	if got := d.dev.PushPlatforms(); !reflect.DeepEqual(got, []string{"apns"}) {
		t.Fatalf("signed in: %v", got)
	}
	code, _, _, _, _ := d.dev.PairOn(time.Minute, "", "")
	_, phone, _, _, err := d.dev.RedeemReplacing(devices.Redeeming{Code: code, Name: "phone", Kind: "ios", EncPub: pub})
	if err != nil {
		t.Fatal(err)
	}
	sealKey, err := hpke.MLKEM768X25519().GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.dev.SetPush(phone.ID, devices.Push{Platform: "apns", Token: "beef", SealPub: base64.RawURLEncoding.EncodeToString(sealKey.PublicKey().Bytes())}); err != nil {
		t.Fatal(err)
	}
	for _, q := range []sqltext.SQL{
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(70, 'harbor', '/w', 1)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(70, 70, 'bob', '" + actor.OwnerKey + "', 1)",
		"INSERT INTO board_requests(ts, requester, target, body, state, edge_ok, kind) VALUES(strftime('%s','now') - 60, 'a70', '" + actor.OwnerKey + "', 'hello', 'queued', 1, 'say')",
	} {
		if _, err := d.db.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		for _, p := range as.Pushes() {
			if p["token"] != "beef" {
				t.Fatalf("%v", p)
			}
			if p["silent"] == false && p["sealed"] != "" {
				return
			}
		}
	}
	t.Fatal("the phone was told nothing")
}
