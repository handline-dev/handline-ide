package procload

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Raw is one row of the process table.
type Raw struct {
	PID, PPID int
	RSS       int64   // memory in bytes: the physical footprint where the kernel gives it (macOS), else resident
	CPUSecs   float64 // CPU time used since the process began
	Reaped    float64 // CPU time of the children it has reaped, theirs and their own reaped children's
	Rusage    bool    // CPUSecs and Reaped are the kernel's rusage; false leaves CPUSecs ps's and Reaped 0 (another user's process)
	Start     int64   // epoch seconds the process began
	At        float64 // when its CPU time was read, in seconds on a clock that only runs forward; 0 takes the sample's time
	Listed    float64 // when the ps of its table began, on At's clock: no process missing from the table began before it
	Cmd       string
	Exe       string // executable path, separate from the display command
	Invoked   string // name used to invoke the executable, before Cmd is shortened
}

// cmdMax is how many characters of a command a process keeps.
const cmdMax = 120

// started is the zero of Raw.At.
var started = time.Now()

func readingTime() float64 { return time.Since(started).Seconds() + 1 }

// psTable reads every process of this machine.
func psTable(ctx context.Context) ([]Raw, error) {
	before := readingTime()
	cmd := exec.CommandContext(ctx, "ps", "-axo", "pid=,ppid=,rss=,time=,lstart=,command=")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	listed := readingTime() // ps's own times, for a process whose rusage is refused
	rows := parseTable(string(out), time.Local)
	readExecutables(ctx, rows)
	kept := rows[:0]
	for _, r := range rows {
		r.At, r.Listed = listed, before
		own, reaped, footprint, ok, gone := kernelUsage(r.PID)
		if gone { // ended since ps: left for the next sample to find gone, so its reaper's reading is not taken against a partial one
			continue
		}
		if ok {
			r.CPUSecs, r.Reaped, r.Rusage, r.At = own, reaped, true, readingTime()
			if footprint > 0 {
				r.RSS = footprint
			}
		}
		kept = append(kept, r)
	}
	return kept, nil
}

// parseTable reads `ps -axo pid=,ppid=,rss=,time=,lstart=,command=`; a line that does not parse is skipped.
func parseTable(out string, loc *time.Location) []Raw {
	var rows []Raw
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 10 { // pid ppid rss time, five words of lstart, a command
			continue
		}
		pid, e1 := strconv.Atoi(f[0])
		ppid, e2 := strconv.Atoi(f[1])
		rss, e3 := strconv.ParseInt(f[2], 10, 64)
		cpu, ok := ParseCPUTime(f[3])
		start, e5 := time.ParseInLocation("Mon Jan 2 15:04:05 2006", strings.Join(f[4:9], " "), loc)
		if e1 != nil || e2 != nil || e3 != nil || !ok || e5 != nil {
			continue
		}
		cmd := strings.Join(f[9:], " ")
		invoked := strings.Clone(filepath.Base(f[9]))
		if len(cmd) > cmdMax {
			cmd = cmd[:cmdMax]
		}
		cmd = strings.Clone(cmd) // a command of one word is a slice of out, and would keep all of it (megabytes of agents' prompts) as long as the row
		rows = append(rows, Raw{PID: pid, PPID: ppid, RSS: rss * 1024, CPUSecs: cpu, Start: start.Unix(), Cmd: cmd, Invoked: invoked})
	}
	return rows
}

// ParseCPUTime reads ps's TIME: [[dd-]hh:]mm:ss[.ss].
func ParseCPUTime(s string) (float64, bool) {
	days := 0.0
	if d, rest, ok := strings.Cut(s, "-"); ok {
		n, err := strconv.Atoi(d)
		if err != nil {
			return 0, false
		}
		days, s = float64(n), rest
	}
	total := 0.0
	for _, part := range strings.Split(s, ":") {
		v, err := strconv.ParseFloat(part, 64)
		if err != nil {
			return 0, false
		}
		total = total*60 + v
	}
	return total + days*86400, true
}
