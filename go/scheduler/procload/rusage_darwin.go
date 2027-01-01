package procload

import (
	"encoding/binary"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"
)

// proc_info's call for a process's rusage, and the version of the record asked for (struct rusage_info_v2, 160 bytes).
const (
	procInfoCallPIDRusage = 9
	rusageInfoV2          = 2
	rusageInfoV2Size      = 160
)

// secsPerTick converts rusage times, which are in mach absolute time units (24 MHz on Apple silicon), to seconds.
var secsPerTick = sync.OnceValue(func() float64 {
	if hz, err := unix.SysctlUint64("hw.tbfrequency"); err == nil && hz > 0 {
		return 1 / float64(hz)
	}
	return 1e-9
})

// kernelUsage is a process's own CPU seconds, those of the children it has reaped, and its physical footprint in bytes, from
// proc_pid_rusage; ok false when the kernel refuses (another user's process), and gone true when the process has ended since ps
// listed it. The footprint counts what macOS compressed or swapped, which resident memory leaves out.
func kernelUsage(pid int) (own, reaped float64, footprint int64, ok, gone bool) {
	var b [rusageInfoV2Size]byte
	// The daemon builds without cgo, and x/sys has no libSystem wrapper for proc_pid_rusage: the call goes through syscall(2).
	_, _, e := unix.Syscall6(unix.SYS_PROC_INFO, procInfoCallPIDRusage, uintptr(pid), rusageInfoV2, 0, uintptr(unsafe.Pointer(&b[0])), 0) //nolint:staticcheck // see above
	if e != 0 {
		return 0, 0, 0, false, e == unix.ESRCH
	}
	at := func(off int) float64 { return float64(binary.LittleEndian.Uint64(b[off:])) }
	k := secsPerTick()
	// ri_user_time, ri_system_time; ri_child_user_time, ri_child_system_time; ri_phys_footprint
	return (at(16) + at(24)) * k, (at(96) + at(104)) * k, int64(binary.LittleEndian.Uint64(b[72:])), true, false
}
