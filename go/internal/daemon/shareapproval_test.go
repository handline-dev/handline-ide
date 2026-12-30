package daemon

import (
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
)

// answers are what an owner says to an ask.
const approve, refuse = true, false

// membersDevice is a daemon with a member's lent machine, and what its Share is driven and read by.
type membersDevice struct {
	t          *testing.T
	d          *Daemon
	home, node string
	device     string
	owner, kim rpc.Caller
}

func newMembersDevice(t *testing.T) *membersDevice {
	t.Helper()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"}
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if _, err := d.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	_, node, m := joinPerson(t, d, "p2")
	return &membersDevice{t: t, d: d, home: cfg.Home, node: node, device: m.Device,
		owner: rpc.Caller{Kind: "person", Key: "p1", Role: "owner"},
		kim:   rpc.Caller{Kind: "device", Key: "p2", Person: "p2", Role: "member", Info: map[string]any{"device": m.Device}}}
}

func (f *membersDevice) call(as rpc.Caller, method string, p map[string]any) (any, error) {
	return f.d.local.Dispatch(as, "t", "", method, p)
}

// share is Kim setting their machine's Share.
func (f *membersDevice) share(value, rid string) {
	f.t.Helper()
	if _, err := f.call(f.kim, "setting.set", map[string]any{"key": "share", "device": f.node, "value": value, "request_id": rid}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *membersDevice) decide(as rpc.Caller, yes bool, rid string) error {
	_, err := f.call(as, "device.share_decide", map[string]any{"device": f.device, "approve": yes, "request_id": rid})
	return err
}

func (f *membersDevice) mode() string {
	f.t.Helper()
	s, err := settingsreg.ShareOf(f.home, f.d.db, f.node)
	if err != nil {
		f.t.Fatal(err)
	}
	return s.Mode
}

func (f *membersDevice) row() map[string]any {
	f.t.Helper()
	paired, err := f.d.dev.Devices()
	if err != nil {
		f.t.Fatal(err)
	}
	for _, dv := range paired {
		if dv.Node == f.node {
			return f.d.dev.Row(dv)
		}
	}
	f.t.Fatal("no device of the node")
	return nil
}

// said is the row's share_approval, nil for none.
func (f *membersDevice) said() map[string]any {
	said, _ := f.row()["share_approval"].(map[string]any)
	return said
}

func (f *membersDevice) asks() []map[string]any {
	f.t.Helper()
	got, err := f.call(f.owner, "device.share_asks", map[string]any{})
	if err != nil {
		f.t.Fatal(err)
	}
	return got.(map[string]any)["asks"].([]map[string]any)
}

// A member's Share waits for an owner: until then the device is shared with nobody, keeps nothing and cannot be made the main computer.
// Only an owner in the app answers.
func TestAMembersShareWaitsForAnOwnerInTheApp(t *testing.T) {
	t.Parallel()
	f := newMembersDevice(t)
	f.share("team", "s1")
	if f.mode() != settingsreg.ShareOff || f.said()["state"] != owners.ShareWaiting {
		t.Fatalf("before an owner: %s %v", f.mode(), f.row())
	}
	if got := f.asks(); len(got) != 1 || got[0]["device"] != f.device || got[0]["person"] != "p2" || got[0]["at"] == "" {
		t.Fatalf("the open ask: %v", got)
	}
	if holds, err := f.d.nodes.Holds(f.node); holds || err != nil {
		t.Fatalf("an unapproved device holds the data: %v %v", holds, err)
	}
	if _, _, _, _, err := f.d.canHandOver(f.node); err == nil {
		t.Fatal("an unapproved device could be made the main computer")
	}
	for name, as := range map[string]rpc.Caller{"its own member": f.kim, "an agent of an owner": {Kind: "agent", Key: "a1", Role: "owner"}} {
		if err := f.decide(as, approve, "a-"+as.Key+as.Kind); err == nil {
			t.Fatalf("%s approved", name)
		}
	}
}

// The row says who answered and when. A refusal puts Share back to off, turning it on asks again, and turning it off ends the approval
// or withdraws the ask.
func TestAnOwnersAnswerToAShareAsk(t *testing.T) {
	t.Parallel()
	f := newMembersDevice(t)
	f.share("team", "s1")
	if err := f.decide(f.owner, refuse, "a-no"); err != nil {
		t.Fatal(err)
	}
	if said := f.said(); said["state"] != owners.ShareRefused || said["by"] != "p1" || said["at"] == "" || len(f.asks()) != 0 {
		t.Fatalf("refused: %v %v", f.row(), f.asks())
	}
	if it, person, err := db.NodeShare(f.d.db, f.node); err != nil || it.String != "off" || !person.Valid {
		t.Fatalf("a refusal puts Share back to off: %v %v", it, err)
	}
	f.share("team", "s2")
	if f.said()["state"] != owners.ShareWaiting {
		t.Fatalf("turned on again it asks again: %v", f.row())
	}
	if err := f.decide(f.owner, approve, "a-yes"); err != nil {
		t.Fatal(err)
	}
	if said := f.said(); f.mode() != settingsreg.ShareTeam || said["state"] != owners.ShareApproved || said["by"] != "p1" {
		t.Fatalf("approved: %s %v", f.mode(), f.row())
	}
	if err := f.decide(f.owner, refuse, "a-late"); err == nil {
		t.Fatal("an answered ask was answered again")
	}
	f.share("off", "s3")
	if f.said() != nil {
		t.Fatalf("turning Share off ends the approval: %v", f.row())
	}
	f.share("team", "s4")
	f.share("off", "s5")
	if len(f.asks()) != 0 {
		t.Fatalf("turning Share off withdraws the ask: %v", f.asks())
	}
}

// A device already shared when approvals began asks for one at the start, and is unshared until then.
func TestAnAlreadySharedDeviceAsksAtTheStart(t *testing.T) {
	t.Parallel()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"}
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if _, err := d.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec("INSERT INTO nodes(id, person, joined_at, working, share) VALUES('had', 2, 1, 1, 'team')"); err != nil {
		t.Fatal(err)
	}
	asked, _, err := keepShareAsks(d.db, cfg.Home, time.Now())
	if err != nil || len(asked) != 1 || asked[0] != "had" {
		t.Fatalf("asked: %v %v", asked, err)
	}
	if r, ok := owners.ShareOf(protected.New(cfg.Home), "had", "p2"); !ok || r.State != owners.ShareWaiting {
		t.Fatalf("recorded: %+v %v", r, ok)
	}
	if again, _, err := keepShareAsks(d.db, cfg.Home, time.Now()); err != nil || len(again) != 0 {
		t.Fatalf("asked twice: %v %v", again, err)
	}
}

// A device that shares with nobody, as one that shared with named people does after the upgrade, keeps no approval and no open ask.
func TestADeviceThatIsOffKeepsNoApprovalAtTheStart(t *testing.T) {
	t.Parallel()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"}
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if _, err := d.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.db.Exec("INSERT INTO nodes(id, person, joined_at, working, share) VALUES('yes', 2, 1, 1, 'off'), ('open', 2, 2, 1, 'off'), ('no', 2, 3, 1, 'off')"); err != nil {
		t.Fatal(err)
	}
	kept := protected.New(cfg.Home)
	for node, state := range map[string]string{"yes": owners.ShareApproved, "open": owners.ShareWaiting, "no": owners.ShareRefused} {
		if _, err := owners.KeepShare(kept, node, owners.ShareRecord{Person: "p2", State: state, By: "p1", At: 1}); err != nil {
			t.Fatal(err)
		}
	}
	asked, ended, err := keepShareAsks(d.db, cfg.Home, time.Now())
	if err != nil || len(asked) != 0 || len(ended) != 1 || ended[0] != "open" {
		t.Fatalf("asked %v, ended %v, %v", asked, ended, err)
	}
	if got := owners.Shares(kept); len(got) != 1 || got["no"].State != owners.ShareRefused {
		t.Fatalf("records left: %+v", got)
	}
}

// An owner's own press is its own approval.
func TestAnOwnersOwnPressApprovesTheirDevice(t *testing.T) {
	t.Parallel()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"}
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	_, node, _ := joinPerson(t, d, "p1")
	owner := rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}
	if _, err := d.local.Dispatch(owner, "t", "", "setting.set", map[string]any{"key": "share", "device": node, "value": "team", "request_id": "s1"}); err != nil {
		t.Fatal(err)
	}
	a, ok := owners.ShareOf(protected.New(cfg.Home), node, "p1")
	if !ok || a.State != owners.ShareApproved || a.By != "p1" || a.At == 0 {
		t.Fatalf("no approval recorded: %+v %v", a, ok)
	}
}

