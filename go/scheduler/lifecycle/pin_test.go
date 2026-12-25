package lifecycle

import (
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
)

// pinVendors is fakeVendors with a vendor per account.
type pinVendors struct {
	fakeVendors
	of map[string]string
}

func (v pinVendors) AccountVendor(acct string) string { return v.of[acct] }

// pinRig is ann on two claude accounts, a and b, where the pick would take b; pin is the account ann's row pins it to, "" for none.
func pinRig(t *testing.T, pin string) *launchRig {
	r := newLaunchRig(t)
	for _, a := range []string{"a", "b"} {
		if err := os.MkdirAll(teamtest.AccountDir(t, r.l.Home, a), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if pin != "" {
		teamtest.Set(t, r.l.Home, "ann", "account", pin)
	}
	r.l.Ports.Vendors = pinVendors{of: map[string]string{"a": "claude", "b": "claude"}}
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, pick: "b"}
	return r
}

func TestAPinnedAgentRunsOnlyOnItsAccountAndNothingMovesIt(t *testing.T) {
	r := pinRig(t, "a")
	if got := r.l.placed("ann"); got != "a" {
		t.Fatalf("the pin, not the pick: %q", got)
	}
	if got := r.l.ChooseAccount("ann", false, "b"); got != "" {
		t.Fatalf("a destination other than the pin: %q", got)
	}
	if got := r.l.ChooseAccount("ann", false, "a"); got != "a" {
		t.Fatalf("the pin as a destination: %q", got)
	}
	r.l.Ports.CurrentAccount = func(db.Q, string) string { return "b" }
	if got := r.l.ChooseAccount("ann", true, ""); got != "a" {
		t.Fatalf("a resume recorded on b goes to the pin: %q", got)
	}
	if why := r.l.mayTake("ann", "b", ForAPerson).Why; !strings.Contains(why, "pinned to") {
		t.Fatalf("a person's move elsewhere: %q", why)
	}
	if dest, why := r.l.Place("ann", nil, ForAPerson); dest != "a" {
		t.Fatalf("the mover names only the pin: %q %q", dest, why)
	}
	if got := pinRig(t, "").l.placed("ann"); got != "b" {
		t.Fatalf("an unpinned agent goes where the pick says: %q", got)
	}
}

func TestAPinnedAgentWhoseAccountCannotTakeItWaitsWithThatAccountsReason(t *testing.T) {
	r := pinRig(t, "a")
	pct := 96
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, pick: "b", by: map[string]AccountStatus{"a": {Exists: true, ShortTrusted: &pct}}}
	if got := r.l.placed("ann"); got != "" {
		t.Fatalf("a metered pin is held to its room, and b is no fallback: %q", got)
	}
	if why := r.l.NoRoom("ann"); !strings.HasPrefix(why, "it is pinned to a, which cannot take it: 5h usage at the wall") {
		t.Fatalf("%q", why)
	}
}

func TestARefusedLaunchIsRecorded(t *testing.T) {
	r := pinRig(t, "nowhere")
	if _, err := r.l.Prepare(&Site{Cwd: t.TempDir()}, "ann", nil, false, "", "", "", ""); err == nil {
		t.Fatal("it was not refused")
	}
	if _, ok, _ := db.LastEventID(r.l.Q, "ann", LaunchRefusedKind); !ok {
		t.Fatal("the refusal left no event")
	}
}

func TestAPinToAnotherVendorsAccountIsRefusedNamingBoth(t *testing.T) {
	r := pinRig(t, "a")
	r.l.Ports.Vendors = pinVendors{of: map[string]string{"a": "opencode", "b": "claude"}}
	if got := r.l.placed("ann"); got != "" {
		t.Fatalf("%q", got)
	}
	if why := r.l.NoRoom("ann"); why != "it is pinned to a, which is a opencode account, but it runs claude" {
		t.Fatalf("%q", why)
	}
}

func TestAnUnmeteredPinTakesItsAgentWithNoRoomTestButStillNeedsALogin(t *testing.T) {
	r := pinRig(t, "a")
	pct := 99 // a reading at the wall would refuse a metered account; an unmetered one has no room to test
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, pick: "b", by: map[string]AccountStatus{"a": {Unmetered: true, ShortTrusted: &pct}}}
	if got := r.l.placed("ann"); got != "a" {
		t.Fatalf("%q", got)
	}
	r.l.Ports.Accounts = fakeAccounts{false}
	if got, why := r.l.placed("ann"), r.l.NoRoom("ann"); got != "" || why != "it is pinned to a, which is not logged in or may not start" {
		t.Fatalf("%q %q", got, why)
	}
}

