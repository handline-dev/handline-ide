package devices

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

func gateOf(t *testing.T, err error) string {
	t.Helper()
	e, ok := err.(*rpc.Error)
	if !ok {
		t.Fatalf("not a refusal: %v", err)
	}
	return e.Data["gate"].(string)
}

func TestACodeRedeemsOnceAndTheStoreHoldsOnlyAHash(t *testing.T) {
	s := NewMemStore()
	m := New(s)
	code, link := pair(m, time.Minute)
	if !strings.Contains(link, "#pair="+code) {
		t.Fatal(link)
	}
	token, d, err := redeem(m, code, "phone", "", "", "1.2.3.4")
	if err != nil || token == "" || d.Name != "phone" {
		t.Fatal(token, d, err)
	}
	if _, _, err := redeem(m, code, "phone", "", "", "1.2.3.4"); gateOf(t, err) != "pairing_code" {
		t.Fatal(err)
	}
	if _, ok, _ := s.ByTokenHash(token); ok {
		t.Fatal("the store answers to the token itself")
	}
	if !knows(t, m, token) || knows(t, m, token+"x") || knows(t, m, "") {
		t.Fatal("Know")
	}
	for h := range s.byHash {
		if strings.Contains(h, token) {
			t.Fatal("the token is in the store")
		}
	}
}

func TestACodeExpiresAndRefusesAsAWrongOneDoes(t *testing.T) {
	m := New(NewMemStore())
	now := time.Now()
	m.now = func() time.Time { return now }
	code, _ := pair(m, 5*time.Second)
	now = now.Add(6 * time.Second)
	_, _, expired := redeem(m, code, "p", "", "", "h")
	_, _, wrong := redeem(m, "WRONG-WRONG-WRONG", "p", "", "", "h")
	if gateOf(t, expired) != "pairing_code" || expired.Error() != wrong.Error() {
		t.Fatal(expired, wrong)
	}
}

func TestFiveWrongTriesKillACodeAndFiveWrongCodesLockAHostOut(t *testing.T) {
	m := New(NewMemStore())
	now := time.Now()
	m.now = func() time.Time { return now }
	code, _ := pair(m, time.Minute)
	for i := 0; i < 5; i++ {
		_, _, _ = redeem(m, "WRONG", "p", "", "", "10.0.0.1")
	}
	// the code died with the fifth wrong try, and that host is locked out
	if _, _, err := redeem(m, code, "p", "", "", "10.0.0.2"); gateOf(t, err) != "pairing_code" {
		t.Fatal(err)
	}
	code, _ = pair(m, time.Minute)
	if _, _, err := redeem(m, code, "p", "", "", "10.0.0.1"); gateOf(t, err) != "attempt_limit" {
		t.Fatal(err)
	}
	now = now.Add(hostLock + time.Second)
	code, _ = pair(m, time.Hour)
	if _, _, err := redeem(m, code, "p", "", "", "10.0.0.1"); err != nil {
		t.Fatal(err)
	}
}

func TestWrongTriesSpreadOverTimeDoNotLockAHostOut(t *testing.T) {
	m := New(NewMemStore())
	now := time.Now()
	m.now = func() time.Time { return now }
	for i := 0; i < 20; i++ {
		now = now.Add(3 * time.Minute)
		_, _, _ = redeem(m, "WRONG", "p", "", "", "h")
	}
	code, _ := pair(m, time.Minute)
	if _, _, err := redeem(m, code, "p", "", "", "h"); err != nil {
		t.Fatal(err)
	}
}

