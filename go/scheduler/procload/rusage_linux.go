package procload

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// kernelUsage is a process's own CPU seconds and those of the children it has waited for, from /proc/<pid>/stat; ok false when it
// cannot be read, and gone true when the process has ended since ps listed it. The footprint is 0: Linux keeps ps's resident memory.
func kernelUsage(pid int) (own, reaped float64, footprint int64, ok, gone bool) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return 0, 0, 0, false, errors.Is(err, fs.ErrNotExist)
	}
	own, reaped, ok = parseStat(string(b))
	return own, reaped, 0, ok, false
}
