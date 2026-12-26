//go:build bench

package daemon

import "testing"

func TestBenchAddressesAreTheListTheRunnerGivesAndNoneWhenEmpty(t *testing.T) {
	got := benchHosts("10.0.0.5, 10.0.0.6,nope")
	if len(got) != 2 || got[0].Host != "10.0.0.5" || got[1].Host != "10.0.0.6" || got[0].Kind != kindLAN {
		t.Fatalf("%+v", got)
	}
	if got := benchHosts(""); len(got) != 0 {
		t.Fatalf("an empty list advertises nothing: %+v", got)
	}
	t.Setenv("HANDLINE_BENCH_ADDRESSES", "10.0.0.7")
	if got := benchMachineHosts(Config{}); len(got) != 1 || got[0].Host != "10.0.0.7" {
		t.Fatalf("the env is read each time: %+v", got)
	}
	t.Setenv("HANDLINE_BENCH_ADDRESSES", "")
	if got := benchMachineHosts(Config{}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
}