func TestRevokeClosesOnlyThatDevicesConnectionsAndTheTokenDies(t *testing.T) {
	m := New(NewMemStore())
	code, _ := pair(m, time.Minute)
	token, d, _ := redeem(m, code, "a", "", "", "h")
	code, _ = pair(m, time.Minute)
	otherToken, other, _ := redeem(m, code, "b", "", "", "h")
	var closed []string
	id, _, _, release, ok, _ := m.Login(token, "", func() { closed = append(closed, "a1") })
	if !ok || id != d.ID {
		t.Fatal(id, ok)
	}
	defer release()
	m.Login(token, "", func() { closed = append(closed, "a2") })
	m.Login(otherToken, "", func() { closed = append(closed, "b") })
	if found, _ := m.Revoke(d.ID); !found {
		t.Fatal("not found")
	}
	if len(closed) != 2 || closed[0] == "b" || closed[1] == "b" {
		t.Fatal(closed)
	}
	if knows(t, m, token) || m.Live(d.ID) || !m.Live(other.ID) {
		t.Fatal("state after revoke")
	}
	if _, _, _, _, ok, _ := m.Login(token, "", nil); ok {
		t.Fatal("a revoked token logged in")
	}
	if found, _ := m.Revoke(d.ID); found {
		t.Fatal("revoked twice")
	}
}

func TestAHostQuietForAWholeWindowIsForgotten(t *testing.T) {
	m := New(NewMemStore())
	now := time.Now()
	m.now = func() time.Time { return now }
	for _, h := range []string{"a", "b", "c"} {
		_, _, _ = redeem(m, "WRONG", "p", "", "", h)
	}
	if len(m.wrongs) != 3 {
		t.Fatal(len(m.wrongs))
	}
	now = now.Add(hostWindow + time.Second)
	_, _, _ = redeem(m, "WRONG", "p", "", "", "d")
	if len(m.wrongs) != 1 {
		t.Fatalf("%d hosts kept", len(m.wrongs))
	}
}

func TestADeviceAtItsCapLosesItsOldestConnectionsForTheNewOne(t *testing.T) {
	m := New(NewMemStore())
	m.maxConns = 3
	var logged []string
	m.Log = func(f string, a ...any) { logged = append(logged, fmt.Sprintf(f, a...)) }
	code, _ := pair(m, time.Minute)
	token, d, _ := redeem(m, code, "a", "", "", "h")
	code, _ = pair(m, time.Minute)
	otherToken, other, _ := redeem(m, code, "b", "", "", "h")
	var closed []int
	for i := 1; i <= 5; i++ {
		i := i
		if _, _, _, _, ok, _ := m.Login(token, "", func() { closed = append(closed, i) }); !ok {
			t.Fatal("refused", i)
		}
	}
	if !reflect.DeepEqual(closed, []int{1, 2}) {
		t.Fatalf("closed %v, want the two oldest", closed)
	}
	if n := len(m.conns[d.ID]); n != 3 {
		t.Fatalf("%d open, want the cap", n)
	}
	if len(logged) != 2 || !strings.Contains(logged[0], "device a ") {
		t.Fatalf("each eviction is logged with the device's name: %q", logged)
	}
	// another device is not counted against it
	if _, _, _, _, ok, _ := m.Login(otherToken, "", nil); !ok || len(m.conns[other.ID]) != 1 || len(closed) != 2 {
		t.Fatal("the cap is per device")
	}
}

func TestAClosedConnectionsReleaseDoesNotFreeAnotherOnesPlace(t *testing.T) {
	m := New(NewMemStore())
	m.maxConns = 2
	code, _ := pair(m, time.Minute)
	token, d, _ := redeem(m, code, "a", "", "", "h")
	_, _, _, release1, _, _ := m.Login(token, "", nil)
	m.Login(token, "", nil)
	m.Login(token, "", nil) // the first is evicted
	release1()              // its connection ends and releases late
	if n := len(m.conns[d.ID]); n != 2 {
		t.Fatalf("%d open after a late release of an evicted one, want 2", n)
	}
}

