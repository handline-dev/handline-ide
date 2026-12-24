package runner

import "testing"

const nwiSample = `Network information

IPv4 network interface information
   utun4 : flags      : 0x5 (IPv4,DNS)
           address    : 10.0.0.1
     en1 : flags      : 0x5 (IPv4,DNS)
           address    : 172.20.10.2
     en0 : flags      : 0x5 (IPv4,DNS)
`

// The interface to read is the first the Mac lists that is not a tunnel.
func TestPrimaryInterfaceSkipsTunnels(t *testing.T) {
	if got := primaryInterface(nwiSample); got != "en1" {
		t.Fatalf("%q", got)
	}
	if got := primaryInterface("Network information\n"); got != "" {
		t.Fatalf("none listed: %q", got)
	}
}

// An interface is metered when its eflags carry the system's expensive or constrained mark, and not otherwise.
func TestFlaggedMetered(t *testing.T) {
	for _, c := range []struct {
		eflags string
		want   bool
	}{
		{"eflags=442008d0<ADV_REPORT,ACCEPT_RTADV,TXSTART,ARPLL,NOACKPRI,CHANNEL_DRV,FASTLN_ON>", false},
		{"eflags=442008d0<ADV_REPORT,EXPENSIVE,TXSTART,FASTLN_ON>", true},
		{"eflags=442008d0<CONSTRAINED,TXSTART>", true},
	} {
		if got := flaggedMetered("en1: flags=8863<UP>\n\t" + c.eflags + "\n\txflags=c000001<WOL>\n"); got != c.want {
			t.Errorf("%s: %v", c.eflags, got)
		}
	}
	if flaggedMetered("no flags line here") {
		t.Error("nothing read is not metered")
	}
}
