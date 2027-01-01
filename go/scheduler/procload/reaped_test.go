package procload

import (
	"os"
	"runtime"
	"syscall"
	"testing"
	"time"
)

func sampleAt(t *testing.T, tr *Tracker, now int64) {
	t.Helper()
	if err := tr.Sample(now); err != nil {
		t.Fatal(err)
	}
}

func cpuOf(t *testing.T, tr *Tracker) float64 {
	t.Helper()
	v, _ := tr.View()
	for _, a := range v.Agents {
		if a.Agent == "a" {
			return a.CPU
		}
	}
	return 0
}

// A shell that ran a compiler which began and ended between two samples: the compiler's time shows in the shell's reaped time.
func TestAProgramThatBeganAndEndedBetweenSamplesCountsForItsAgent(t *testing.T) {
	rows := []Raw{{PID: 100, PPID: 1, Start: 1, CPUSecs: 2, Reaped: 10, Rusage: true}}
	tr := tracker(&rows, map[int]string{100: "a"}, nil)
	sampleAt(t, tr, 1000)
	rows[0].Reaped += 4 // 4s of a compiler in 5s
	sampleAt(t, tr, 1005)
	if got := cpuOf(t, tr); got < 79.9 || got > 80.1 {
		t.Errorf("cpu %v, want 80", got)
	}
}

// A test binary seen at one sample and gone at the next counts each second once: its last reading is in what came before, and its
// reaper's reading holds all of it.
func TestAnEndedProcessCountsOnce(t *testing.T) {
	rows := []Raw{
		{PID: 100, PPID: 1, Start: 1, CPUSecs: 1, Rusage: true},
		{PID: 101, PPID: 100, Start: 999, CPUSecs: 3, Rusage: true},
		{PID: 102, PPID: 101, Start: 999, CPUSecs: 1, Rusage: true},
	}
	tr := tracker(&rows, map[int]string{100: "a"}, nil)
	sampleAt(t, tr, 1000)
	rows = rows[:1]
	rows[0].Reaped = 3 + 2 + 1 + 1 // 101 ran 2s more and 102 1s more before both ended; 100 reaped 101, which had reaped 102
	sampleAt(t, tr, 1005)
	if got := cpuOf(t, tr); got < 59.9 || got > 60.1 {
		t.Errorf("cpu %v, want 60 (3s in 5s)", got)
	}
	sampleAt(t, tr, 1010)
	if got := cpuOf(t, tr); got != 0 {
		t.Errorf("cpu %v after, want 0", got)
	}
}

// A child gone before its reaper's reading holds it counts once: what was already counted comes off when the reaped time arrives.
func TestAChildReapedAfterItsReaperWasReadCountsOnce(t *testing.T) {
	rows := []Raw{{PID: 100, PPID: 1, Start: 1, CPUSecs: 1, Rusage: true}, {PID: 101, PPID: 100, Start: 2, CPUSecs: 30, Rusage: true}}
	tr := tracker(&rows, map[int]string{100: "a"}, nil)
	sampleAt(t, tr, 1000)
	rows = rows[:1] // 101 has ended; 100 was read before it reaped it
	sampleAt(t, tr, 1005)
	rows[0].Reaped = 31
	sampleAt(t, tr, 1010)
	if got := cpuOf(t, tr); got < 19.9 || got > 20.1 {
		t.Errorf("cpu %v, want 20 (the 1s not counted yet, in 5s)", got)
	}
	rows[0].Reaped += 4
	sampleAt(t, tr, 1015)
	if got := cpuOf(t, tr); got < 79.9 || got > 80.1 {
		t.Errorf("cpu %v, want 80: nothing is owed any longer", got)
	}
}

// What a reaper still owed when it ended is in its own reaper's reaped time with the rest.
func TestAChildOwedByAReaperThatEndedCountsOnce(t *testing.T) {
	rows := []Raw{{PID: 100, PPID: 1, Start: 1, Rusage: true}, {PID: 101, PPID: 100, Start: 2, CPUSecs: 1, Rusage: true},
		{PID: 102, PPID: 101, Start: 3, CPUSecs: 30, Rusage: true}}
	tr := tracker(&rows, map[int]string{100: "a"}, nil)
	sampleAt(t, tr, 1000)
	rows = rows[:2] // 102 has ended; 101 was read before it reaped it
	sampleAt(t, tr, 1005)
	rows = rows[:1]
	rows[0].Reaped = 31
	sampleAt(t, tr, 1010)
	if got := cpuOf(t, tr); got != 0 {
		t.Errorf("cpu %v, want 0: both were counted already", got)
	}
}

// A process new at a sample counts over the time since the last table began to be read, the longest it can have run unseen.
func TestANewProcessCountsSinceTheLastTableBegan(t *testing.T) {
	rows := []Raw{{PID: 100, PPID: 1, Start: 1, Rusage: true, At: 12, Listed: 10}}
	tr := tracker(&rows, map[int]string{100: "a", 101: "a"}, nil)
	sampleAt(t, tr, 1000)
	rows[0].At, rows[0].Listed = 20, 19
	rows = append(rows, Raw{PID: 101, PPID: 100, Start: 1002, CPUSecs: 10, Rusage: true, At: 20, Listed: 19})
	sampleAt(t, tr, 1005)
	if got := cpuOf(t, tr); got < 99.9 || got > 100.1 {
		t.Errorf("cpu %v, want 100 (10s of CPU since 10)", got)
	}
}

