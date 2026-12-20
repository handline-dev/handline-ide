package housekeeping

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/pprof"
	"time"
)

// profileHeap writes the live heap (after a GC, so it counts what is held, not garbage) to a new file under dir, and says where it
// went with the runtime's own memory counts: the Go heap in use, the idle heap kept and what of it went back to the OS, and all the
// memory Go took from the OS. Two of them some time apart, `go tool pprof -base first second`, show what grew; what the process
// holds beyond Sys is memory outside Go (the SQLite library's own allocations).
func profileHeap(dir string) string {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "heap profile: " + err.Error()
	}
	path := filepath.Join(dir, "heap-"+time.Now().Format("20060102-150405")+".pprof")
	f, err := os.Create(path)
	if err != nil {
		return "heap profile: " + err.Error()
	}
	defer f.Close()
	runtime.GC()
	if err := pprof.Lookup("heap").WriteTo(f, 0); err != nil {
		return "heap profile: " + err.Error()
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	mb := func(n uint64) uint64 { return n >> 20 }
	return fmt.Sprintf("heap profile written to %s: HeapInuse %d MB, HeapIdle %d MB, HeapReleased %d MB, StackInuse %d MB, Sys %d MB, goroutines %d",
		path, mb(m.HeapInuse), mb(m.HeapIdle), mb(m.HeapReleased), mb(m.StackInuse), mb(m.Sys), runtime.NumGoroutine())
}
