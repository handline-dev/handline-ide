package sessionrpc

import (
	"context"
	"errors"
	"maps"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrows"
	"github.com/handline/handline/go/scheduler/procload"
)

// JobsCPU is the CPU time each listed shell job has used so far, in seconds by its id: the processes of the group agent.job.stop would
// end, with their ended children, summed. A job whose group is not found (its output file not recorded, nothing writes it, or not under pane, the agent's terminal)
// is left out, as is every job when ps or lsof cannot be read.
func JobsCPU(q db.Q, agent string, pane int, jobs []RunningJob) map[string]float64 {
	out := map[string]float64{}
	groups, procs := shellGroups(q, agent, pane, jobs)
	for id, group := range groups {
		out[id] = groupCPU(procs, group)
	}
	return out
}

// shellGroups is the process group of each listed shell job under pane (the group agent.job.stop would end), by its id, with the
// process table it was read from. A job whose group is not found is left out, as is every job when ps or lsof cannot be read.
func shellGroups(q db.Q, agent string, pane int, jobs []RunningJob) (map[string]int, []proc) {
	from, err := workrows.BgJobsSince(q, agent)
	if pane == 0 || err != nil {
		return nil, nil
	}
	outputs := map[string]string{}
	var files []string
	for _, j := range jobs {
		if j.Type != "shell" {
			continue
		}
		if f := db.BgJobOutput(q, agent, from, j.ID); f != "" {
			outputs[j.ID], files = f, append(files, f)
		}
	}
	if len(files) == 0 {
		return nil, nil
	}
	open, known := holders(files)
	if !known {
		return nil, nil
	}
	procs, err := processTable()
	if err != nil {
		return nil, nil
	}
	groups := map[string]int{}
	for id, f := range outputs {
		if group, err := jobGroup(procs, pane, open[f]); err == nil {
			groups[id] = group
		}
	}
	return groups, procs
}

// ServerJobs is, by port, the id of the listed shell job whose process group holds that server's process: the one process the view shows
// once, as a server. pids are the servers' processes by port.
func ServerJobs(q db.Q, agent string, pane int, jobs []RunningJob, pids map[int]int) map[int]string {
	out := map[int]string{}
	groups, procs := shellGroups(q, agent, pane, jobs)
	groupOf := map[int]int{}
	for _, p := range procs {
		groupOf[p.pid] = p.pgid
	}
	for _, port := range slices.Sorted(maps.Keys(pids)) {
		for id, group := range groups {
			if g, ok := groupOf[pids[port]]; ok && g == group {
				out[port] = id
			}
		}
	}
	return out
}

// groupCPU is the CPU time of the processes of group, summed.
func groupCPU(procs []proc, group int) float64 {
	sum := 0.0
	for _, p := range procs {
		if p.pgid == group {
			sum += p.cpu
		}
	}
	return sum
}

// leads is whether pid still leads its process group.
func leads(pid int) bool {
	g, err := syscall.Getpgid(pid)
	return err == nil && g == pid
}

// toolTimeout bounds a ps or lsof run: the background check calls them on the tick.
const toolTimeout = 10 * time.Second

// proc is one row of the process table: cpu is the CPU time it and its ended children have used, in seconds.
type proc struct {
	pid, ppid, pgid int
	cpu             float64
	args            string // its command line
}

