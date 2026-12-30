package phone

import (
	"context"
	"errors"
	"fmt"
	"net"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/joined"
)

type network struct {
	asked chan string
	said  string
}

func (n network) Heard(fp string, _ int64) string {
	if n.asked != nil {
		n.asked <- fp
	}
	return n.said
}

func TestOnlyDoorsOnThePrivateNetworkAreHeard(t *testing.T) {
	said := `[{"addr":"192.168.0.7:5","fp":"a"},{"addr":"169.254.1.2:5","fp":"a"},{"addr":"8.8.8.8:5","fp":"a"},{"addr":"mac.local:5","fp":"a"},{"addr":"127.0.0.1:5","fp":"a"}]`
	var got []string
	for _, f := range heardOn(network{said: said}, "a")(context.Background()) {
		got = append(got, f.Addr)
	}
	if want := []string{"192.168.0.7:5", "169.254.1.2:5"}; !slices.Equal(got, want) {
		t.Fatalf("heard %v, want %v", got, want)
	}
}

// A fingerprint no door presents, so the dial of the stored address fails.
const pinned = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// With no stored address answering, the phone looks on the network for its computer's certificate.
func TestAPhoneLooksOnTheNetworkWhenNoStoredAddressAnswers(t *testing.T) {
	m := startMaster(t)
	c, n := newPhone()
	id := join(t, c, m)
	lan := network{asked: make(chan string, 8), said: "[]"}
	c.SetLAN(lan)
	kept, _ := joined.Of(id)
	if _, err := joined.Update(id, kept.Token, func(m *joined.Master) { m.Addrs, m.Fingerprint = []string{"127.0.0.1:1"}, pinned }); err != nil {
		t.Fatal(err)
	}
	hello(t, c, n)
	if fp := next(t, lan.asked, "a look on the network"); fp != pinned {
		t.Fatalf("looked for %q, want %q", fp, pinned)
	}
}

// The first join on a network fails while iOS asks about it, and goes through once allowed.
func TestAJoinWaitsForTheLocalNetworkAnswer(t *testing.T) {
	const wifi = "https://192.168.0.7:5/#pair=c&fp=" + pinned + "&sg=" + pinned
	blocked := fmt.Errorf("cannot reach: %w", &net.OpError{Op: "dial", Err: syscall.EHOSTUNREACH})
	midway := fmt.Errorf("join again: %w", &net.OpError{Op: "read", Err: syscall.EHOSTUNREACH})
	for name, tc := range map[string]struct {
		link  string
		wait  time.Duration
		fails []error
		tries int
		ok    bool
	}{
		"allowed":        {wifi, time.Minute, []error{blocked, blocked}, 3, true},
		"another error":  {wifi, time.Minute, []error{errors.New("refused")}, 1, false},
		"after the dial": {wifi, time.Minute, []error{midway}, 1, false},
		"never allowed":  {wifi, 0, []error{blocked, blocked}, 1, false},
		"a relay ticket": {wifi + "&tk=t", time.Minute, []error{blocked}, 1, false},
	} {
		tries := 0
		_, err := onceAllowed(tc.link, tc.wait, time.Millisecond, func() (joined.Master, error) {
			tries++
			if tries <= len(tc.fails) {
				return joined.Master{}, tc.fails[tries-1]
			}
			return joined.Master{}, nil
		})
		if tries != tc.tries || (err == nil) != tc.ok {
			t.Errorf("%s: %d tries, %v", name, tries, err)
		}
	}
}

func TestADoorFoundOnTheNetworkIsKeptOnce(t *testing.T) {
	m := startMaster(t)
	c, _ := newPhone()
	id := join(t, c, m)
	before, _ := joined.Of(id)
	c.keepFound(id, before.Token, "192.168.0.7:5")
	c.keepFound(id, before.Token, "192.168.0.7:5")
	after, _ := joined.Of(id)
	if want := append(slices.Clone(before.Addrs), "192.168.0.7:5"); !slices.Equal(after.Addrs, want) {
		t.Fatalf("kept %v, want %v", after.Addrs, want)
	}
}
