package daemon

import (
	"errors"
	"github.com/handline/handline/go/protocol/devices"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// signedInOwner is a daemon signed in to the account server, with its owner's phone on the line.
func signedInOwner(t *testing.T) (*Daemon, *accounttest.Server, *wsClient) {
	t.Helper()
	d, as := startSignedIn(t, func(cfg *Config) { cfg.Watch = false })
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	return d, as, owner
}

func stateOf(t *testing.T, d *Daemon, id int64) team.JoinState {
	t.Helper()
	s, err := team.StateOf(d.db, id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func listedAs(t *testing.T, owner *wsClient, key string) map[string]any {
	t.Helper()
	for _, raw := range rpcAs(owner, "people.list", `{}`)["result"].(map[string]any)["people"].([]any) {
		if row := raw.(map[string]any); row["key"] == key {
			return row
		}
	}
	return nil
}

// A removal the account server did not take stays on the person, is asked again when it is due, and ends when the server has taken it.
func TestARemovalTheAccountServerDoesNotTakeIsKeptAndAskedAgain(t *testing.T) {
	t.Parallel()
	d, as, owner := signedInOwner(t)
	inviteLink(t, d, owner)
	if err := team.RemovePerson(d.db, 2, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	refuse := func(r *http.Request) bool { return r.Method == "DELETE" }
	as.Fail.Store(&refuse)
	if wait := d.settleRemovals(); wait <= 0 || stateOf(t, d, 2) != team.StateRemoving {
		t.Fatalf("after a failed removal: %s, asked again in %s", stateOf(t, d, 2), wait)
	}
	var reason string
	var retry int64
	if err := d.db.QueryRow("SELECT join_reason, retry_at FROM people WHERE id = 2").Scan(&reason, &retry); err != nil || reason == "" || retry <= time.Now().Unix() {
		t.Fatalf("what the person keeps: %q, retry at %d (%v)", reason, retry, err)
	}
	as.Fail.Store(nil)
	d.settleRemovals() // not due yet: no call, nothing changes
	if stateOf(t, d, 2) != team.StateRemoving {
		t.Fatal("asked before it was due")
	}
	if _, err := d.db.Exec("UPDATE people SET retry_at = 1 WHERE id = 2"); err != nil {
		t.Fatal(err)
	}
	d.settleRemovals()
	if s := stateOf(t, d, 2); s != team.StateRemoved {
		t.Fatalf("after the server took it: %s", s)
	}
}

// A removal asked while signed out waits, and goes on once signed in; a restart loses nothing.
func TestARemovalWhileSignedOutWaitsForTheSignIn(t *testing.T) {
	t.Parallel()
	d, _ := startSignedIn(t, func(cfg *Config) { cfg.Watch = false })
	if _, err := d.db.Exec("INSERT INTO people(id, display_name, role, created_at, join_state) VALUES(5, 'Kim', 'member', 0, 'joined')"); err != nil {
		t.Fatal(err)
	}
	if err := team.RemovePerson(d.db, 5, time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	d.settleRemovals()
	if s := stateOf(t, d, 5); s != team.StateRemoving {
		t.Fatalf("signed out: %s", s)
	}
	if _, err := d.startSignIn("browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	d.settleRemovals()
	if s := stateOf(t, d, 5); s != team.StateRemoved {
		t.Fatalf("signed in: %s", s)
	}
}

// An invite whose time has passed is expired by the daemon, which says so on the list.
func TestAnInviteThatRanOutIsExpiredByTheDaemon(t *testing.T) {
	t.Parallel()
	d, _, owner := signedInOwner(t)
	inviteLink(t, d, owner)
	if _, err := d.db.Exec("UPDATE people SET invite_expires_at = ? WHERE id = 2", time.Now().Unix()-5); err != nil {
		t.Fatal(err)
	}
	if again, err := d.checkInvites(); err != nil || again {
		t.Fatalf("checking: again %t, %v", again, err)
	}
	if s := stateOf(t, d, 2); s != team.StateExpired {
		t.Fatalf("the state: %s", s)
	}
	if row := listedAs(t, owner, "p2"); row == nil || row["join_state"] != "expired" {
		t.Fatalf("listed as %v", row)
	}
	// A new link for it (the same request again) makes it invited.
	if r := rpcAs(owner, "person.invite", `{"request_id":"inv"}`); r["result"] == nil || stateOf(t, d, 2) != team.StateInvited {
		t.Fatalf("a new link: %v, state %s", r, stateOf(t, d, 2))
	}
}

// A new link goes to the same person, for an invite that ran out or got no link only; one that cannot be made leaves the row as it was.
func TestANewLinkKeepsThePersonAndAFailureChangesNothing(t *testing.T) {
	t.Parallel()
	d, _, owner := signedInOwner(t)
	inviteLink(t, d, owner)
	relink := func(req string) map[string]any {
		return rpcAs(owner, "person.new_link", `{"person":"p2","request_id":"`+req+`"}`)
	}
	if r := relink("early"); gate(r) != "invite" {
		t.Fatalf("a link that still works: %v", r)
	}
	if _, err := d.db.Exec("UPDATE people SET join_state = ? WHERE id = 2", team.StateExpired); err != nil {
		t.Fatal(err)
	}
	invite := d.people.Invite
	d.people.Invite = func(string, string, string, int64) (string, time.Time, error) {
		return "", time.Time{}, rpc.Refused("the account server made no invite", "signin", "")
	}
	if r := relink("new"); gate(r) != "signin" || stateOf(t, d, 2) != team.StateExpired {
		t.Fatalf("a failure: %v, state %s", r, stateOf(t, d, 2))
	}
	d.people.Invite = invite
	r := relink("new")
	if res, _ := r["result"].(map[string]any); res == nil || res["person"] != "p2" || res["link"] == nil || stateOf(t, d, 2) != team.StateInvited {
		t.Fatalf("a new link: %v, state %s", r, stateOf(t, d, 2))
	}
}

func TestNewInviteLinkUpdatesItsDisplayedTimeOnlyOnSuccess(t *testing.T) {
	t.Parallel()
	d, _, owner := signedInOwner(t)
	inviteLink(t, d, owner)
	if _, err := d.db.Exec("UPDATE people SET join_state = ?, created_at = 42 WHERE id = 2", team.StateExpired); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec("INSERT INTO people(id, display_name, role, created_at, join_state) VALUES(3, '', 'member', 43, ?)", team.StateLinkFailed); err != nil {
		t.Fatal(err)
	}
	invite := d.people.Invite
	for _, key := range []string{"p2", "p3"} {
		before := listedAs(t, owner, key)["invited_at"]
		d.people.Invite = func(string, string, string, int64) (string, time.Time, error) {
			return "", time.Time{}, rpc.Refused("the account server made no invite", "signin", "")
		}
		failure := rpcAs(owner, "person.new_link", `{"person":"`+key+`","request_id":"fail-`+key+`"}`)
		if gate(failure) != "signin" || listedAs(t, owner, key)["invited_at"] != before {
			t.Fatalf("failed link changed the time: %v", failure)
		}
		d.people.Invite = invite
		start := time.Now().Unix()
		result := rpcAs(owner, "person.new_link", `{"person":"`+key+`","request_id":"new-`+key+`"}`)
		if result["result"] == nil {
			t.Fatalf("new link: %v", result)
		}
		got := listedAs(t, owner, key)["invited_at"].(string)
		made, err := time.Parse(time.RFC3339, got)
		if err != nil || made.Unix() < start || made.Unix() > time.Now().Unix() || got == before {
			t.Fatalf("new link's time = %v, before = %v, error = %v", got, before, err)
		}
		if refused := rpcAs(owner, "person.new_link", `{"person":"`+key+`","request_id":"early-`+key+`"}`); gate(refused) != "invite" || listedAs(t, owner, key)["invited_at"] != got {
			t.Fatalf("refused link changed the time: %v", refused)
		}
	}
}

// Asking again after no link could be made takes that person over, with the role asked for now: no second row.
func TestInvitingAgainAfterNoLinkLeavesOneRow(t *testing.T) {
	t.Parallel()
	d, _, owner := signedInOwner(t)
	rpcAs(owner, "person.rename", `{"name":"Sam Lee","request_id":"me"}`)
	invite := d.people.Invite
	d.people.Invite = func(string, string, string, int64) (string, time.Time, error) {
		return "", time.Time{}, rpc.Refused("the account server made no invite", "signin", "")
	}
	rpcAs(owner, "person.invite", `{"request_id":"first"}`)
	d.people.Invite = invite
	r := rpcAs(owner, "person.invite", `{"role":"owner","request_id":"second"}`)
	var rows int
	if err := d.db.QueryRow("SELECT COUNT(*) FROM people").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if res, _ := r["result"].(map[string]any); res == nil || res["person"] != "p2" || rows != 2 {
		t.Fatalf("asked again: %v, %d people", r, rows)
	}
	if role, err := team.Role(d.db, 2); err != nil || role != "owner" {
		t.Fatalf("the role: %q %v", role, err)
	}
}

// A person who left at the account server while the main computer was off is no longer in the team here.
func TestAPersonWhoLeftAtTheServerWhileTheMainWasOffIsRemovedHere(t *testing.T) {
	t.Parallel()
	d, _, owner := signedInOwner(t)
	in, err := hlclient.ReadInvite(inviteLink(t, d, owner))
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if _, _, err := hlclient.JoinInvite(home, in, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"}, hlclient.Joining{Name: "Mina", DeviceName: "mina-mac", Kind: "ios"}); err != nil {
		t.Fatal(err)
	}
	if s := stateOf(t, d, 2); s != team.StateJoined {
		t.Fatalf("after joining: %s", s)
	}
	if again, err := d.checkInvites(); err != nil || again || stateOf(t, d, 2) != team.StateJoined {
		t.Fatalf("a member still there: again %t, %v, %s", again, err, stateOf(t, d, 2))
	}
	if had, err := hlclient.LeaveMembership(home, time.Second); !had || err != nil {
		t.Fatalf("the leave at the account server: %v %v", had, err)
	}
	if _, err := d.checkInvites(); err != nil {
		t.Fatal(err)
	}
	if s := stateOf(t, d, 2); s != team.StateRemoving && s != team.StateRemoved {
		t.Fatalf("after leaving there: %s", s)
	}
	if row := listedAs(t, owner, "p2"); row == nil || row["removed"] != true {
		t.Fatalf("listed as %v", row)
	}
	if _, ok := accountsrv.PersonAccount(d.cfg.Home, actor.Key(actor.Person, 2)); ok {
		t.Fatal("the account of a person who left is kept")
	}
}

// A daemon that stops with people in each state starts again with them in the state they were, a link being made excepted: none was
// made, and it says so.
func TestADaemonRestartKeepsEachPersonsState(t *testing.T) {
	t.Parallel()
	cfg := tlsConfig(t, t.TempDir())
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	for i, state := range team.PersonStates {
		if _, err := d.db.Exec("INSERT INTO people(id, display_name, role, created_at, join_state, retry_at) VALUES(?, 'P', 'member', 0, ?, 1)", 10+i, state); err != nil {
			t.Fatal(err)
		}
	}
	d.Close()
	d, err = Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	for i, state := range team.PersonStates {
		want := state
		if state == team.StateMakingLink {
			want = team.StateLinkFailed
		}
		if got := stateOf(t, d, int64(10+i)); got != want {
			t.Errorf("a person %s before the restart is %s after it, want %s", state, got, want)
		}
	}
}

// keptThatFails is a protected store that keeps nothing it is given.
type keptThatFails struct{ devices.Kept }

func (keptThatFails) Put(string, string, string) error {
	return errors.New("the protected store is full")
}

// A promotion whose proof cannot be kept does not list an owner: the board keeps the role it had.
func TestAPromotionWhoseProofFailsLeavesAMember(t *testing.T) {
	t.Parallel()
	d, _, owner := signedInOwner(t)
	member(t, d, "Kim")
	d.people.Kept = keptThatFails{d.people.Kept}
	if r := rpcAs(owner, "person.set_role", `{"person":"p2","role":"owner","request_id":"up"}`); r["error"] == nil {
		t.Fatalf("a promotion with no proof: %v", r)
	}
	if role, err := team.Role(d.db, 2); err != nil || role != "member" {
		t.Fatalf("the board lists %q (%v)", role, err)
	}
}

// The approval rows a person sees outlast the daemon: a settled ask stays as it ended, and one still waiting when it stopped is ended,
// as its Mac's connection is gone.
func TestDeviceAskRowsSurviveARestart(t *testing.T) {
	t.Parallel()
	board := storetest.Open(t)
	kept := protected.New(t.TempDir())
	if err := kept.Ensure(accountsrv.NS); err != nil {
		t.Fatal(err)
	}
	asks := newDeviceAsks(kept, func(string) {})
	asks.db = board
	now := time.Now()
	asks.now = func() time.Time { return now }
	refused := &deviceAsk{person: "p1", email: "a@example.com", connection: &rpc.Conn{}}
	waiting := &deviceAsk{person: "p2", email: "b@example.com", connection: &rpc.Conn{}}
	for _, ask := range []*deviceAsk{refused, waiting} {
		if err := asks.start(ask); err != nil {
			t.Fatal(err)
		}
		asks.mu.Lock()
		ask.code, ask.state = "123456", askStateWaiting
		asks.save(ask.person, deviceAskRow{ID: ask.id, Email: ask.email, State: "waiting", At: ask.expires.UTC()})
		asks.mu.Unlock()
	}
	asks.mu.Lock()
	refused.by, refused.device = "Sam", "iPhone"
	asks.finish(refused, "refused", nil)
	asks.mu.Unlock()

	restarted := newDeviceAsks(kept, func(string) {})
	restarted.db = board
	restarted.now = asks.now
	if err := restarted.load(); err != nil {
		t.Fatal(err)
	}
	if rows := restarted.rows("p1"); len(rows) != 1 || rows[0].State != "refused" || rows[0].Email != "a@example.com" || rows[0].by != "Sam" || rows[0].device != "iPhone" {
		t.Fatalf("a refused ask after a restart: %+v", rows)
	}
	if rows := restarted.rows("p2"); len(rows) != 1 || rows[0].State != "ended" || rows[0].Code != "" {
		t.Fatalf("an ask that was waiting, after a restart: %+v", rows)
	}
}

// A revoked device's registration at the account server is kept until the server has taken it: a refusal and a restart lose nothing.
func TestARevokedDevicesRegistrationIsKeptUntilTheServerTakesIt(t *testing.T) {
	t.Parallel()
	d, as, _ := signedInOwner(t)
	registered, _ := as.AppDevice("", "pub")
	if err := dbpkg.AddRegistrationRemoval(d.db, registered.ID, "d9", time.Now().Unix()); err != nil {
		t.Fatal(err)
	}
	refuse := func(r *http.Request) bool { return r.Method == "DELETE" }
	as.Fail.Store(&refuse)
	d.settleRemovals()
	left, err := dbpkg.RegistrationRemovals(d.db)
	if err != nil || len(left) != 1 || left[0].RetryAt <= time.Now().Unix() {
		t.Fatalf("after a failed try: %+v, %v", left, err)
	}
	as.Fail.Store(nil)
	if _, err := d.db.Exec("UPDATE registration_removals SET retry_at = 0"); err != nil {
		t.Fatal(err)
	}
	d.settleRemovals()
	if left, _ := dbpkg.RegistrationRemovals(d.db); len(left) != 0 {
		t.Fatalf("after the server took it: %+v", left)
	}
}

// An ask meets every event in every state: it takes the step the table has, or is refused and stays where it was.
func TestEveryAskStateMeetsEveryEvent(t *testing.T) {
	for _, from := range askStates {
		for _, event := range askEvents {
			asks := newDeviceAsks(protected.New(t.TempDir()), func(string) {})
			ask := &deviceAsk{person: "p1", connection: &rpc.Conn{}}
			if err := asks.start(ask); err != nil {
				t.Fatal(err)
			}
			ask.state = from
			to, moved := askSteps[askStep{from, event}]
			state := map[askEvent]string{askApprove: "approved", askRefuse: "refused", askTimeout: "expired", askEnd: "ended"}[event]
			if event == askReveal {
				continue // the reveal is the handler's, which checks the commitment first
			}
			asks.mu.Lock()
			asks.finish(ask, state, nil)
			asks.mu.Unlock()
			switch want := from; {
			case moved && ask.state != to, !moved && ask.state != want:
				t.Errorf("%s at %s: the ask is %s, want %s", event, from, ask.state, map[bool]askState{true: to, false: want}[moved])
			}
		}
	}
}

// The drawing of a device joining is the steps the table has.
func TestTheAskDrawingIsTheSteps(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "design", "people-workspaces.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, drawing, _ := strings.Cut(string(doc), "## A device joining a person's team")
	drawing, _, _ = strings.Cut(drawing, "```\n\n")
	names := map[askState]string{askStateAsking: "Asking", askStateWaiting: "WaitingApproval", askStateApproved: "Approved", askStateRefused: "Refused",
		askStateExpired: "Expired", askStateEnded: "Ended"}
	var drawn, coded []string
	for _, m := range regexp.MustCompile(`(?m)^\s+(\w+) --> (\w+):`).FindAllStringSubmatch(drawing, -1) {
		drawn = append(drawn, m[1]+" "+m[2])
	}
	for step, to := range askSteps {
		coded = append(coded, names[step.from]+" "+names[to])
	}
	slices.Sort(drawn)
	slices.Sort(coded)
	if drawn, coded = slices.Compact(drawn), slices.Compact(coded); !slices.Equal(drawn, coded) {
		t.Fatalf("the drawing has %v\nthe steps are %v", drawn, coded)
	}
}

// A person whose account was kept under another team is not removed for missing from this team's members.
func TestAPersonKeptUnderAnotherTeamIsNotRemovedForNotBeingAMember(t *testing.T) {
	t.Parallel()
	d, _, _ := signedInOwner(t)
	if _, err := d.db.Exec("INSERT INTO people(id, display_name, role, created_at, join_state) VALUES(7, 'Kim', 'member', 0, 'joined')"); err != nil {
		t.Fatal(err)
	}
	if err := accountsrv.KeepPersonAccount(d.cfg.Home, "p7", accountsrv.Account{Email: "k@example.com", Cluster: "an-old-team"}); err != nil {
		t.Fatal(err)
	}
	if _, err := d.checkInvites(); err != nil {
		t.Fatal(err)
	}
	if s := stateOf(t, d, 7); s != team.StateJoined {
		t.Fatalf("after a check: %s", s)
	}
}