// The time between two readings is when they were taken, not the samples' time: a slow ps puts them further apart.
func TestCPUIsOverTheTimeBetweenTheReadings(t *testing.T) {
	rows := []Raw{{PID: 100, PPID: 1, Start: 1, CPUSecs: 1, Rusage: true, At: 10}}
	tr := tracker(&rows, map[int]string{100: "a"}, nil)
	sampleAt(t, tr, 1000)
	rows[0].CPUSecs, rows[0].At = 13, 22
	sampleAt(t, tr, 1005)
	if got := cpuOf(t, tr); got < 99.9 || got > 100.1 {
		t.Errorf("cpu %v, want 100 (12s of CPU in 12s)", got)
	}
}

// The shares never add up to more than the machine has.
func TestTheSharesAddUpToNoMoreThanTheMachine(t *testing.T) {
	full := float64(100 * runtime.NumCPU())
	rows := []Raw{{PID: 100, PPID: 1, Start: 1, Rusage: true}, {PID: 200, PPID: 1, Start: 1, Rusage: true}}
	tr := tracker(&rows, map[int]string{100: "a"}, nil)
	sampleAt(t, tr, 1000)
	rows[0].CPUSecs, rows[1].CPUSecs = full/10, full/10 // twice the machine in 5s
	sampleAt(t, tr, 1005)
	v, _ := tr.View()
	if v.Total.CPU < full-0.1 || v.Total.CPU > full+0.1 || cpuOf(t, tr) < full/2-0.1 || cpuOf(t, tr) > full/2+0.1 {
		t.Errorf("total %v of %v, agent %v", v.Total.CPU, full, cpuOf(t, tr))
	}
}

// A process begun since the last sample counts all its reading; one whose rusage is refused counts the change of ps's time.
func TestANewProcessAndARefusedReadCount(t *testing.T) {
	rows := []Raw{{PID: 100, PPID: 1, Start: 1, CPUSecs: 50}} // another user's: no rusage
	tr := tracker(&rows, map[int]string{100: "a", 101: "a", 102: "a"}, nil)
	sampleAt(t, tr, 1000)
	rows[0].CPUSecs += 1
	rows = append(rows, Raw{PID: 101, PPID: 100, Start: 1002, CPUSecs: 1, Reaped: 1, Rusage: true},
		Raw{PID: 102, PPID: 1, Start: 500, CPUSecs: 90, Rusage: true}) // older than the last sample yet unseen: nothing to compare with
	sampleAt(t, tr, 1005)
	if got := cpuOf(t, tr); got < 59.9 || got > 60.1 {
		t.Errorf("cpu %v, want 60 (1s refused + 2s new in 5s)", got)
	}
}

// A process gone whose reaper did not take its time (it was reparented away) takes nothing below 0 from the one it left.
func TestCPUNeverGoesUnderZero(t *testing.T) {
	rows := []Raw{
		{PID: 100, PPID: 1, Start: 1, CPUSecs: 1, Rusage: true},
		{PID: 101, PPID: 100, Start: 2, CPUSecs: 30, Rusage: true},
	}
	tr := tracker(&rows, map[int]string{100: "a"}, nil)
	sampleAt(t, tr, 1000)
	rows = rows[:1]
	sampleAt(t, tr, 1005)
	if got := cpuOf(t, tr); got != 0 {
		t.Errorf("cpu %v, want 0", got)
	}
}

func TestParseStat(t *testing.T) {
	own, reaped, ok := parseStat("4242 (a (b) c) S 1 4242 4242 0 -1 4194304 100 0 0 0 250 50 30 20 20 0 1 0 100 0 0")
	if !ok || own != 3 || reaped != 0.5 {
		t.Errorf("own %v reaped %v ok %v", own, reaped, ok)
	}
	if _, _, ok := parseStat("4242 (x) S 1"); ok {
		t.Error("a short line read")
	}
}

// The kernel's reading of this test's own process agrees with getrusage, so its time unit is right.
func TestCPUTimesReadsThisProcess(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("no reader here")
	}
	for x, end := 0, time.Now().Add(300*time.Millisecond); time.Now().Before(end); x++ {
		_ = x * x
	}
	own, _, footprint, ok, _ := kernelUsage(os.Getpid())
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatal(err)
	}
	want := time.Duration(ru.Utime.Nano() + ru.Stime.Nano()).Seconds()
	if !ok || own < want*0.8 || own > want*1.2+0.05 {
		t.Errorf("kernelUsage %v ok %v, getrusage %v", own, ok, want)
	}
	if runtime.GOOS == "darwin" && (footprint < 1<<20 || footprint > 8<<30) {
		t.Errorf("footprint %d of this process", footprint)
	}
}
