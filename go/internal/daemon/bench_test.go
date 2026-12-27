//go:build bench

package daemon

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestBenchAddressesAreTheListTheRunnerGivesAndNoneWhenEmpty(t *testing.T) {
	got := benchHosts("10.0.0.5, 10.0.0.6,nope")
	if len(got) != 2 || got[0].Host != "10.0.0.5" || got[1].Host != "10.0.0.6" || got[0].Kind != kindLAN {
		t.Fatalf("%+v", got)
	}
	if got := benchHosts(""); len(got) != 0 {
		t.Fatalf("an empty list advertises nothing: %+v", got)
	}
	if got := benchHosts("::1"); len(got) != 1 || got[0].Host != "::1" {
		t.Fatalf("loopback host: %+v", got)
	}
	if got := benchPunch("::1"); !got.Loopback || len(got.OnlyIPs) != 0 {
		t.Fatalf("loopback punch: %+v", got)
	}
	home := t.TempDir()
	file := filepath.Join(home, "bench-net.json")
	t.Setenv("HANDLINE_BENCH_NET", file)
	if err := os.WriteFile(file, []byte(`{"mode":"online","addresses":["10.0.0.7"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got := benchMachineHosts(Config{Home: home}); len(got) != 1 || got[0].Host != "10.0.0.7" {
		t.Fatalf("initial hosts: %+v", got)
	}
	settings := BenchPunch(home)
	if got := settings.Live(); len(got.OnlyIPs) != 1 || got.OnlyIPs[0].String() != "10.0.0.7" {
		t.Fatalf("initial punch: %+v", got)
	}
	if err := os.WriteFile(file, []byte(`{"mode":"online","addresses":["10.0.0.8"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := settings.Live(); len(got.OnlyIPs) != 1 || got.OnlyIPs[0].String() != "10.0.0.8" {
		t.Fatalf("updated punch: %+v", got)
	}
	if err := os.WriteFile(file, []byte(`{"mode":"offline","addresses":["10.0.0.8"]}`), 0600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := benchMachineHosts(Config{Home: home}); len(got) != 0 {
		t.Fatalf("%+v", got)
	}
	if got := settings.Live(); !got.NoAddress {
		t.Fatalf("offline punch: %+v", got)
	}
}