// processTable is every process of this machine.
func processTable() ([]proc, error) {
	ctx, cancel := context.WithTimeout(context.Background(), toolTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-axSww", "-o", "pid=,ppid=,pgid=,time=,command=").Output()
	if err != nil {
		return nil, err
	}
	var procs []proc
	for _, line := range strings.Split(string(out), "\n") {
		f := strings.Fields(line)
		if len(f) < 4 {
			continue
		}
		args := afterFields(line, 4)
		pid, e1 := strconv.Atoi(f[0])
		ppid, e2 := strconv.Atoi(f[1])
		pgid, e3 := strconv.Atoi(f[2])
		cpu, _ := procload.ParseCPUTime(f[3]) // a time that does not read is 0: the row still places its process
		if e1 == nil && e2 == nil && e3 == nil {
			procs = append(procs, proc{pid, ppid, pgid, cpu, args})
		}
	}
	return procs, nil
}

// holders is, for each file, the processes writing it as their output, fd 1 or 2 (lsof); known false when lsof could not say.
func holders(files []string) (map[string][]int, bool) {
	out := map[string][]int{}
	if len(files) == 0 {
		return out, true
	}
	named := map[string]string{} // lsof names a file by its real path: /private/var for /var on macOS
	for _, f := range files {
		real, err := filepath.EvalSymlinks(f)
		if err != nil {
			real = f
		}
		named[real] = f
	}
	ctx, cancel := context.WithTimeout(context.Background(), toolTimeout)
	defer cancel()
	b, err := exec.CommandContext(ctx, "lsof", append([]string{"-w", "-F", "pfan", "--"}, files...)...).Output()
	var exit *exec.ExitError
	if err != nil && (!errors.As(err, &exit) || exit.ExitCode() != 1) { // 1: none of them is open
		return nil, false
	}
	pid, writes := 0, false
	for _, line := range strings.Split(string(b), "\n") {
		switch {
		case strings.HasPrefix(line, "p"):
			pid, _ = strconv.Atoi(line[1:])
		case strings.HasPrefix(line, "f"):
			writes = line == "f1" || line == "f2"
		case strings.HasPrefix(line, "a"):
			writes = writes && (line == "aw" || line == "au")
		case strings.HasPrefix(line, "n") && pid > 0 && writes && named[line[1:]] != "":
			if f := named[line[1:]]; !slices.Contains(out[f], pid) {
				out[f] = append(out[f], pid)
			}
		}
	}
	return out, true
}

var errNoProcess = errors.New("no process of its terminal writes its output (it may have ended)")

// jobGroup is the process group to end for a job whose output file the processes open hold: of those under root (the agent's
// terminal) and below its first level (the agent's CLI), the one nearest root that leads a group of its own, apart from every
// group above it and from this daemon's.
func jobGroup(procs []proc, root int, open []int) (int, error) {
	byPid := map[int]proc{}
	for _, p := range procs {
		byPid[p.pid] = p
	}
	best, bestDepth := 0, 0
	for _, pid := range open {
		if p, ok := byPid[pid]; ok {
			if depth, under := ownGroupUnder(byPid, p, root); under && (best == 0 || depth < bestDepth) {
				best, bestDepth = p.pgid, depth
			}
		}
	}
	if best == 0 {
		return 0, errNoProcess
	}
	return best, nil
}

// ownGroupUnder is whether p leads a group of its own (not this daemon's) that sits under root and below its first level, the agent's
// CLI, with how many levels down p is.
func ownGroupUnder(byPid map[int]proc, p proc, root int) (depth int, under bool) {
	if p.pgid != p.pid || p.pgid == syscall.Getpgrp() {
		return 0, false
	}
	for q, seen := p, 0; seen < len(byPid); seen++ {
		up, ok := byPid[q.ppid]
		if !ok {
			break
		}
		depth++
		if up.pgid == p.pgid { // a group shared with what is above it is not the job's own
			break
		}
		if up.pid == root {
			under = true
			break
		}
		q = up
	}
	return depth, under && depth >= 2
}

// monitorGroup is the process group to end for a monitor, whose output no file holds: the one group of its own under root whose
// process runs the monitor's command as the script of a shell: `eval '<command>'`, a quote in it written as '\” . No such process,
// or more than one group, is refused: it could end another's.
func monitorGroup(procs []proc, root int, command string) (int, error) {
	if len(strings.TrimSpace(command)) < 4 {
		return 0, errNoProcess
	}
	want := "eval '" + strings.ReplaceAll(command, "'", `'\''`) + "'"
	byPid := map[int]proc{}
	for _, p := range procs {
		byPid[p.pid] = p
	}
	group := 0
	for _, p := range procs {
		if !strings.Contains(p.args, want) {
			continue
		}
		if _, under := ownGroupUnder(byPid, p, root); under {
			if group != 0 && group != p.pgid {
				return 0, errors.New("more than one process of its terminal runs that command, so which is the monitor cannot be told")
			}
			group = p.pgid
		}
	}
	if group == 0 {
		return 0, errNoProcess
	}
	return group, nil
}

// afterFields is line without its first n whitespace-separated fields.
func afterFields(line string, n int) string {
	for range n {
		line = strings.TrimLeft(line, " \t")
		i := strings.IndexAny(line, " \t")
		if i < 0 {
			return ""
		}
		line = line[i:]
	}
	return strings.TrimSpace(line)
}
