package devices

import (
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

// A person updates their own devices; the owner and an agent, which works for the owner, the owner's too; a member no one else's.
func TestWhoMayUpdateADevice(t *testing.T) {
	ownerDev, memberDev := Device{Person: "p1", Role: "owner"}, Device{Person: "p2", Role: "member"}
	as := func(kind, key, role string) *rpc.Conn {
		return &rpc.Conn{Caller: rpc.Caller{Kind: kind, Key: key, Person: key, Role: role}}
	}
	for _, c := range []struct {
		name      string
		c         *rpc.Conn
		d         Device
		mayUpdate bool
	}{
		{"the owner, theirs", as("person", "p1", "owner"), ownerDev, true},
		{"the owner, a member's", as("person", "p1", "owner"), memberDev, false},
		{"a member, theirs", as("device", "p2", "member"), memberDev, true},
		{"a member, the owner's", as("device", "p2", "member"), ownerDev, false},
		{"an agent, the owner's", as("agent", "a", "agent"), ownerDev, true},
		{"an agent, a member's", as("agent", "a", "agent"), memberDev, false},
		{"anyone, an old device of the owner's", as("anonymous", "", "anonymous"), Device{}, false},
	} {
		if got := mayUpdate(c.c, c.d); got != c.mayUpdate {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// A device whose person has no row any more is no one's to update but its own person's.
func TestAnOrphanedDeviceIsNotTheOwners(t *testing.T) {
	agent := &rpc.Conn{Caller: rpc.Caller{Kind: "agent", Key: "a", Role: "agent"}}
	if mayUpdate(agent, Device{Person: "p9", Role: ""}) {
		t.Fatal("an agent may update a device whose person is gone")
	}
	if !mayUpdate(agent, Device{}) {
		t.Fatal("an agent may not update the owner's device paired before people had keys")
	}
}
