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
	own, _, ok, _ := cpuTimes(os.Getpid())
	var ru syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &ru); err != nil {
		t.Fatal(err)
	}
	want := time.Duration(ru.Utime.Nano() + ru.Stime.Nano()).Seconds()
	if !ok || own < want*0.8 || own > want*1.2+0.05 {
		t.Errorf("cpuTimes %v ok %v, getrusage %v", own, ok, want)
	}
}

// A command that ended is told once, with its parent's command line and its CPU with its reaped children's as last read; a process of
// no agent's is not told.
func TestAnEndedCommandIsToldWithItsCost(t *testing.T) {
	rows := []Raw{
		{PID: 100, PPID: 1, Start: 1, Cmd: "/bin/zsh -c python3 gen.py", Rusage: true},
		{PID: 101, PPID: 100, Start: 900, Cmd: "python3 tools/gen.py --n 4", CPUSecs: 150, Reaped: 30, Rusage: true},
		{PID: 200, PPID: 1, Start: 900, Cmd: "ffmpeg -i a.mov", CPUSecs: 500, Rusage: true},
	}
	tr := tracker(&rows, map[int]string{100: "a"}, nil)
	var told []Ending
	tr.Ended = func(e Ending) { told = append(told, e) }
	sampleAt(t, tr, 1000)
	rows = rows[:1]
	sampleAt(t, tr, 1005)
	sampleAt(t, tr, 1010)
	want := Ending{Agent: "a", Cmd: "python3 tools/gen.py --n 4", Parent: "/bin/zsh -c python3 gen.py", CPUSecs: 180, WallS: 100}
	if len(told) != 1 || told[0] != want {
		t.Fatalf("told %+v, want %+v", told, want)
	}
}
