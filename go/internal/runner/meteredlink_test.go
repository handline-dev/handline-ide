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

// The expensive mark reads as cellular data and the constrained one alone as Low Data Mode, as the heartbeat then says.
func TestFlaggedMetered(t *testing.T) {
	for _, c := range []struct {
		eflags string
		want   string
	}{
		{"eflags=442008d0<ADV_REPORT,ACCEPT_RTADV,TXSTART,ARPLL,NOACKPRI,CHANNEL_DRV,FASTLN_ON>", ""},
		{"eflags=442008d0<ADV_REPORT,EXPENSIVE,TXSTART,FASTLN_ON>", MarkCellular},
		{"eflags=442008d0<CONSTRAINED,EXPENSIVE>", MarkCellular},
		{"eflags=442008d0<CONSTRAINED,TXSTART>", MarkLowData},
	} {
		if got := flaggedMetered("en1: flags=8863<UP>\n\t" + c.eflags + "\n\txflags=c000001<WOL>\n"); got != c.want {
			t.Errorf("%s: %v", c.eflags, got)
		}
	}
	if got := flaggedMetered("no flags line here"); got != "" {
		t.Errorf("nothing read: %q", got)
	}
	for _, c := range []struct {
		beat Beat
		want string
	}{{Beat{}, ""}, {Beat{Metered: true}, MarkCellular}, {Beat{Metered: true, LowData: true}, MarkLowData}} {
		if got := c.beat.Mark(); got != c.want {
			t.Errorf("%+v: %q", c.beat, got)
		}
	}
}
