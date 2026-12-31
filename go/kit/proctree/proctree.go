// Package proctree reads the machine's process table as a tree: each pid's parent.
package proctree

import (
	"context"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// Parents is the process table, pid to its parent's pid; nil when ps cannot be read.
func Parents() map[int]int {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	table, err := exec.CommandContext(ctx, "ps", "-axo", "pid=,ppid=").Output()
	if err != nil {
		return nil
	}
	parent := map[int]int{}
	for _, line := range strings.Split(string(table), "\n") {
		f := strings.Fields(line)
		if len(f) != 2 {
			continue
		}
		a, e1 := strconv.Atoi(f[0])
		b, e2 := strconv.Atoi(f[1])
		if e1 == nil && e2 == nil {
			parent[a] = b
		}
	}
	return parent
}

// Under is whether pid is root or one of its descendants.
func Under(parent map[int]int, pid, root int) bool {
	for p, n := pid, 0; p > 1 && n < 64; p, n = parent[p], n+1 {
		if p == root {
			return true
		}
	}
	return false
}
