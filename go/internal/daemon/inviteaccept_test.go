package daemon

import (
	"net/http"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestABrowserAcceptanceSpendsTheLinkBeforeAnyDeviceJoins(t *testing.T) {
	d, server := startSignedIn(t, func(cfg *Config) { cfg.Watch = false })
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	_, code = member(t, d, "Kim")
	kim := helloAs(t, d, joinAs(t, d, code, "kim-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	rpcAs(owner, "person.rename", `{"name":"Sam Lee","request_id":"me"}`)
	var reads atomic.Int32
	var refuseInvite atomic.Bool
	refuseInvite.Store(true)
	countReads := func(r *http.Request) bool {
		if r.Method == "GET" && r.URL.Path == "/v1/members" {
			reads.Add(1)
		}
		return r.Method == "POST" && r.URL.Path == "/v1/invites" && refuseInvite.Load()
	}
	server.Fail.Store(&countReads)
	if r := rpcAs(owner, "person.invite", `{"request_id":"invite"}`); gate(r) != "signin" {
		t.Fatalf("an invite the server refused: %v", r)
	}
	var reservedID int64
	if err := d.db.QueryRow("SELECT id FROM people WHERE invite_expires_at = 0").Scan(&reservedID); err != nil {
		t.Fatalf("invite reservation: %v", err)
	}
	reserved := actor.Key(actor.Person, reservedID)
	for _, raw := range rpcAs(owner, "people.list", `{}`)["result"].(map[string]any)["people"].([]any) {
		if raw.(map[string]any)["key"] == reserved {
			t.Fatal("the refused invite is visible in People")
		}
	}
	if _, again, err := d.checkInvites(0); err != nil || again || reads.Load() != 0 {
		t.Fatalf("checking with no issued invites: again %t, member reads %d, error %v", again, reads.Load(), err)
	}
	refuseInvite.Store(false)
	preset := rpc.LookPeople[0]
	look := (team.Look{Head: preset.Head, Top: preset.Top, Bottom: preset.Bottom}).Text()
	if r := rpcAs(owner, "person.set_look", `{"look":"`+look+`","request_id":"look"}`); r["result"] == nil {
		t.Fatalf("setting inviter's look: %v", r)
	}
	invite := rpcAs(owner, "person.invite", `{"request_id":"invite"}`)["result"].(map[string]any)
	inviteURL, err := url.Parse(invite["link"].(string))
	if err != nil {
		t.Fatal(err)
	}
	fragment, err := url.ParseQuery(inviteURL.Fragment)
	if err != nil || fragment.Get("look") != look || inviteURL.Query().Has("look") {
		t.Fatalf("inviter's look in fragment: %v, %v", fragment, err)
	}
	link, err := hlclient.ReadInvite(invite["link"].(string))
	if err != nil {
		t.Fatal(err)
	}
	person := invite["person"].(string)
	if person != reserved {
		t.Fatalf("invite replay used %s, want the reserved person %s", person, reserved)
	}
	row := func(c *wsClient) map[string]any {
		t.Helper()
		for _, raw := range rpcAs(c, "people.list", `{}`)["result"].(map[string]any)["people"].([]any) {
			value := raw.(map[string]any)
			if value["key"] == person {
				return value
			}
		}
		t.Fatal("invitee missing from People")
		return nil
	}
	if issued := row(owner); issued["join_state"] != "invited" || issued["invited_until"] != invite["expires_at"] {
		t.Fatalf("replayed invite in People: state %v, expiry %v, want invited until %v",
			issued["join_state"], issued["invited_until"], invite["expires_at"])
	}
	if r := rpcAs(owner, "subscribe", `{"topics":["people"]}`); r["result"] == nil {
		t.Fatalf("subscribe: %v", r)
	}
	if !server.AcceptInvite(link.Ticket, "mina@example.com", "google", "Mina Park") {
		t.Fatal("browser did not accept the invite")
	}
	d.wakeInvites()
	waitForInviteAcceptance(t, owner, row)
	accepted := row(owner)
	account, _ := accepted["account"].(map[string]any)
	if account["email"] != "mina@example.com" || account["provider"] != "google" || accepted["invite_link"] != nil ||
		accepted["handle"] != "mina-park" || accepted["display_name"] != "Mina Park" || accepted["look"] != nil ||
		accountsrv.InviteLink(d.cfg.Home, person) != "" {
		t.Fatalf("owner's accepted row: %v", accepted)
	}
	if other := row(kim); other["join_state"] != "accepted" || other["account"] != nil || other["invite_link"] != nil {
		t.Fatalf("member's accepted row: %v", other)
	}
	before := reads.Load()
	if _, again, err := d.checkInvites(0); err != nil || again || reads.Load() != before {
		t.Fatalf("accepted invite still asks for membership: again %t, error %v", again, err)
	}
	if retry := rpcAs(owner, "person.invite", `{"request_id":"invite"}`); gate(retry) != "invite" {
		t.Fatalf("accepted invite replay issued another link: %v", retry)
	}
	cancelAcceptedInvite(t, d, server, owner, person)
}

func waitForInviteAcceptance(t *testing.T, owner *wsClient, row func(*wsClient) map[string]any) {
	t.Helper()
	for deadline := time.Now().Add(hangWait); ; {
		message, ok := owner.next(time.Until(deadline))
		if !ok {
			t.Fatal("no people.changed for browser acceptance")
		}
		if message["method"] == "event" && message["params"].(map[string]any)["type"] == "people.changed" &&
			row(owner)["join_state"] == "accepted" {
			return
		}
	}
}

func cancelAcceptedInvite(t *testing.T, d *Daemon, server *accounttest.Server, owner *wsClient, person string) {
	t.Helper()
	if result := rpcAs(owner, "person.remove", `{"person":"`+person+`","request_id":"cancel"}`); result["result"] == nil {
		t.Fatalf("cancel accepted invite: %v", result)
	}
	grant, _ := accountsrv.Load(d.cfg.Home)
	until(t, "the account server to remove the device-less membership", func() bool {
		members, err := accountsrv.New(server.URL).Members(grant.Key)
		return err == nil && len(members) == 0
	})
	if _, kept := accountsrv.PersonAccount(d.cfg.Home, person); kept {
		t.Fatal("cancel kept the accepted account")
	}
}
