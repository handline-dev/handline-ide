package sysres

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

func TestReadCountsThisMachinesCores(t *testing.T) {
	if m, _ := Read(); m.Cores != runtime.NumCPU() || m.Cores < 1 {
		t.Fatalf("cores %d, want %d", m.Cores, runtime.NumCPU())
	}
}

func TestVMStatFreeIsFreeInactiveAndSpeculativePages(t *testing.T) {
	out := "Mach Virtual Memory Statistics: (page size of 16384 bytes)\nPages free:                               100.\n" +
		"Pages active:                             900.\nPages inactive:                           50.\nPages speculative:                        10.\n"
	if got := vmStatFree(out); got != 160*16384 {
		t.Fatal(got)
	}
}

func TestThisMachineReadsItsRAM(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("read on macOS and Linux only")
	}
	m, err := thisMachine(context.Background())
	if err != nil || m.RAMTotal <= 0 || m.RAMFree <= 0 || m.RAMUsed <= 0 || m.Load1 < 0 {
		t.Fatalf("%+v %v", m, err)
	}
	// The load is the system's own 1-minute average as its tools print it, read a moment apart: close, not equal.
	want := systemLoad1(t)
	if diff := m.Load1 - want; diff > 0.5+want/10 || diff < -(0.5+want/10) {
		t.Fatalf("load %.2f, the system says %.2f", m.Load1, want)
	}
}

// systemLoad1 is the 1-minute load as `sysctl -n vm.loadavg` ("{ 1.23 1.10 1.00 }") or /proc/loadavg print it.
func systemLoad1(t *testing.T) float64 {
	t.Helper()
	var out []byte
	var err error
	if runtime.GOOS == "darwin" {
		out, err = exec.Command("sysctl", "-n", "vm.loadavg").Output()
	} else {
		out, err = os.ReadFile("/proc/loadavg")
	}
	if err != nil {
		t.Fatal(err)
	}
	f := strings.Fields(strings.Trim(strings.TrimSpace(string(out)), "{}"))
	if len(f) == 0 {
		t.Fatalf("%q", out)
	}
	load, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		t.Fatal(err)
	}
	return load
}