// The main computer keeps the data whatever its Share says, and takes others' work only once its own person turned Share on. Its Share
// is turned off unless its person has a device of their own that keeps a copy and that they may make the main one.
func TestTheMainComputersShare(t *testing.T) {
	t.Parallel()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"}
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if _, err := d.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	_, node, _ := joinPerson(t, d, "p1")
	_, other, _ := joinPerson(t, d, "p2")
	owner := rpc.Caller{Kind: "person", Key: "p1", Role: "owner"}
	set := func(by rpc.Caller, target, value, rid string) error {
		_, err := d.local.Dispatch(by, "t", "", "setting.set", map[string]any{"key": "share", "device": target, "value": value, "request_id": rid})
		return err
	}
	share := func(target, value, rid string) error { return set(owner, target, value, rid) }
	off := func() {
		t.Helper()
		s, err := settingsreg.ShareOf(cfg.Home, d.db, d.nodes.Self)
		if holds, herr := d.nodes.Holds(d.nodes.Self); err != nil || herr != nil || s.Mode != settingsreg.ShareOff || !holds {
			t.Fatalf("the main computer: %+v holds %v %v %v", s, holds, err, herr)
		}
	}
	off()
	if err := d.ensureOwn(); err != nil { // the device its Share is set on
		t.Fatal(err)
	}
	if err := share(d.nodes.Self, "team", "s0"); err != nil {
		t.Fatal(err)
	}
	if err := share(node, "team", "s1"); err != nil {
		t.Fatal(err)
	}
	if err := share(d.nodes.Self, "off", "s2"); err == nil {
		t.Fatal("its Share was turned off with its person's own copy elsewhere")
	}
	// Without the owner role its person cannot move the data, so it stays.
	member := rpc.Caller{Kind: "person", Key: "p1", Role: "member"}
	if err := set(member, d.nodes.Self, "off", "s3"); err != nil {
		t.Fatal(err)
	}
	off()
	// Another person's shared device is no place for them to move the data to, and it keeps its copy.
	if err := share(d.nodes.Self, "team", "s4"); err != nil {
		t.Fatal(err)
	}
	if err := share(node, "off", "s5"); err != nil {
		t.Fatal(err)
	}
	shareDevice(t, d, other)
	if err := share(d.nodes.Self, "off", "s6"); err != nil {
		t.Fatal(err)
	}
	off()
	if holds, err := d.nodes.Holds(other); err != nil || !holds {
		t.Fatalf("the other person's device keeps its copy: %v %v", holds, err)
	}
}

// The start of a daemon that finds a device already shared asks about it, with everything the ask is told through made.
func TestAStartAsksAboutAnAlreadySharedDevice(t *testing.T) {
	t.Parallel()
	cfg := tlsConfig(t, t.TempDir())
	cfg.Auth = fakeAuth{key: "k", agent: "a"}
	d, err := Start(cfg)
	if err != nil {
		t.Fatal(err)
	}
	_, node, _ := joinPerson(t, d, "p1")
	if _, err := d.db.Exec("UPDATE nodes SET share = 'team' WHERE id = ?", node); err != nil {
		t.Fatal(err)
	}
	d.Close()
	if d, err = Start(cfg); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	if r, ok := owners.ShareOf(protected.New(cfg.Home), node, "p1"); !ok || r.State != owners.ShareWaiting {
		t.Fatalf("recorded: %+v %v", r, ok)
	}
}