// The memory store replaces as the database does: its person's earlier device goes, another person's or a machine's stays.
func TestTheMemStoreReplacesOnlyItsPersonsDevice(t *testing.T) {
	s := NewMemStore()
	s.Add(Device{ID: "dev_old", Person: "p1"}, "h-old")
	s.Add(Device{ID: "dev_theirs", Person: "p2"}, "h-theirs")
	s.Add(Device{ID: "dev_mac", Person: "p1", Node: "n1"}, "h-mac")
	if ok, _ := s.AddReplacing(Device{ID: "dev_new", Person: "p1"}, "h-new", "dev_old"); !ok {
		t.Fatal("its own earlier device stayed")
	}
	if _, known, _ := s.ByTokenHash("h-old"); known {
		t.Fatal("the old token still works")
	}
	for _, other := range []string{"dev_theirs", "dev_mac", "dev_never"} {
		if ok, _ := s.AddReplacing(Device{ID: "dev_" + other, Person: "p1"}, "h-"+other, other); ok {
			t.Fatalf("%s was replaced", other)
		}
	}
}

// A code is 16 letters of the 32 in four groups (80 bits), and the even byte-to-letter map gives no letter more chances.
func TestACodeIsSixteenLettersInFourGroups(t *testing.T) {
	c := newCode()
	groups := strings.Split(c, "-")
	if len(groups) != 4 || len(strings.ReplaceAll(c, "-", "")) != 16 || strings.Trim(strings.ReplaceAll(c, "-", ""), codeAlphabet) != "" {
		t.Fatalf("%q", c)
	}
	if 256%len(codeAlphabet) != 0 {
		t.Fatalf("%d letters do not divide a byte evenly", len(codeAlphabet))
	}
}

// knows is m.Know of a store that reads.
func knows(t *testing.T, m *Manager, token string) bool {
	t.Helper()
	known, err := m.Know(token)
	if err != nil {
		t.Fatal(err)
	}
	return known
}

// unreadStore cannot read its devices, as when the database is busy or closing.
type unreadStore struct{ *MemStore }

func (unreadStore) ByTokenHash(string) (Device, bool, error) {
	return Device{}, false, fmt.Errorf("database is locked")
}

// A devices read that fails is an error, not an unknown token: the gate must not refuse a paired device as unpaired for it.
func TestAReadErrorIsNotAnUnknownToken(t *testing.T) {
	m := New(unreadStore{NewMemStore()})
	if known, err := m.Know("t"); err == nil || known {
		t.Errorf("Know: %v %v", known, err)
	}
	if _, _, _, _, ok, err := m.Login("t", "", nil); err == nil || ok {
		t.Errorf("Login: %v %v", ok, err)
	}
}

// A device giving up its code is held to what redeeming it is: a host locked out is refused whatever code it sends, and a code that is
// none counts as a wrong try.
func TestGivingUpACodeIsHeldToTheLockoutAndTheWrongTryCount(t *testing.T) {
	m := New(NewMemStore())
	now := time.Now()
	m.now = func() time.Time { return now }
	for i := 0; i < 5; i++ {
		_, _, _ = redeem(m, "WRONG", "p", "", "", "10.0.0.1")
	}
	code, _ := pair(m, time.Minute)
	if _, err := m.GiveUp(code, "10.0.0.1", ""); gateOf(t, err) != "attempt_limit" {
		t.Fatalf("a locked host: %v", err)
	}
	if m.PairingOf(code) == "" {
		t.Fatal("a locked host dropped a code")
	}
	id, err := m.GiveUp(code, "10.0.0.2", "")
	if err != nil || id == "" || m.PairingOf(code) != "" {
		t.Fatalf("the code of its own: %q %v", id, err)
	}
	for i := 0; i < 5; i++ {
		_, _ = m.GiveUp("WRONG", "10.0.0.3", "")
	}
	if _, err := m.GiveUp("WRONG", "10.0.0.3", ""); gateOf(t, err) != "attempt_limit" {
		t.Fatalf("wrong tries from a host: %v", err)
	}
}
