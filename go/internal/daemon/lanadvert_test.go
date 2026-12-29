package daemon

import (
	"net"
	"testing"
)

// The announcement follows the door: made once, made again when the port, the certificate or the address changes, withdrawn with no door or no certificate.
func TestTheDoorIsAnnouncedOnTheLANAndFollowsTheDoor(t *testing.T) {
	var made []string
	stopped := 0
	a := &lanAdvert{register: func(instance string, port int, fp string, _ []net.Interface) (func(), error) {
		made = append(made, instance+":"+fp)
		return func() { stopped++ }, nil
	}}
	log := func(string, ...any) {}
	a.set("n1", []string{"10.0.0.2:7443"}, "aa", log)
	a.set("n1", []string{"10.0.0.2:7443"}, "aa", log) // the same door: nothing again
	if len(made) != 1 || stopped != 0 {
		t.Fatalf("made %v, stopped %d", made, stopped)
	}
	a.set("n1", []string{"10.0.0.2:7443"}, "bb", log) // another certificate
	if len(made) != 2 || stopped != 1 {
		t.Fatalf("made %v, stopped %d", made, stopped)
	}
	a.set("n1", []string{"10.0.0.7:7443"}, "bb", log) // another address, as after a network change
	if len(made) != 3 || stopped != 2 {
		t.Fatalf("made %v, stopped %d", made, stopped)
	}
	a.set("n1", []string{"10.0.0.2:7443"}, "", log) // no certificate to name: withdrawn
	if stopped != 3 {
		t.Fatalf("stopped %d", stopped)
	}
	a.set("n1", nil, "bb", log) // no door
	a.close()
	a.set("n1", []string{"10.0.0.2:7443"}, "bb", log) // closed: not announced again
	if len(made) != 3 || stopped != 3 {
		t.Fatalf("made %v, stopped %d", made, stopped)
	}
}
