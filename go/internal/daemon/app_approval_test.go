package daemon

import (
	"context"
	"errors"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
)

const ownHome, engineHome = true, false
const ownerGrant, memberGrant = true, false

func TestAppAccountOwnerOpensThroughDeviceApproval(t *testing.T) {
	daemon, server := startSignedIn(t)
	approver := askOwner(t, daemon)
	home := t.TempDir()
	if err := joined.KeepOwn(home, joined.Own{Token: "local-board-token", Device: "local-board-device"}); err != nil {
		t.Fatal(err)
	}
	key := accountsrv.AppKey{Server: server.URL, Key: accounttest.AppKey("")}
	decideAppAccount(t, home, key, ownHome, approver, refuseAsk)
	if _, ok := joined.Of(home); ok {
		t.Fatal("refusing the request joined the home")
	}
	decideAppAccount(t, home, key, ownHome, approver, approveAsk)
	checkApprovedAppHome(t, daemon, home, ownerGrant)
	master, _ := joined.Of(home)
	if err := joined.Lead(home, master); err != nil {
		t.Fatal(err)
	}
	device := hlclient.Joining{Kind: "mac", DeviceName: "Next Mac"}
	if id, err := hlclient.OpenAppTeam(t.Context(), home, key, "", device, ownHome, nil); err != nil || id != "" {
		t.Fatalf("opening the team as its new main computer: id=%q, err=%v", id, err)
	}
	if err := joined.KeepOwn(home, joined.Own{Token: "local-board-token", Device: "local-board-device"}); err != nil {
		t.Fatal(err)
	}
	if _, err := hlclient.OpenAppTeam(t.Context(), home, key, "", device, ownHome, nil); !errors.Is(err, hlclient.ErrApprovalRequired) {
		t.Fatalf("the local board was mistaken for the team: %v", err)
	}
}

func TestAppAccountLaterMemberOpensThroughDeviceApproval(t *testing.T) {
	daemon, server := startSignedIn(t)
	owner := askOwner(t, daemon)
	link, err := url.Parse(inviteLink(t, daemon, owner))
	if err != nil {
		t.Fatal(err)
	}
	if !server.AcceptInvite(strings.TrimPrefix(link.Path, "/join/"), "member@example.com", "github") {
		t.Fatal("could not accept member invite")
	}
	firstHome := t.TempDir()
	key := accountsrv.AppKey{Server: server.URL, Key: accounttest.AppKey("p2")}
	name := hlclient.Joining{Kind: "mac", DeviceName: "First Mac"}
	id, err := hlclient.OpenAppTeam(t.Context(), firstHome, key, "", name, engineHome, nil)
	if err != nil || id != accounttest.AppCluster {
		t.Fatalf("first member device: id=%q, err=%v", id, err)
	}
	firstEngine := filepath.Join(firstHome+"-clusters", id)
	first, ok := joined.Of(firstEngine)
	if !ok {
		t.Fatal("first device did not keep its grant")
	}
	if err := joined.Forget(firstEngine); err != nil {
		t.Fatal(err)
	}
	if _, err := hlclient.OpenAppTeam(t.Context(), firstHome, key, id, name, engineHome, nil); err != nil {
		t.Fatalf("the same first device could not retry: %v", err)
	}
	first, ok = joined.Of(firstEngine)
	if !ok {
		t.Fatal("retry did not keep the grant")
	}
	approver := helloAs(t, daemon, first.Token)
	nextHome := t.TempDir()
	if _, err := hlclient.OpenAppTeam(t.Context(), nextHome, key, "", hlclient.Joining{Kind: "mac", DeviceName: "Next Mac"},
		engineHome, nil); !errors.Is(err, hlclient.ErrApprovalRequired) {
		t.Fatalf("later member device: %v", err)
	}
	decideAppAccount(t, nextHome, key, engineHome, approver, approveAsk)
	checkApprovedAppHome(t, daemon, filepath.Join(nextHome+"-clusters", id), memberGrant)
}

