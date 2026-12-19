package sim

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

// A close shuts down the agent's own devices only: another agent's and one still booting are left running.
func TestACloseShutsOnlyTheAgentsBootedDevices(t *testing.T) {
	var down []string
	e := &Env{Home: t.TempDir(), Run: func(name string, args ...string) ([]byte, error) {
		if c := strings.Join(args, " "); strings.HasPrefix(c, "simctl shutdown ") {
			down = append(down, strings.TrimPrefix(c, "simctl shutdown "))
		}
		return nil, nil
	}}
	for _, b := range []*Booted{
		{Platform: "ios", ID: "MINE", Name: "a", Agent: "a1"},
		{Platform: "ios", ID: "OTHER", Name: "b", Agent: "a2"},
		{Platform: "ios", ID: "BOOTING", Name: "c", Agent: "a1", Booting: os.Getpid()},
	} {
		if err := e.save(b); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.shutAll("a1"); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(down, []string{"MINE"}) {
		t.Errorf("shut down %v, want only MINE", down)
	}
	var left []string
	for _, b := range e.All() {
		left = append(left, b.ID)
	}
	if !slices.Equal(left, []string{"OTHER", "BOOTING"}) {
		t.Errorf("held after the close %v", left)
	}
}

// A device found running that booted after the agent's session began is its build's: hl sim shutdown ends it. One running from before
// the session (a person's), or whose boot time is not known, is left running.
func TestADeviceBootedInTheSessionEndsWithItsUseAndOneFromBeforeIsLeft(t *testing.T) {
	var down []string
	e := &Env{Home: t.TempDir(), Session: time.Date(2026, 1, 2, 20, 0, 0, 500, time.UTC), Run: func(name string, args ...string) ([]byte, error) {
		switch c := strings.Join(args, " "); {
		case c == "simctl list devices available -j":
			return []byte(`{"devices":{"com.apple.CoreSimulator.SimRuntime.iOS-27-2":[
				{"udid":"BUILD","name":"Built","state":"Booted","lastUsedAt":"2026-01-02T20:00:00Z"},
				{"udid":"PERSON","name":"Theirs","state":"Booted","lastUsedAt":"2026-01-02T19:59:59Z"},
				{"udid":"UNKNOWN","name":"Unknown","state":"Booted"},
				{"udid":"OFF","name":"Off","state":"Shutdown","lastUsedAt":"2026-01-02T20:30:00Z"}]}}`), nil
		case strings.HasPrefix(c, "simctl shutdown "):
			down = append(down, strings.TrimPrefix(c, "simctl shutdown "))
		}
		return nil, nil
	}}
	for _, name := range []string{"Built", "Theirs", "Unknown", "Off"} {
		d, err := e.Find(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := e.Shutdown(&Booted{Platform: "ios", ID: d.ID, Name: d.Name, Agent: "a1", Adopted: e.adopts(d)}); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(down, []string{"BUILD", "OFF"}) {
		t.Errorf("shut down %v, want BUILD and OFF (which hl sim booted)", down)
	}
	down = nil
	for _, name := range []string{"Built", "Theirs"} {
		if _, err := e.Boot("a1", name); err == nil {
			t.Fatalf("boot of %s without a driver succeeded", name)
		}
	}
	if !slices.Equal(down, []string{"BUILD"}) {
		t.Errorf("a failed boot shut down %v, want only BUILD", down)
	}
	e.Session = time.Time{}
	if d, _ := e.Find("Built"); !e.adopts(d) {
		t.Error("with no session known, a running device is not left running")
	}
}
