package github

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// A push runs as the person whose folder it is while they are connected here, and not while they are not.
func TestAPushIsItsPersonsWhileConnected(t *testing.T) {
	home := t.TempDir()
	dir := Dir(home, "p2")
	if _, ok := PushSeat(home, dir); ok {
		t.Fatal("a person not connected pushes")
	}
	if _, ok := PushSeat(home, NotConnected(home)); ok {
		t.Fatal("the not-connected folder pushes")
	}
	who, _ := json.Marshal(Who{ID: 7, Login: "member"})
	_ = os.MkdirAll(dir, 0o700)
	for f, b := range map[string][]byte{hostsFile: []byte("x"), whoFile: who} {
		if err := os.WriteFile(filepath.Join(dir, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	seat, ok := PushSeat(home, dir+"/")
	if !ok || seat.Env["GH_CONFIG_DIR"] != dir {
		t.Fatalf("%v %v", ok, seat)
	}
	if _, ok := PushSeat(home, filepath.Join(t.TempDir(), "p2")); ok {
		t.Fatal("a folder outside the home's pushes")
	}
}

// A seat applied to an environment drops what it unsets and sets, and adds its git settings after those carried.
func TestASeatsEnvironIsBaseWithTheSeat(t *testing.T) {
	seat := Seat{Env: map[string]string{"GH_CONFIG_DIR": "/g"}, Unset: []string{"GH_TOKEN"}, Git: []GitConfig{{"a.b", "1"}}}
	got := seat.Environ([]string{"PATH=/bin", "GH_TOKEN=t", "GH_CONFIG_DIR=/m", "GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=x.y", "GIT_CONFIG_VALUE_0=2"})
	want := []string{"PATH=/bin", "GIT_CONFIG_KEY_0=x.y", "GIT_CONFIG_VALUE_0=2", "GH_CONFIG_DIR=/g", "GIT_CONFIG_KEY_1=a.b", "GIT_CONFIG_VALUE_1=1", "GIT_CONFIG_COUNT=2"}
	if !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	got = seat.Environ([]string{"GIT_CONFIG_COUNT=-1"})
	if !slices.Equal(got, []string{"GH_CONFIG_DIR=/g", "GIT_CONFIG_KEY_0=a.b", "GIT_CONFIG_VALUE_0=1", "GIT_CONFIG_COUNT=1"}) {
		t.Fatalf("%q", got)
	}
	if got := (Seat{}).Environ([]string{"GIT_CONFIG_COUNT=1", "A=1"}); !slices.Equal(got, []string{"A=1", "GIT_CONFIG_COUNT=1"}) {
		t.Fatalf("%q", got)
	}
}