func TestAppAccountLaterMacOpensThroughMemberPhoneApproval(t *testing.T) {
	daemon, server := startSignedIn(t)
	invite, err := hlclient.ReadInvite(inviteLink(t, daemon, askOwner(t, daemon)))
	if err != nil {
		t.Fatal(err)
	}
	phone, _, err := hlclient.JoinInvite(t.TempDir(), invite, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"},
		hlclient.Joining{Name: "Member", DeviceName: "Member Phone", Kind: "ios"})
	if err != nil {
		t.Fatal(err)
	}
	approver := helloAs(t, daemon, phone.Token)
	nextHome := t.TempDir()
	key := accountsrv.AppKey{Server: server.URL, Key: accounttest.AppKey("p2")}
	engine := filepath.Join(nextHome+"-clusters", accounttest.AppCluster)
	approval := decideAppAccount(t, nextHome, key, engineHome, approver, refuseAsk)
	if len(approval.Approvers) != 1 || approval.Approvers[0] != (hlclient.AppApprover{Name: "Member Phone", Kind: "ios"}) {
		t.Fatalf("the new Mac did not list the member phone as its only approver: %v", approval.Approvers)
	}
	if _, ok := joined.Of(engine); ok {
		t.Fatal("refusing the Mac from the phone joined it")
	}
	decideAppAccount(t, nextHome, key, engineHome, approver, approveAsk)
	checkApprovedAppHome(t, daemon, engine, memberGrant)
}

func decideAppAccount(t *testing.T, home string, key accountsrv.AppKey, own bool, approver *wsClient, approve bool) hlclient.AppApproval {
	t.Helper()
	shown := make(chan hlclient.AppApproval, 1)
	done := make(chan error, 1)
	ctx, cancel := context.WithTimeout(t.Context(), hangWait)
	defer cancel()
	go func() {
		id, err := hlclient.OpenAppTeam(ctx, home, key, "", hlclient.Joining{Kind: "mac", DeviceName: "Next Mac"}, own,
			func(approval hlclient.AppApproval) error { shown <- approval; return nil })
		if err == nil && (id == "") != own {
			err = errors.New("the approval opened the wrong home")
		}
		done <- err
	}()
	var next hlclient.AppApproval
	select {
	case next = <-shown:
	case err := <-done:
		t.Fatalf("open ended before the approval appeared: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	rows := askRows(t, approver)
	if len(rows) == 0 || len(next.Approvers) == 0 || !next.ExpiresAt.After(time.Now()) {
		t.Fatalf("incomplete approval: approvers=%v, rows=%v", next.Approvers, rows)
	}
	row := rows[0].(map[string]any)
	if row["state"] != "waiting" || len(next.Code) != 6 || row["code"] != next.Code || row["name"] != "Next Mac" {
		t.Fatalf("the two devices disagree: code=%q, row=%v", next.Code, row)
	}
	if got := decideAsk(t, approver, row["id"], approve); got["result"] == nil {
		t.Fatalf("approve: %v", got)
	}
	select {
	case err := <-done:
		if !approve && !errors.Is(err, hlclient.AppApprovalEnded("refused")) {
			t.Fatalf("refusal: %v", err)
		}
		if approve && err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return next
}

func checkApprovedAppHome(t *testing.T, daemon *Daemon, home string, owner bool) {
	t.Helper()
	master, ok := joined.Of(home)
	if !ok {
		t.Fatal("the app did not keep the join")
	}
	grant, ok := accountsrv.Load(home)
	if !ok || grant.Owner != owner || grant.Cluster != accounttest.AppCluster || grant.AppAccountID == "" {
		t.Fatal("the app lost the account or relay grant")
	}
	connection := helloAs(t, daemon, master.Token)
	if reply := askCall(t, connection, "device.asks", map[string]any{}); reply["result"] == nil {
		t.Fatalf("the kept token did not open the board: %v", reply)
	}
}
