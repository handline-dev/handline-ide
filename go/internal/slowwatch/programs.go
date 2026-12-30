package slowwatch

import (
	"cmp"
	"context"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/slowspells"
)

// programsWait is how long ps may take on a machine that is slow as it is.
const programsWait = 10 * time.Second

// TopPrograms is the processes using the most CPU, most first, by executable name alone; nil when ps does not answer.
func TopPrograms() []slowspells.Program {
	ctx, cancel := context.WithTimeout(context.Background(), programsWait)
	defer cancel()
	args := []string{"-A", "-o", "pcpu=,comm="}
	if runtime.GOOS == "darwin" {
		args = append(args, "-c") // comm as the name, not the path
	}
	out, err := exec.CommandContext(ctx, "ps", args...).Output()
	if err != nil {
		return nil
	}
	return parsePrograms(string(out))
}

func parsePrograms(out string) []slowspells.Program {
	var all []slowspells.Program
	for line := range strings.Lines(out) {
		share, name, ok := strings.Cut(strings.TrimSpace(line), " ")
		cpu, err := strconv.ParseFloat(share, 64)
		if !ok || err != nil || cpu <= 0 {
			continue
		}
		if name = filepath.Base(strings.TrimSpace(name)); name != "ps" {
			all = append(all, slowspells.Program{Name: name, CPU: cpu})
		}
	}
	slices.SortStableFunc(all, func(a, b slowspells.Program) int { return cmp.Compare(b.CPU, a.CPU) })
	return all[:min(len(all), topPrograms)]
}
