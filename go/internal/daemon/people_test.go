package daemon

import (
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

func rpcAs(c *wsClient, method, params string) map[string]any {
	return c.ask(`{"jsonrpc":"2.0","id":9,"method":"` + method + `","params":` + params + `}`)
}

// member is a person put straight on the board, named name, with a code that pairs a device of theirs: for a test that needs a member
// and not the invite, which needs the account server and the relay.
func member(t *testing.T, d *Daemon, name string) (key, code string) {
	t.Helper()
	res, err := d.db.Exec("INSERT INTO people(display_name, handle, role, created_at) VALUES(?, ?, 'member', 0)", name, strings.ToLower(name))
	if err != nil {
		t.Fatal(err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		t.Fatal(err)
	}
	key = actor.Key(actor.Person, id)
	code, _, _ = d.dev.PairAt(time.Minute, devices.Door{}, key)
	return key, code
}

// Kim, a member, pairs her first device; it acts as a member: it sees only Kim's devices, pairs and lends a machine of Kim's
// own, sends back a Ready task as anyone on the board may, and is refused what is the owner's. A role change closes her connections,
// the founder stays an owner, and removing Kim closes her connections, ends her token, takes her machine out of the cluster, ends any
// code made for her, and keeps her in people.list as removed.
func TestAMemberWorksLendsAndIsRemoved(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	code, _ := pairCode(d.dev)
	ownerDev := joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)
	owner := helloAs(t, d, ownerDev["token"].(string))

	kimKey, code := member(t, d, "Kim")
	kimDev := joinAs(t, d, code, "kim-phone", "ios", "")["result"].(map[string]any)
	kim := helloAs(t, d, kimDev["token"].(string))

	list := rpcAs(kim, "devices.list", `{}`)["result"].(map[string]any)["devices"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["person"] != kimKey || list[0].(map[string]any)["role"] != "member" {
		t.Fatalf("Kim sees: %v", list)
	}
	if all := rpcAs(owner, "devices.list", `{}`)["result"].(map[string]any)["devices"].([]any); len(all) != 2 {
		t.Fatalf("the owner sees: %v", all)
	}
	for _, refused := range []struct{ method, params, gate string }{
		{"person.invite", `{"request_id":"inv-lee"}`, "role"},
		{"device.revoke", `{"device":"` + ownerDev["device"].(string) + `","request_id":"rv"}`, "person"},
		{"shell.open", `{"request_id":"sh"}`, "role"},
	} {
		if r := rpcAs(kim, refused.method, refused.params); gate(r) != refused.gate {
			t.Fatalf("%s as Kim: %v", refused.method, r)
		}
	}
	if r := rpcAs(kim, "task.redo", `{"task":1,"note":"again","request_id":"ok"}`); gate(r) == "role" {
		t.Fatalf("a member's Send back is refused by role: %v", r)
	}

	mine := rpcAs(kim, "device.pair", `{"request_id":"kim-pair"}`)["result"].(map[string]any)
	if r := joinAs(t, d, mine["code"].(string), "kim-box", "server", "n-kim"); r["result"] == nil {
		t.Fatalf("Kim's box joins: %v", r)
	}
	if r := limit(kim, "n-kim"); r["result"] == nil {
		t.Fatalf("Kim cannot set her own machine: %v", r)
	}
	if got := machines(t, owner); got["n-kim"] != kimKey {
		t.Fatalf("machines: %v", got)
	}

	if r := rpcAs(owner, "person.set_role", `{"person":"p1","role":"member","request_id":"demote"}`); gate(r) != "last_owner" {
		t.Fatalf("the founder was made a member: %v", r)
	}
	if r := rpcAs(owner, "person.set_role", `{"person":"`+kimKey+`","role":"owner","request_id":"promote"}`); r["result"] == nil || !kim.closed() {
		t.Fatalf("set_role %v: Kim's connection stayed open on her old role", r)
	}
	kim = helloAs(t, d, kimDev["token"].(string))
	if r := rpcAs(kim, "shell.open", `{"command":"true","block":"1:0","request_id":"sh2"}`); gate(r) != "state" {
		t.Fatalf("Kim made owner is still refused by role: %v", r)
	}
	rpcAs(owner, "person.set_role", `{"person":"`+kimKey+`","role":"member","request_id":"demote-kim"}`)
	kim = helloAs(t, d, kimDev["token"].(string))
	late, _, _ := d.dev.PairAt(time.Minute, devices.Door{}, kimKey)
	if r := rpcAs(kim, "account.add", `{"account":"kims","request_id":"kims"}`); r["result"] == nil {
		t.Fatalf("Kim adds an account: %v", r)
	}
	gh, err := github.Pending(d.cfg.Home, kimKey) // Kim's GitHub connected on the master
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gh, "hosts.yml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := github.Keep(d.cfg.Home, kimKey, gh, github.Who{ID: 42, Login: "kim-gh"}); err != nil {
		t.Fatal(err)
	}
	if r := rpcAs(owner, "person.remove", `{"person":"`+kimKey+`","request_id":"rm-kim"}`); r["result"] == nil {
		t.Fatalf("remove: %v", r)
	}
	for i := 0; ; i++ {
		if _, ok := github.Connected(d.cfg.Home, kimKey); !ok {
			break
		}
		if i == 500 {
			t.Fatal("Kim's GitHub stayed connected after Kim was removed")
		}
		time.Sleep(10 * time.Millisecond)
	}
	for i := 0; ; i++ { // logged out in the background
		left, err := team.AccountsOf(d.db, kimKey)
		if err == nil && len(left) == 0 {
			break
		}
		if i == 500 {
			t.Fatalf("Kim's accounts are still on the board: %v (%v)", left, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if !kim.closed() {
		t.Fatal("Kim's connection stayed open")
	}
	again := dialNet(t, d)
	if r := again.ask(`{"jsonrpc":"2.0","id":"h","method":"hello","params":{"client":"t","protocol":1,"token":"` + kimDev["token"].(string) + `"}}`); r["result"] != nil {
		t.Fatalf("Kim's token still logs in: %v", r)
	}
	if got := machines(t, owner); got["n-kim"] != "" {
		t.Fatalf("Kim's machine is still in the cluster: %v", got)
	}
	people := rpcAs(owner, "people.list", `{}`)["result"].(map[string]any)["people"].([]any)
	if len(people) != 2 || people[1].(map[string]any)["removed"] != true || people[1].(map[string]any)["display_name"] != "Kim" {
		t.Fatalf("people: %v", people)
	}
	if r := rpcAs(owner, "person.remove", `{"person":"p1","request_id":"rm-me"}`); gate(r) != "last_owner" {
		t.Fatalf("the founder was removed: %v", r)
	}
	if r := joinAs(t, d, late, "kim-tablet", "ios", ""); gate(r) != "pairing_code" {
		t.Fatalf("a code made for Kim paired after she was removed: %v", r)
	}
}

// An invite needs the inviting person's own name first, and a master signed in at the account server.
func TestAnInviteAsksTheInvitersNameAndASignIn(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	if r := rpcAs(owner, "person.invite", `{"request_id":"inv"}`); gate(r) != "own_name" {
		t.Fatalf("an invite before the owner named themself: %v", r)
	}
	if r := rpcAs(owner, "person.rename", `{"name":" ","request_id":"blank"}`); r["error"] == nil {
		t.Fatalf("a blank name: %v", r)
	}
	if r := rpcAs(owner, "person.rename", `{"name":"Sam Lee","request_id":"me"}`)["result"].(map[string]any); r["handle"] != "sam-lee" {
		t.Fatalf("rename: %v", r)
	}
	if r := rpcAs(owner, "person.invite", `{"request_id":"inv2"}`); gate(r) != "signin" {
		t.Fatalf("an invite from a master not signed in: %v", r)
	}
}

// inviteLink is the link of an invite the owner makes, checked: it names the inviter, a retry is the same person with a new link, the
// person is listed with no name until they join, the owner reads the newest link from the list, and the link, which carries its
// ticket, is never kept in the database.
func inviteLink(t *testing.T, d *Daemon, owner *wsClient) string {
	t.Helper()
	rpcAs(owner, "person.rename", `{"name":"Sam Lee","request_id":"me"}`)
	inv := rpcAs(owner, "person.invite", `{"request_id":"inv"}`)["result"].(map[string]any)
	again := rpcAs(owner, "person.invite", `{"request_id":"inv"}`)["result"].(map[string]any)
	link, _ := inv["link"].(string)
	if inv["person"] != "p2" || again["person"] != "p2" || again["link"] == link || !strings.HasPrefix(link, JoinPage) ||
		!strings.Contains(link, "#") || !strings.Contains(link, "from=Sam+Lee") || !strings.Contains(link, "role=member") || inv["expires_at"] == nil ||
		!strings.Contains(link, "until="+untilOf(t, inv["expires_at"])) {
		t.Fatalf("invite %v, its retry %v", inv, again)
	}
	people := rpcAs(owner, "people.list", `{}`)["result"].(map[string]any)["people"].([]any)
	if p := people[1].(map[string]any); p["display_name"] != "" || p["invited_until"] == nil || p["invited_at"] == nil || p["invited_at"] == p["invited_until"] || p["handle"] != nil ||
		p["invite_link"] != again["link"] || p["join_state"] != "invited" {
		t.Fatalf("the invited person before they joined: %v", p)
	}
	var kept, links int
	if err := d.db.QueryRow("SELECT COUNT(*), COUNT(CASE WHEN reply LIKE '%join/%' THEN 1 END) FROM rpc_replies WHERE method = 'person.invite'").
		Scan(&kept, &links); err != nil || kept != 1 || links != 0 {
		t.Fatalf("the invite's reply kept %d times, %d with its link, which carries its ticket (%v)", kept, links, err)
	}
	return link
}

// A member sees a pending invite in the list without its link, which only an owner reads; removing the invited person drops it.
func TestOnlyAnOwnerReadsAPendingInviteLink(t *testing.T) {
	t.Parallel()
	d, _ := startSignedIn(t)
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	inviteLink(t, d, owner)
	_, code = member(t, d, "Kim")
	kim := helloAs(t, d, joinAs(t, d, code, "kim-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	people := rpcAs(kim, "people.list", `{}`)["result"].(map[string]any)["people"].([]any)
	if p := people[1].(map[string]any); p["invited_until"] == nil || p["invite_link"] != nil {
		t.Fatalf("the pending invite a member sees: %v", p)
	}
	if r := rpcAs(owner, "person.remove", `{"person":"p2","request_id":"rm"}`); r["result"] == nil || accountsrv.InviteLink(d.cfg.Home, "p2") != "" {
		t.Fatalf("remove %v left the invite link kept", r)
	}
	inv := rpcAs(owner, "person.invite", `{"role":"owner","request_id":"inv-owner"}`)["result"].(map[string]any)
	u, _ := url.Parse(inv["link"].(string))
	if q, err := url.ParseQuery(u.Fragment); err != nil || q.Get("role") != "owner" {
		t.Fatalf("an owner invite %v does not name its role", inv)
	}
}

// joinRefusals are the joins refused once Mina joined from home with in: the same device again, a machine signed in to a team of
// its own, and a device whose relay key is not the one the account server keeps.
func joinRefusals(t *testing.T, d *Daemon, home string, in hlclient.Invite) {
	t.Helper()
	if _, _, err := hlclient.JoinInvite(home, in, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"}, hlclient.Joining{Name: "x", DeviceName: "x", Kind: "ios"}); err == nil {
		t.Fatal("a device joined a second time")
	}
	if _, _, err := hlclient.JoinInvite(d.cfg.Home, in, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"}, hlclient.Joining{Name: "x", DeviceName: "x", Kind: "mac"}); err == nil ||
		!strings.Contains(err.Error(), "team of its own") {
		t.Fatalf("a machine signed in to its own team joined another: %v", err)
	}
	k, _ := accountsrv.Load(home)
	if _, _, err := d.invited(k.Device, "not-its-key"); err == nil {
		t.Fatal("a device that proved another key than the account server keeps joined as the invited person")
	}
}

// The owner invites a person by a link and names no one; the person signs in with it and joins over the relay with their name, which
// makes their handle; they rename themself and nobody else; removing them takes them out at the account server, ends their device,
// and gives the turn they held to the owner who removed them.
func TestAPersonJoinsByAnInviteLinkWithTheirNameAndIsRemoved(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t)
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	link := inviteLink(t, d, owner)
	if r := rpcAs(owner, "person.join", `{"name":"x","device_name":"x","request_id":"j"}`); gate(r) != "invite" {
		t.Fatalf("person.join outside the relay: %v", r)
	}
	home := t.TempDir()
	in, err := hlclient.ReadInvite(link)
	if err != nil || in.AccountServer != as.URL {
		t.Fatalf("read %+v: %v", in, err)
	}
	m, handle, err := hlclient.JoinInvite(home, in, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"}, hlclient.Joining{Name: "김민아", DeviceName: "mina-phone", Kind: "ios"})
	if err != nil || handle != "mina-k" { // no ASCII letter in the name: the sign-in's email, mina.k@
		t.Fatalf("join: %q %v", handle, err)
	}
	mina := helloAs(t, d, m.Token)
	joinRefusals(t, d, home, in)
	if list := rpcAs(mina, "devices.list", `{}`)["result"].(map[string]any)["devices"].([]any); len(list) != 1 ||
		list[0].(map[string]any)["person"] != "p2" || list[0].(map[string]any)["role"] != "member" {
		t.Fatalf("Mina's devices: %v", list)
	}
	people := rpcAs(owner, "people.list", `{}`)["result"].(map[string]any)["people"].([]any)
	if p := people[1].(map[string]any); p["display_name"] != "김민아" || p["handle"] != "mina-k" || p["invited_until"] != nil || p["invited_at"] != nil || p["invite_link"] != nil ||
		accountsrv.InviteLink(d.cfg.Home, "p2") != "" || p["join_state"] != "joined" || p["look"] == nil {
		t.Fatalf("Mina once joined: %v", p)
	}
	accounts(t, owner, map[string]string{"p1": "owner@example.com google", "p2": "mina.k@example.com github"})
	accounts(t, mina, map[string]string{"p2": "mina.k@example.com github"})
	if r := rpcAs(mina, "person.rename", `{"name":"Sam Lee","request_id":"rn"}`)["result"].(map[string]any); r["handle"] != "sam-lee-2" {
		t.Fatalf("a name whose handle is taken: %v", r)
	}
	if r := rpcAs(mina, "person.rename", `{"name":"Sam Lee","person":"p1","request_id":"rn-owner"}`)["result"].(map[string]any); r["handle"] != "sam-lee-2" {
		t.Fatalf("a rename names the caller only: %v", r)
	}
	removeMina(t, d, as, owner, mina)
	accounts(t, owner, map[string]string{"p1": "owner@example.com google"})
	if _, kept := accountsrv.PersonAccount(d.cfg.Home, "p2"); kept {
		t.Fatal("Mina's account is kept after she was removed")
	}
}

// accounts checks the Handline account each person row carries in c's people.list, as "email provider" by person key: only the rows
// in want carry one.
func accounts(t *testing.T, c *wsClient, want map[string]string) {
	t.Helper()
	got := map[string]string{}
	for _, p := range rpcAs(c, "people.list", `{}`)["result"].(map[string]any)["people"].([]any) {
		if a, ok := p.(map[string]any)["account"].(map[string]any); ok {
			got[p.(map[string]any)["key"].(string)] = a["email"].(string) + " " + a["provider"].(string)
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("the accounts people.list shows: %v, want %v", got, want)
	}
}

// Only an owner signs the main computer out; after it the owner's row carries no account, and a member never sees the owner's.
func TestOnlyAnOwnerSignsTheMainOut(t *testing.T) {
	t.Parallel()
	d, _ := startSignedIn(t)
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	_, code = member(t, d, "Kim")
	kim := helloAs(t, d, joinAs(t, d, code, "kim-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	accounts(t, owner, map[string]string{"p1": "owner@example.com google"})
	accounts(t, kim, map[string]string{})
	if r := rpcAs(kim, "signin.out", `{"request_id":"out-kim"}`); gate(r) != "role" {
		t.Fatalf("a member signed the main out: %v", r)
	}
	if r := rpcAs(owner, "signin.out", `{"request_id":"out"}`); r["result"] == nil {
		t.Fatalf("the owner's sign out: %v", r)
	}
	if _, signedIn := accountsrv.Load(d.cfg.Home); signedIn {
		t.Fatal("the main is still signed in")
	}
	accounts(t, owner, map[string]string{})
}

// A person who joined by an invite leaves by themself: their own device ends the membership at the account server, and person.leave
// marks them removed on the board, closes their connection and gives the turn they held to the first owner, who cannot leave.
func TestAPersonWhoJoinedByAnInviteLeaves(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t)
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	in, err := hlclient.ReadInvite(inviteLink(t, d, owner))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	m, _, err := hlclient.JoinInvite(home, in, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"}, hlclient.Joining{Name: "Mina", DeviceName: "mina-mac", Kind: "ios"})
	if err != nil {
		t.Fatal(err)
	}
	mina := helloAs(t, d, m.Token)
	tid, err := db.NewTask(d.db, "Mina's", "a9", "a8", 0, db.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec("INSERT INTO task_turns(task_id, pos, agent, pushed_by, since) VALUES(?, 0, 'p2', 'a9', 0)", tid); err != nil {
		t.Fatal(err)
	}
	if had, err := hlclient.LeaveMembership(home, time.Second); !had || err != nil || slices.ContainsFunc(as.Devices(), func(dv accounttest.Device) bool { return dv.Person == "p2" }) {
		t.Fatalf("the leave at the account server: %v %v %+v", had, err, as.Devices())
	}
	if had, err := hlclient.LeaveMembership(d.cfg.Home, time.Second); had || err != nil {
		t.Fatalf("an owner machine's home has no membership to end: %v %v", had, err)
	}
	// Her device is revoked with her, which ends this very connection before the answer.
	if err := mina.ws.WriteMessage(websocket.TextMessage, []byte(`{"jsonrpc":"2.0","id":9,"method":"person.leave","params":{"request_id":"lv"}}`)); err != nil || !mina.closed() {
		t.Fatalf("leave %v; Mina's connection closed %v", err, mina.closed())
	}
	var turn string
	if err := d.db.QueryRow("SELECT agent FROM task_turns WHERE task_id = ?", tid).Scan(&turn); err != nil || turn != "p1" {
		t.Fatalf("Mina's turn is on %q (%v)", turn, err)
	}
	if removed, err := team.Removed(d.db, 2); err != nil || !removed {
		t.Fatalf("Mina is not removed on the board: %v %v", removed, err)
	}
	if r := rpcAs(owner, "person.leave", `{"request_id":"lv-me"}`); gate(r) != "last_owner" {
		t.Fatalf("the first owner left: %v", r)
	}
}

// removeMina removes Mina while she holds the turn on an open task: her connection closes, the turn goes to the owner, and the account
// server no longer has her.
func removeMina(t *testing.T, d *Daemon, as *accounttest.Server, owner, mina *wsClient) {
	t.Helper()
	tid, err := db.NewTask(d.db, "Mina's", "a9", "a8", 0, db.DefaultPriority, "", 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec("INSERT INTO task_turns(task_id, pos, agent, pushed_by, since) VALUES(?, 0, 'p2', 'a9', 0)", tid); err != nil {
		t.Fatal(err)
	}
	if r := rpcAs(owner, "person.remove", `{"person":"p2","request_id":"rm"}`); r["result"] == nil || !mina.closed() {
		t.Fatalf("remove %v; Mina's connection closed %v", r, mina.closed())
	}
	var turn string
	if err := d.db.QueryRow("SELECT agent FROM task_turns WHERE task_id = ?", tid).Scan(&turn); err != nil || turn != "p1" {
		t.Fatalf("Mina's turn is on %q (%v)", turn, err)
	}
	waitTrue(t, "Mina is still a member at the account server", hangWait, func() bool {
		for _, dv := range as.Devices() {
			if dv.Person == "p2" {
				return false
			}
		}
		return true
	})
}

// The Join sheet signs in first, to fill the name from the account's email: a sign-in alone keeps the invited sign-in and joins nothing;
// asked again it answers the same email without spending the invite twice; the join that follows uses it.
func TestASignInAloneBeforeTheNameThenTheJoin(t *testing.T) {
	t.Parallel()
	d, as := startSignedIn(t)
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	in, err := hlclient.ReadInvite(inviteLink(t, d, owner))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	for range 2 { // the second answers the kept sign-in: the invite, spent by the first, would be refused
		if email, err := hlclient.SignInInvite(home, in, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"}, "ios"); err != nil || email != "mina.k@example.com" {
			t.Fatalf("sign-in alone: %q %v", email, err)
		}
	}
	people := rpcAs(owner, "people.list", `{}`)["result"].(map[string]any)["people"].([]any)
	if p := people[1].(map[string]any); p["display_name"] != "" || p["invited_until"] == nil {
		t.Fatalf("the invited person after a sign-in alone: %v", p)
	}
	first, handle, err := hlclient.JoinInvite(home, in, hlclient.SignIn{}, hlclient.Joining{Name: "김민아", Look: "hood/teal/navy/jacket", DeviceName: "mina-ipad", Kind: "ios"})
	if err != nil || handle != "mina-k" {
		t.Fatalf("the join after the sign-in: %q %v", handle, err)
	}
	if _, err := hlclient.SignInInvite(home, in, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"}, "ios"); err == nil || !strings.Contains(err.Error(), "joined") {
		t.Fatalf("a sign-in alone once joined: %v", err)
	}
	before, err := d.dev.Devices()
	if err != nil {
		t.Fatal(err)
	}
	peopleBefore := rpcAs(owner, "people.list", `{}`)["result"]
	mac := newAskApplicant(t, d, as, "p2")
	phone := newAskApplicant(t, d, as, "p2")
	macParams := map[string]any{"name": "Someone Else", "device_name": "mina-mac", "kind": "mac", "node": "mina-node", "request_id": "mac-join"}
	phoneParams := map[string]any{"device_name": "mina-phone", "kind": "ios", "request_id": "phone-join"}
	for _, reply := range []map[string]any{
		askCall(t, mac.dial(t), "person.join", macParams),
		askCall(t, phone.dial(t), "person.join", phoneParams),
	} {
		failure, ok := reply["error"].(map[string]any)
		if !ok || failure["code"] != float64(rpc.RefusedCode) || gate(reply) != "approval" ||
			errText(reply) != "This account already has a device here. Approve this one from it, or add it with a pairing code from it." {
			t.Fatalf("later device: %v", reply)
		}
	}
	if after, err := d.dev.Devices(); err != nil || !reflect.DeepEqual(after, before) {
		t.Fatalf("the refused joins changed the paired devices: %v", err)
	}
	if after := rpcAs(owner, "people.list", `{}`)["result"]; !reflect.DeepEqual(after, peopleBefore) {
		t.Fatalf("the refused joins changed People: %v", after)
	}
	for _, applicant := range []askApplicant{mac, phone} {
		if device, err := team.JoinedDevice(d.db, applicant.device.ID, "p2"); err != nil || device != "" {
			t.Fatalf("the refused registration was bound to %q: %v", device, err)
		}
	}
	if revoked, err := d.dev.Revoke(first.Device); err != nil || !revoked {
		t.Fatalf("remove the first device: %v %v", revoked, err)
	}
	for range 2 { // after the first device is gone, the Mac can join and retry with the same registration
		reply := askCall(t, mac.dial(t), "person.join", macParams)
		result, ok := reply["result"].(map[string]any)
		if !ok || result["accepted"] != true || result["handle"] != "mina-k" {
			t.Fatalf("join after revocation or retry: %v", reply)
		}
		paired, err := d.dev.Devices()
		if err != nil || len(paired) != len(before) || !slices.ContainsFunc(paired, func(device devices.Device) bool {
			return device.Person == "p2" && device.ID == result["device"]
		}) {
			t.Fatalf("expected one paired device for Mina after the Mac joined: %v", err)
		}
	}
	people = rpcAs(owner, "people.list", `{}`)["result"].(map[string]any)["people"].([]any)
	if p := people[1].(map[string]any); p["display_name"] != "김민아" || p["handle"] != "mina-k" ||
		!reflect.DeepEqual(p["look"], map[string]any{"head": "hood", "top": "teal", "bottom": "navy", "kind": "jacket"}) {
		t.Fatalf("Mina after replacing her first device: %v", p)
	}
}

func TestFirstDeviceJoinCanRetryAfterPairingCommits(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"ios", "mac"} {
		t.Run(kind, func(t *testing.T) {
			daemon, accountServer := startSignedIn(t)
			if _, err := daemon.startSignIn("browser-code", "verifier"); err != nil {
				t.Fatal(err)
			}
			code, _ := pairCode(daemon.dev)
			owner := helloAs(t, daemon, joinAs(t, daemon, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
			invite, err := hlclient.ReadInvite(inviteLink(t, daemon, owner))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := hlclient.SignInInvite(t.TempDir(), invite, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"}, kind); err != nil {
				t.Fatal(err)
			}
			applicant := newAskApplicant(t, daemon, accountServer, "p2")
			params := map[string]any{"name": "Mina", "device_name": "Mina's device", "kind": kind, "request_id": "first-join"}
			if kind == "mac" {
				params["node"] = "mina-node"
				params["machine"] = "mina-machine"
			}

			// No separate write can bind a registration after pairing. Stop the first join
			// before it names the person or delivers a token, with the pairing committed.
			if _, err := daemon.db.Exec(`
				CREATE TRIGGER no_late_registration BEFORE UPDATE OF account_device ON devices
					WHEN OLD.account_device IS NULL
					BEGIN SELECT RAISE(ABORT, 'registration must be inserted with the device'); END;
				CREATE TRIGGER interrupt_join BEFORE UPDATE OF display_name ON people
					WHEN OLD.id = 2
					BEGIN SELECT RAISE(ABORT, 'interrupted join'); END;`); err != nil {
				t.Fatal(err)
			}
			if reply := askCall(t, applicant.dial(t), "person.join", params); reply["error"] == nil {
				t.Fatalf("interrupted join returned a token: %v", reply)
			}
			first, err := team.JoinedDevice(daemon.db, applicant.device.ID, "p2")
			if err != nil || first == "" {
				t.Fatalf("pairing committed without a registration: %q %v", first, err)
			}
			if _, err := daemon.db.Exec("DROP TRIGGER interrupt_join"); err != nil {
				t.Fatal(err)
			}
			reply := askCall(t, applicant.dial(t), "person.join", params)
			result, ok := reply["result"].(map[string]any)
			if !ok || result["accepted"] != true || result["handle"] != "mina" {
				t.Fatalf("retry after pairing committed: %v", reply)
			}
			device := result["device"].(string)
			if (device == first) != (kind == "mac") {
				t.Fatalf("%s retry returned device %q after pairing %q", kind, device, first)
			}
			paired, err := daemon.dev.Devices()
			if err != nil || len(paired) != 2 {
				t.Fatalf("expected just the owner and the retried device: %v %v", paired, err)
			}
			helloAs(t, daemon, result["token"].(string))
			later := newAskApplicant(t, daemon, accountServer, "p2")
			if reply := askCall(t, later.dial(t), "person.join", params); gate(reply) != "approval" {
				t.Fatalf("later registration was not gated: %v", reply)
			}
		})
	}
}

// A registration whose device has said hello takes no new token: a caller on that device's relay session (a joined Mac passes local
// connections into its own) would otherwise replace the device and be answered its token.
func TestAJoinOnARegistrationInUseIsRefused(t *testing.T) {
	t.Parallel()
	for _, kind := range []string{"ios", "mac"} {
		t.Run(kind, func(t *testing.T) {
			daemon, accountServer := startSignedIn(t)
			if _, err := daemon.startSignIn("browser-code", "verifier"); err != nil {
				t.Fatal(err)
			}
			code, _ := pairCode(daemon.dev)
			owner := helloAs(t, daemon, joinAs(t, daemon, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
			invite, err := hlclient.ReadInvite(inviteLink(t, daemon, owner))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := hlclient.SignInInvite(t.TempDir(), invite, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"}, kind); err != nil {
				t.Fatal(err)
			}
			applicant := newAskApplicant(t, daemon, accountServer, "p2")
			params := map[string]any{"name": "Mina", "device_name": "Mina's device", "kind": kind, "request_id": "first-join"}
			if kind == "mac" {
				params["node"] = "mina-node"
				params["machine"] = "mina-machine"
			}
			joined, ok := askCall(t, applicant.dial(t), "person.join", params)["result"].(map[string]any)
			if !ok {
				t.Fatal("the first join was refused")
			}
			token := joined["token"].(string)
			helloAs(t, daemon, token)
			before, err := daemon.dev.Devices()
			if err != nil {
				t.Fatal(err)
			}
			params["request_id"] = "second-join"
			reply := askCall(t, applicant.dial(t), "person.join", params)
			if reply["result"] != nil || gate(reply) != "approval" ||
				errText(reply) != "This device has joined already. Add it again with a pairing code from a paired device, or remove it there and join again." {
				t.Fatalf("a join on a registration in use: %v", reply)
			}
			if after, err := daemon.dev.Devices(); err != nil || !reflect.DeepEqual(after, before) {
				t.Fatalf("the refused join changed the paired devices: %v", err)
			}
			helloAs(t, daemon, token) // the device keeps its token
		})
	}
}

// Kim picks her own look: the founder's device that follows people hears of it and reads it in people.list; a look that is none is
// refused with what a look is, a person param picks no one else's, and an empty look clears hers.
func TestAPersonPicksTheirOwnLook(t *testing.T) {
	t.Parallel()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth, cfg.Watch = fakeAuth{key: "k", agent: "a"}, true
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	kimKey, code := member(t, d, "Kim")
	kim := helloAs(t, d, joinAs(t, d, code, "kim-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	if r := owner.ask(`{"jsonrpc":"2.0","id":20,"method":"subscribe","params":{"topics":["people"]}}`); r["result"] == nil {
		t.Fatalf("subscribe: %v", r)
	}
	looks := func() map[string]any {
		out := map[string]any{}
		for _, p := range rpcAs(owner, "people.list", `{}`)["result"].(map[string]any)["people"].([]any) {
			out[p.(map[string]any)["key"].(string)] = p.(map[string]any)["look"]
		}
		return out
	}

	if r := rpcAs(kim, "person.set_look", `{"look":"hood/teal/navy/jacket","person":"p1","request_id":"l1"}`); r["result"] == nil {
		t.Fatalf("set_look: %v", r)
	}
	for end := time.Now().Add(hangWait); ; {
		m, ok := owner.next(time.Until(end))
		if !ok {
			t.Fatal("no people.changed after a look was picked")
		}
		if m["method"] == "event" && m["params"].(map[string]any)["type"] == "people.changed" {
			break
		}
	}
	want := map[string]any{"head": "hood", "top": "teal", "bottom": "navy", "kind": "jacket"}
	if got := looks(); !reflect.DeepEqual(got[kimKey], want) || got["p1"] != nil {
		t.Fatalf("Kim's look, and the founder's untouched: %v", got)
	}

	if r := rpcAs(kim, "person.set_look", `{"look":"hood/neon/navy","request_id":"l2"}`); !strings.Contains(errText(r), "This look can't be kept") {
		t.Fatalf("a look that is none: %v", r)
	}
	if r := rpcAs(kim, "person.set_look", `{"request_id":"l2b"}`); !strings.Contains(errText(r), "This look can't be kept") {
		t.Fatalf("no look: %v", r)
	}
	if got := looks(); !reflect.DeepEqual(got[kimKey], want) {
		t.Fatalf("a refused look kept: %v", got)
	}
	if r := rpcAs(kim, "person.set_look", `{"look":"","request_id":"l3"}`); r["result"] == nil {
		t.Fatalf("clear: %v", r)
	}
	if got := looks(); got[kimKey] != nil {
		t.Fatalf("a cleared look: %v", got)
	}
}

// untilOf is the unix seconds of the RFC 3339 time v.
func untilOf(t *testing.T, v any) string {
	t.Helper()
	s, _ := v.(string)
	at, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("expires_at %v: %v", v, err)
	}
	return strconv.FormatInt(at.Unix(), 10)
}

// A person is here while their device holds a connection, in "phone" while only phones are connected, in the office their app reports,
// and gone once it closes; each move is a people.changed.
func TestPeopleListSaysWhoIsHereAndWhere(t *testing.T) {
	t.Parallel()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"} // no Watch: its people.changed for Kim's new row could stand in for a missing one
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if _, err := d.db.Exec("INSERT INTO workspaces(id, name, folder, created_at) VALUES(5, 'shop', '', 0)"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-mac", "desktop", "")["result"].(map[string]any)["token"].(string))
	kimKey, code := member(t, d, "Kim")
	kimToken := joinAs(t, d, code, "kim-phone", "ios", "")["result"].(map[string]any)["token"].(string)
	if r := owner.ask(`{"jsonrpc":"2.0","id":20,"method":"subscribe","params":{"topics":["people"]}}`); r["result"] == nil {
		t.Fatalf("subscribe: %v", r)
	}
	where := func(key string) (any, any) {
		for _, p := range rpcAs(owner, "people.list", `{}`)["result"].(map[string]any)["people"].([]any) {
			if p := p.(map[string]any); p["key"] == key {
				return p["here"], p["office"]
			}
		}
		return nil, nil
	}
	// moved waits for a people.changed after which Kim is here and in office.
	moved := func(why string, here, office any) {
		t.Helper()
		var gotHere, gotOffice any
		for end := time.Now().Add(hangWait); ; {
			m, ok := owner.next(time.Until(end))
			if !ok {
				t.Fatalf("%s: no people.changed with here %v, office %v; last read %v %v", why, here, office, gotHere, gotOffice)
			}
			if m["method"] != "event" || m["params"].(map[string]any)["type"] != "people.changed" {
				continue
			}
			if gotHere, gotOffice = where(kimKey); gotHere == here && gotOffice == office {
				return
			}
		}
	}
	if here, office := where("p1"); here != true || office != nil {
		t.Fatalf("the owner's Mac, no report: %v %v", here, office)
	}
	if here, office := where(kimKey); here != false || office != nil {
		t.Fatalf("Kim with nothing open: %v %v", here, office)
	}
	const present, absent = true, false
	kim := helloAs(t, d, kimToken)
	moved("Kim's phone connected", present, "phone")
	if r := rpcAs(kim, "presence.office", `{"workspace":"w5","request_id":"o1"}`); r["result"] == nil {
		t.Fatalf("presence.office: %v", r)
	}
	moved("Kim's phone reported an office", present, "w5")
	kim.ws.Close()
	moved("Kim's phone closed", absent, nil)
}