func TestAPinWithSpacesIsTheAccountItNames(t *testing.T) {
	if got := pinRig(t, "  a ").l.PinOf("ann"); got != "a" {
		t.Fatalf("%q", got)
	}
}

func TestAPausedPinTakesNoAgentEvenUnmetered(t *testing.T) {
	r := pinRig(t, "a")
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, pick: "b", by: map[string]AccountStatus{"a": {Unmetered: true, Paused: true}}}
	if got := r.l.placed("ann"); got != "" {
		t.Fatalf("a paused pin took its agent: %q", got)
	}
	if why := r.l.NoRoom("ann"); why != "it is pinned to a, which is paused" {
		t.Fatalf("%q", why)
	}
}

// A pinned agent, one held by account_split manual, and one whose own account is paused, stale or full get the same account from a start
// and from a move, and the person's switch offer names the account Place does.
func TestAStartAndAMoveAgreeOnWhereAnAgentGoes(t *testing.T) {
	walled := 99
	for name, c := range map[string]struct {
		pin    string
		pick   string // the pick over every account, "" for the first that fits
		manual bool
		by     map[string]AccountStatus
		refuse map[string]bool
		want   string
	}{
		"pinned": {pin: "a", pick: "b", want: "a"},
		"split":  {manual: true, pick: "b", want: "a"},
		"paused": {manual: true, by: map[string]AccountStatus{"a": {Exists: true, Paused: true}}, want: "b"},
		"stale":  {refuse: map[string]bool{"a": true}, want: "b"},
		"full":   {by: map[string]AccountStatus{"a": {Exists: true, ShortTrusted: &walled}}, want: "b"},
	} {
		r := pinRig(t, c.pin)
		r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, pick: c.pick, by: c.by, refuse: c.refuse, manual: c.manual}
		r.l.Ports.CurrentAccount = func(db.Q, string) string { return "a" }
		const fresh = false // not a resume
		start := r.l.ChooseAccount("ann", fresh, "")
		move, why := r.l.Place("ann", nil, ForTheDaemon)
		if start != c.want || move != c.want {
			t.Errorf("%s: a start goes to %q, a move to %q (%s), want %q", name, start, move, why, c.want)
		}
		if v := r.l.mayTake("ann", c.want, ForTheDaemon); !v.OK {
			t.Errorf("%s: CanTake refuses the account Place names: %s", name, v.Why)
		}
	}
}

func TestTheSwitchOfferNamesTheAccountPlaceDoes(t *testing.T) {
	r := pinRig(t, "")
	walled := 99
	r.l.Ports.Usage = fakeUsage{st: AccountStatus{Exists: true}, pick: "b", by: map[string]AccountStatus{"a": {Exists: true, ShortTrusted: &walled}}}
	placed, _ := r.l.Place("ann", nil, ForTheDaemon)
	if offer := r.l.Closest("ann", nil); offer != placed || offer != "b" {
		t.Fatalf("the offer %q, Place %q", offer, placed)
	}
}

// placed is the account Place puts agent on for the daemon, "" for none.
func (l *Launcher) placed(agent string) string {
	acct, _ := l.Place(agent, nil, ForTheDaemon)
	return acct
}

// placedOff is Place for ann, which cannot stay on its account a: "" when it names a.
func (l *Launcher) placedOff(by Asker) string {
	if acct, _ := l.Place("ann", nil, by); acct != "a" {
		return acct
	}
	return ""
}

func TestOnlyTheRefusalOfThisWakeSaysItWaitedForAnAccount(t *testing.T) {
	l := pinRig(t, "a").l
	add := func(kind, why string) {
		t.Helper()
		if _, err := db.AddEvent(l.Q, "ann", kind, db.KV{K: "why", V: why}); err != nil {
			t.Fatal(err)
		}
	}
	add("launching", "")
	add(LaunchRefusedKind, "@ann: no account can take one more agent (work: paused)")
	add("wake_failed", "")
	if !l.NoRoomWake("ann", 1) || l.NoRoomWake("ann", db.Now()+60) {
		t.Fatal("the stop must include the refused wake")
	}
	add("launching", "")
	add("wake_failed", "")
	if l.NoRoomWake("ann", 1) {
		t.Fatal("a past refusal retried a later failure")
	}
	add(LaunchRefusedKind, "cannot find the CLI")
	add("wake_failed", "")
	if l.NoRoomWake("ann", 1) {
		t.Fatal("refused for another reason")
	}
	if err := l.refused("ann", &Refusal{Msg: "no compatible account", noAccount: true}); err == nil {
		t.Fatal("lost the refusal")
	}
	add("wake_failed", "")
	if !l.NoRoomWake("ann", 1) {
		t.Fatal("the structured refusal should survive a wording change")
	}

}
